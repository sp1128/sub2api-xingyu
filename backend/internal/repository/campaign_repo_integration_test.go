//go:build integration

package repository

import (
	"context"
	"fmt"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/Wei-Shaw/sub2api/internal/pkg/pagination"
	"github.com/Wei-Shaw/sub2api/internal/service"
	"github.com/stretchr/testify/require"
)

// 这些用例需要真实提交才能验证行锁，因此不包在回滚事务里，自行清理。
func newCommittedCampaign(t *testing.T, repo service.CampaignRepository, mutate func(*service.Campaign)) *service.Campaign {
	t.Helper()
	c := &service.Campaign{
		Name: "campaign-" + t.Name(), Type: service.CampaignTypeSignupBonus, Status: service.CampaignStatusActive,
		BonusAmount: 5, MaxGrants: 10,
		Rules: service.CampaignRules{SignupSources: []string{"email"}},
	}
	mutate(c)
	require.NoError(t, repo.Create(context.Background(), c))
	t.Cleanup(func() { _, _ = integrationDB.Exec("DELETE FROM campaigns WHERE id = $1", c.ID) })
	return c
}

func newCommittedCampaignUser(t *testing.T, tag string) *service.User {
	t.Helper()
	u := mustCreateUser(t, integrationEntClient, &service.User{
		Email: fmt.Sprintf("%s-%d@example.com", tag, time.Now().UnixNano()), PasswordHash: "hash",
		Role: service.RoleUser, Status: service.StatusActive, Concurrency: 1,
	})
	t.Cleanup(func() { _, _ = integrationDB.Exec("DELETE FROM users WHERE id = $1", u.ID) })
	return u
}

func campaignUserBalance(t *testing.T, userID int64) (balance, recharged float64) {
	t.Helper()
	require.NoError(t, integrationDB.QueryRow(
		"SELECT balance::double precision, total_recharged::double precision FROM users WHERE id = $1", userID).Scan(&balance, &recharged))
	return balance, recharged
}

func TestCampaignGrant_ConcurrentSignupsNeverExceedQuota(t *testing.T) {
	ctx := context.Background()
	repo := NewCampaignRepository(integrationEntClient)
	svc := service.NewCampaignService(repo, NewUserRepository(integrationEntClient, integrationDB), nil, nil)
	campaign := newCommittedCampaign(t, repo, func(*service.Campaign) {})

	users := make([]*service.User, 30)
	for i := range users {
		users[i] = newCommittedCampaignUser(t, fmt.Sprintf("quota-%d", i))
	}
	var granted atomic.Int32
	var wg sync.WaitGroup
	for _, u := range users {
		// 每个用户并发触发两次，同时验证幂等
		for range 2 {
			wg.Add(1)
			go func() {
				defer wg.Done()
				if svc.GrantSignupBonus(ctx, u, "email") {
					granted.Add(1)
				}
			}()
		}
	}
	wg.Wait()
	require.EqualValues(t, 10, granted.Load())

	got, err := repo.GetByID(ctx, campaign.ID)
	require.NoError(t, err)
	require.Equal(t, 10, got.GrantedCount)
	require.InDelta(t, 50, got.GrantedAmount, 1e-9)

	var total float64
	for _, u := range users {
		balance, recharged := campaignUserBalance(t, u.ID)
		require.Contains(t, []float64{0, 5}, balance)
		require.Zero(t, recharged, "赠送不计入累计充值")
		total += balance
	}
	require.InDelta(t, 50, total, 1e-9)

	_, rejected, err := repo.ListGrants(ctx, campaign.ID, pagination.PaginationParams{Page: 1, PageSize: 5}, service.CampaignGrantFilter{Status: service.CampaignGrantStatusRejected})
	require.NoError(t, err)
	require.EqualValues(t, 20, rejected)
}

func TestCampaignGrant_IPLimitHoldsUnderConcurrency(t *testing.T) {
	repo := NewCampaignRepository(integrationEntClient)
	svc := service.NewCampaignService(repo, nil, nil, nil)
	campaign := newCommittedCampaign(t, repo, func(c *service.Campaign) { c.Rules.MaxGrantsPerIP = 2 })
	ctx := service.WithSignupClientIP(context.Background(), "203.0.113.77")

	var wg sync.WaitGroup
	for i := range 8 {
		u := newCommittedCampaignUser(t, fmt.Sprintf("ip-%d", i))
		wg.Add(1)
		go func() {
			defer wg.Done()
			svc.GrantSignupBonus(ctx, u, "email")
		}()
	}
	wg.Wait()
	count, err := repo.CountGrantedByIP(ctx, campaign.ID, "203.0.113.77")
	require.NoError(t, err)
	require.Equal(t, 2, count)
}

func TestCampaignGrant_ManualReissueAndNotices(t *testing.T) {
	ctx := context.Background()
	repo := NewCampaignRepository(integrationEntClient)
	svc := service.NewCampaignService(repo, NewUserRepository(integrationEntClient, integrationDB), nil, nil)
	campaign := newCommittedCampaign(t, repo, func(c *service.Campaign) { c.Rules.EmailDomains = []string{"qq.com"} })
	u := newCommittedCampaignUser(t, "manual")

	require.False(t, svc.GrantSignupBonus(service.WithSignupClientIP(ctx, "203.0.113.5"), u, "email"))
	notices, err := svc.ListNotices(ctx, u.ID)
	require.NoError(t, err)
	require.Empty(t, notices)

	_, err = svc.ManualGrant(ctx, campaign.ID, u.ID, 1)
	require.NoError(t, err)
	balance, _ := campaignUserBalance(t, u.ID)
	require.InDelta(t, 5, balance, 1e-9)
	_, err = svc.ManualGrant(ctx, campaign.ID, u.ID, 1)
	require.ErrorIs(t, err, service.ErrCampaignAlreadyGranted)

	grant, err := repo.GetGrantByUser(ctx, campaign.ID, u.ID)
	require.NoError(t, err)
	require.Equal(t, service.CampaignGrantStatusGranted, grant.Status)
	require.Empty(t, grant.Reason)
	require.Equal(t, "203.0.113.5", grant.IPKey, "补发保留注册时的 IP")

	notices, err = svc.ListNotices(ctx, u.ID)
	require.NoError(t, err)
	require.Len(t, notices, 1)
	require.Equal(t, campaign.Name, notices[0].CampaignName)
	require.NoError(t, svc.AckNotices(ctx, u.ID))
	notices, err = svc.ListNotices(ctx, u.ID)
	require.NoError(t, err)
	require.Empty(t, notices)
}

func TestCampaignRepository_EditKeepsCountersAndDeleteGuard(t *testing.T) {
	ctx := context.Background()
	repo := NewCampaignRepository(integrationEntClient)
	svc := service.NewCampaignService(repo, nil, nil, nil)
	campaign := newCommittedCampaign(t, repo, func(*service.Campaign) {})
	require.True(t, svc.GrantSignupBonus(ctx, newCommittedCampaignUser(t, "edit"), "email"))

	start, end := time.Now().Add(-time.Hour).UTC().Truncate(time.Second), time.Now().Add(time.Hour).UTC().Truncate(time.Second)
	updated, err := svc.Update(ctx, campaign.ID, service.CampaignInput{
		Name: "改名 100%", BonusAmount: 3, MaxGrants: 20, StartsAt: &start, EndsAt: &end,
		Rules: service.CampaignRules{SignupSources: []string{"email", "xingyu-store"}, ShowBanner: true},
	})
	require.NoError(t, err)
	require.Equal(t, 1, updated.GrantedCount)
	require.True(t, updated.EndsAt.Equal(end))
	require.Equal(t, []string{"email", "xingyu-store"}, updated.Rules.SignupSources)

	items, total, err := repo.List(ctx, pagination.PaginationParams{Page: 1, PageSize: 20}, service.CampaignListFilter{Status: "active", Search: "100%"})
	require.NoError(t, err)
	require.EqualValues(t, 1, total)
	require.Equal(t, campaign.ID, items[0].ID)

	require.ErrorIs(t, svc.Delete(ctx, campaign.ID), service.ErrCampaignHasRecords)
	empty := newCommittedCampaign(t, repo, func(c *service.Campaign) { c.Status = service.CampaignStatusDraft })
	require.NoError(t, svc.Delete(ctx, empty.ID))
	require.ErrorIs(t, svc.Delete(ctx, empty.ID), service.ErrCampaignNotFound)
}
