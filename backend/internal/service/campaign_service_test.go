//go:build unit

package service

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/Wei-Shaw/sub2api/internal/pkg/pagination"
	"github.com/stretchr/testify/require"
)

// campaignRepoStub 内存仓储。只模拟服务层依赖的语义，行锁与唯一约束由集成测试覆盖。
type campaignRepoStub struct {
	campaigns []*Campaign
	grants    []*CampaignGrant
	credited  map[int64]float64
	creditErr error
	listErr   error
	onCredit  func(userID int64, amount float64)
}

func newCampaignRepoStub(campaigns ...*Campaign) *campaignRepoStub {
	return &campaignRepoStub{campaigns: campaigns, credited: map[int64]float64{}}
}

func (r *campaignRepoStub) find(id int64) *Campaign {
	for _, c := range r.campaigns {
		if c.ID == id {
			return c
		}
	}
	return nil
}

func (r *campaignRepoStub) Create(_ context.Context, c *Campaign) error {
	c.ID = int64(len(r.campaigns) + 1)
	stored := *c
	r.campaigns = append(r.campaigns, &stored)
	return nil
}

func (r *campaignRepoStub) GetByID(_ context.Context, id int64) (*Campaign, error) {
	if c := r.find(id); c != nil {
		out := *c
		return &out, nil
	}
	return nil, ErrCampaignNotFound
}

func (r *campaignRepoStub) Update(_ context.Context, c *Campaign) error {
	*r.find(c.ID) = *c
	return nil
}

func (r *campaignRepoStub) Delete(context.Context, int64) error { return nil }

func (r *campaignRepoStub) List(context.Context, pagination.PaginationParams, CampaignListFilter) ([]Campaign, int64, error) {
	return nil, 0, nil
}

func (r *campaignRepoStub) ListActive(context.Context, string) ([]Campaign, error) {
	if r.listErr != nil {
		return nil, r.listErr
	}
	out := []Campaign{}
	for _, c := range r.campaigns {
		if c.Status == CampaignStatusActive {
			out = append(out, *c)
		}
	}
	return out, nil
}

func (r *campaignRepoStub) WithLocked(ctx context.Context, id int64, fn func(context.Context, *Campaign) error) error {
	c, err := r.GetByID(ctx, id)
	if err != nil {
		return err
	}
	saved := len(r.grants)
	if err := fn(ctx, c); err != nil {
		r.grants = r.grants[:saved]
		return err
	}
	return nil
}

func (r *campaignRepoStub) GetGrantByUser(_ context.Context, campaignID, userID int64) (*CampaignGrant, error) {
	for _, g := range r.grants {
		if g.CampaignID == campaignID && g.UserID == userID {
			return g, nil
		}
	}
	return nil, nil
}

func (r *campaignRepoStub) HasGrantedEmail(_ context.Context, campaignID int64, identity string) (bool, error) {
	for _, g := range r.grants {
		if g.CampaignID == campaignID && g.EmailIdentity == identity && g.Status == CampaignGrantStatusGranted {
			return true, nil
		}
	}
	return false, nil
}

func (r *campaignRepoStub) CountGrantedByIP(_ context.Context, campaignID int64, ipKey string) (int, error) {
	n := 0
	for _, g := range r.grants {
		if g.CampaignID == campaignID && g.IPKey == ipKey && g.Status == CampaignGrantStatusGranted {
			n++
		}
	}
	return n, nil
}

func (r *campaignRepoStub) SaveGrant(_ context.Context, g *CampaignGrant) error {
	stored := *g
	for i, existing := range r.grants {
		if existing.CampaignID == g.CampaignID && existing.UserID == g.UserID {
			if existing.Status == CampaignGrantStatusGranted {
				return ErrCampaignAlreadyGranted
			}
			r.grants[i] = &stored
			return nil
		}
	}
	r.grants = append(r.grants, &stored)
	return nil
}

func (r *campaignRepoStub) CreditGrant(_ context.Context, campaignID, userID int64, amount float64) error {
	if r.creditErr != nil {
		return r.creditErr
	}
	c := r.find(campaignID)
	c.GrantedCount++
	c.GrantedAmount += amount
	r.credited[userID] += amount
	if r.onCredit != nil {
		r.onCredit(userID, amount)
	}
	return nil
}

func (r *campaignRepoStub) ListGrants(context.Context, int64, pagination.PaginationParams, CampaignGrantFilter) ([]CampaignGrant, int64, error) {
	return nil, 0, nil
}
func (r *campaignRepoStub) ListUnnotifiedGrants(context.Context, int64) ([]CampaignGrant, error) {
	return nil, nil
}
func (r *campaignRepoStub) MarkGrantsNotified(context.Context, int64) error { return nil }

func testCampaign(id int64) *Campaign {
	return &Campaign{
		ID: id, Name: "注册送 5 美元", Type: CampaignTypeSignupBonus, Status: CampaignStatusActive,
		BonusAmount: 5, MaxGrants: 200,
		Rules: CampaignRules{SignupSources: []string{"email", bridgeSignupSource}, MaxGrantsPerIP: 2, EmailDomains: []string{"qq.com", "gmail.com"}, ShowBanner: true},
	}
}

func signupUser(id int64, email string) *User {
	return &User{ID: id, Email: email, Role: RoleUser}
}

func TestCampaignPhase(t *testing.T) {
	now := time.Date(2027, 1, 10, 0, 0, 0, 0, time.UTC)
	before, after := now.Add(-time.Hour), now.Add(time.Hour)
	cases := []struct {
		name     string
		mutate   func(*Campaign)
		phase    string
		inWindow bool
	}{
		{"草稿", func(c *Campaign) { c.Status = CampaignStatusDraft }, CampaignPhaseDraft, false},
		{"无起止时间", func(*Campaign) {}, CampaignPhaseRunning, true},
		{"未开始", func(c *Campaign) { c.StartsAt = &after }, CampaignPhaseScheduled, false},
		{"开始时刻即生效", func(c *Campaign) { c.StartsAt = &now }, CampaignPhaseRunning, true},
		{"结束时刻即失效", func(c *Campaign) { c.EndsAt = &now }, CampaignPhaseEnded, false},
		{"已过期", func(c *Campaign) { c.EndsAt = &before }, CampaignPhaseEnded, false},
		{"暂停", func(c *Campaign) { c.Status = CampaignStatusPaused }, CampaignPhasePaused, false},
		{"提前结束", func(c *Campaign) { c.Status = CampaignStatusEnded; c.EndsAt = &after }, CampaignPhaseEnded, false},
		{"名额发完", func(c *Campaign) { c.GrantedCount = 200 }, CampaignPhaseSoldOut, true},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			c := testCampaign(1)
			tc.mutate(c)
			require.Equal(t, tc.phase, c.Phase(now))
			require.Equal(t, tc.inWindow, c.InWindow(now))
		})
	}
}

func TestCampaignIPKey(t *testing.T) {
	cases := map[string]string{
		"203.0.113.9":              "203.0.113.9",
		"::ffff:203.0.113.9":       "203.0.113.9",
		"2400:1234:5678:9abc::1":   "2400:1234:5678:9abc::/64",
		"2400:1234:5678:9abc:ff::": "2400:1234:5678:9abc::/64",
		"172.18.0.1":               "",
		"100.64.3.4":               "",
		"127.0.0.1":                "",
		"::1":                      "",
		"fe80::1%eth0":             "",
		"unknown":                  "",
		"":                         "",
	}
	for raw, want := range cases {
		require.Equal(t, want, campaignIPKey(raw), raw)
	}
}

func TestNormalizeCampaignInput(t *testing.T) {
	valid := func() CampaignInput {
		return CampaignInput{Name: " 活动 ", BonusAmount: 5, MaxGrants: 200, Rules: CampaignRules{
			SignupSources: []string{"email", "email", " Xingyu-Store "}, EmailDomains: []string{"@QQ.com", "qq.com", " ", "gmail.com"},
		}}
	}
	out, err := normalizeCampaignInput(valid())
	require.NoError(t, err)
	require.Equal(t, "活动", out.Name)
	require.Equal(t, CampaignTypeSignupBonus, out.Type)
	require.Equal(t, []string{"email", bridgeSignupSource}, out.Rules.SignupSources)
	require.Equal(t, []string{"qq.com", "gmail.com"}, out.Rules.EmailDomains)

	now := time.Now()
	for name, mutate := range map[string]func(*CampaignInput){
		"空名称":    func(in *CampaignInput) { in.Name = " " },
		"未知类型":   func(in *CampaignInput) { in.Type = "other" },
		"金额为零":   func(in *CampaignInput) { in.BonusAmount = 0 },
		"金额过大":   func(in *CampaignInput) { in.BonusAmount = 1001 },
		"名额为负":   func(in *CampaignInput) { in.MaxGrants = -1 },
		"结束早于开始": func(in *CampaignInput) { in.StartsAt, in.EndsAt = &now, &now },
		"没有渠道":   func(in *CampaignInput) { in.Rules.SignupSources = nil },
		"未知渠道":   func(in *CampaignInput) { in.Rules.SignupSources = []string{"x"} },
		"IP 上限为负": func(in *CampaignInput) { in.Rules.MaxGrantsPerIP = -1 },
	} {
		in := valid()
		mutate(&in)
		_, err := normalizeCampaignInput(in)
		require.Error(t, err, name)
	}
}

func TestGrantSignupBonus(t *testing.T) {
	ctx := WithSignupClientIP(context.Background(), "203.0.113.9")

	t.Run("到账并记录", func(t *testing.T) {
		repo := newCampaignRepoStub(testCampaign(1))
		svc := NewCampaignService(repo, nil, nil, nil)
		require.True(t, svc.GrantSignupBonus(ctx, signupUser(10, "a@qq.com"), bridgeSignupSource))
		require.InDelta(t, 5, repo.credited[10], 1e-9)
		require.Equal(t, "203.0.113.9", repo.grants[0].IPKey)
		require.Equal(t, CampaignGrantStatusGranted, repo.grants[0].Status)
		require.Equal(t, 1, repo.campaigns[0].GrantedCount)

		require.False(t, svc.GrantSignupBonus(ctx, signupUser(10, "a@qq.com"), "email"), "重复调用不重复发放")
		require.InDelta(t, 5, repo.credited[10], 1e-9)
	})

	rejects := []struct {
		name   string
		reason string
		email  string
		setup  func(*campaignRepoStub)
	}{
		{"域名不在名单", CampaignRejectEmailDomain, "a@tempmail.dev", func(*campaignRepoStub) {}},
		{"邮箱变体", CampaignRejectDuplicateEmail, "f.o.o+1@gmail.com", func(r *campaignRepoStub) {
			r.grants = append(r.grants, &CampaignGrant{CampaignID: 1, UserID: 1, EmailIdentity: "foo@gmail.com", Status: CampaignGrantStatusGranted})
		}},
		{"同 IP 超限", CampaignRejectIPLimit, "a@qq.com", func(r *campaignRepoStub) {
			for i := int64(1); i <= 2; i++ {
				r.grants = append(r.grants, &CampaignGrant{CampaignID: 1, UserID: i, IPKey: "203.0.113.9", Status: CampaignGrantStatusGranted})
			}
		}},
		{"名额发完", CampaignRejectSoldOut, "a@qq.com", func(r *campaignRepoStub) { r.campaigns[0].GrantedCount = 200 }},
	}
	for _, tc := range rejects {
		t.Run(tc.name, func(t *testing.T) {
			repo := newCampaignRepoStub(testCampaign(1))
			tc.setup(repo)
			svc := NewCampaignService(repo, nil, nil, nil)
			require.False(t, svc.GrantSignupBonus(ctx, signupUser(10, tc.email), "email"))
			require.Empty(t, repo.credited)
			last := repo.grants[len(repo.grants)-1]
			require.Equal(t, CampaignGrantStatusRejected, last.Status)
			require.Equal(t, tc.reason, last.Reason)
			require.Zero(t, last.Amount)
		})
	}

	t.Run("拿不到真实 IP 时不按 IP 限制", func(t *testing.T) {
		repo := newCampaignRepoStub(testCampaign(1))
		svc := NewCampaignService(repo, nil, nil, nil)
		internal := WithSignupClientIP(context.Background(), "172.18.0.1")
		for i := int64(1); i <= 5; i++ {
			require.True(t, svc.GrantSignupBonus(internal, signupUser(i, string(rune('a'+i))+"@qq.com"), "email"))
		}
	})

	t.Run("未参与渠道和管理员不发放也不留记录", func(t *testing.T) {
		repo := newCampaignRepoStub(testCampaign(1))
		svc := NewCampaignService(repo, nil, nil, nil)
		require.False(t, svc.GrantSignupBonus(ctx, signupUser(10, "a@qq.com"), "github"))
		admin := signupUser(11, "b@qq.com")
		admin.Role = RoleAdmin
		require.False(t, svc.GrantSignupBonus(ctx, admin, "email"))
		require.Empty(t, repo.grants)
	})

	t.Run("多个活动只送一次", func(t *testing.T) {
		repo := newCampaignRepoStub(testCampaign(1), testCampaign(2))
		svc := NewCampaignService(repo, nil, nil, nil)
		require.True(t, svc.GrantSignupBonus(ctx, signupUser(10, "a@qq.com"), "email"))
		require.InDelta(t, 5, repo.credited[10], 1e-9)
		require.Len(t, repo.grants, 1)
	})

	t.Run("发放出错时留下记录可补发", func(t *testing.T) {
		repo := newCampaignRepoStub(testCampaign(1))
		repo.creditErr = errors.New("db down")
		svc := NewCampaignService(repo, &userRepoStub{user: signupUser(10, "a@qq.com")}, nil, nil)
		require.False(t, svc.GrantSignupBonus(ctx, signupUser(10, "a@qq.com"), "email"))
		require.Equal(t, CampaignRejectError, repo.grants[0].Reason)

		repo.creditErr = nil
		grant, err := svc.ManualGrant(ctx, 1, 10, 99)
		require.NoError(t, err)
		require.Equal(t, int64(99), *grant.OperatorID)
		require.InDelta(t, 5, repo.credited[10], 1e-9)
		_, err = svc.ManualGrant(ctx, 1, 10, 99)
		require.ErrorIs(t, err, ErrCampaignAlreadyGranted)
	})

	t.Run("补发受名额限制", func(t *testing.T) {
		repo := newCampaignRepoStub(testCampaign(1))
		repo.campaigns[0].GrantedCount = 200
		svc := NewCampaignService(repo, &userRepoStub{user: signupUser(10, "a@qq.com")}, nil, nil)
		_, err := svc.ManualGrant(ctx, 1, 10, 99)
		require.ErrorIs(t, err, ErrCampaignSoldOut)
	})
}

func TestCampaignStatusTransitions(t *testing.T) {
	past := time.Now().Add(-time.Minute)
	cases := []struct {
		from, to string
		endsAt   *time.Time
		want     error
	}{
		{CampaignStatusDraft, CampaignStatusActive, nil, nil},
		{CampaignStatusDraft, CampaignStatusActive, &past, ErrCampaignEnded},
		{CampaignStatusDraft, CampaignStatusEnded, nil, ErrCampaignInvalidTransition},
		{CampaignStatusActive, CampaignStatusPaused, nil, nil},
		{CampaignStatusPaused, CampaignStatusActive, nil, nil},
		{CampaignStatusActive, CampaignStatusEnded, nil, nil},
		{CampaignStatusEnded, CampaignStatusActive, nil, ErrCampaignInvalidTransition},
	}
	for _, tc := range cases {
		c := testCampaign(1)
		c.Status, c.EndsAt = tc.from, tc.endsAt
		repo := newCampaignRepoStub(c)
		_, err := NewCampaignService(repo, nil, nil, nil).SetStatus(context.Background(), 1, tc.to)
		if tc.want != nil {
			require.ErrorIs(t, err, tc.want, "%s -> %s", tc.from, tc.to)
			require.Equal(t, tc.from, repo.campaigns[0].Status)
			continue
		}
		require.NoError(t, err)
		require.Equal(t, tc.to, repo.campaigns[0].Status)
	}
}

func TestGetSignupBanner(t *testing.T) {
	hidden, bridgeOnly, soldOut, shown := testCampaign(1), testCampaign(2), testCampaign(3), testCampaign(4)
	hidden.Rules.ShowBanner = false
	bridgeOnly.Rules.SignupSources = []string{bridgeSignupSource}
	soldOut.GrantedCount = 200
	svc := NewCampaignService(newCampaignRepoStub(hidden, bridgeOnly, soldOut), nil, nil, nil)
	banner, err := svc.GetSignupBanner(context.Background())
	require.NoError(t, err)
	require.Nil(t, banner)

	svc = NewCampaignService(newCampaignRepoStub(hidden, bridgeOnly, soldOut, shown), nil, nil, nil)
	banner, err = svc.GetSignupBanner(context.Background())
	require.NoError(t, err)
	require.Equal(t, int64(4), banner.ID)
	require.Equal(t, 200, *banner.Remaining())
}

// campaignBridgeUserRepoStub 补上发放后重新读取用户所需的 GetByID，并体现已入账的余额。
type campaignBridgeUserRepoStub struct {
	*bridgeUserRepoStub
	campaigns *campaignRepoStub
}

func (r *campaignBridgeUserRepoStub) GetByID(_ context.Context, id int64) (*User, error) {
	for _, u := range r.byMail {
		if u.ID == id {
			out := *u
			out.Balance += r.campaigns.credited[id]
			return &out, nil
		}
	}
	return nil, ErrUserNotFound
}

func TestEmailRegistrationGrantsCampaign(t *testing.T) {
	campaignRepo := newCampaignRepoStub(testCampaign(1))
	repo := &userRepoStub{nextID: 5}
	svc := newAuthService(repo, map[string]string{
		SettingKeyRegistrationEnabled:                 "true",
		SettingKeyAuthSourceDefaultEmailGrantOnSignup: "false",
	}, nil, nil)
	svc.SetCampaignService(NewCampaignService(campaignRepo, repo, nil, nil))

	_, user, err := svc.Register(context.Background(), "user@qq.com", "password")
	require.NoError(t, err)
	require.InDelta(t, 5, campaignRepo.credited[user.ID], 1e-9)
	require.Equal(t, "email", campaignRepo.grants[0].SignupSource)

	campaignRepo.creditErr = errors.New("db down")
	repo.nextID = 6
	token, _, err := svc.Register(context.Background(), "other@qq.com", "password")
	require.NoError(t, err, "活动故障不影响注册")
	require.NotEmpty(t, token)
}

func TestBridgeSignupGrantsCampaignOnlyOnCreate(t *testing.T) {
	campaignRepo := newCampaignRepoStub(testCampaign(1))
	userRepo := &campaignBridgeUserRepoStub{bridgeUserRepoStub: newBridgeUserRepoStub(), campaigns: campaignRepo}
	svc := &AuthService{userRepo: userRepo}
	svc.SetCampaignService(NewCampaignService(campaignRepo, userRepo, nil, nil))

	ticket := &bridgeTicket{StoreUID: "42", Email: "store@qq.com"}
	user, created, err := svc.loginOrRegisterBridgeUser(context.Background(), ticket)
	require.NoError(t, err)
	require.True(t, created)
	require.InDelta(t, 5, campaignRepo.credited[user.ID], 1e-9)
	require.InDelta(t, 5, user.Balance, 1e-9, "返回的用户带上到账后的余额")
	require.Equal(t, bridgeSignupSource, campaignRepo.grants[0].SignupSource)

	_, created, err = svc.loginOrRegisterBridgeUser(context.Background(), ticket)
	require.NoError(t, err)
	require.False(t, created)
	require.InDelta(t, 5, campaignRepo.credited[user.ID], 1e-9, "再次登录不重复发放")

	campaignRepo.listErr = errors.New("db down")
	_, created, err = svc.loginOrRegisterBridgeUser(context.Background(), &bridgeTicket{StoreUID: "43", Email: "other@qq.com"})
	require.NoError(t, err, "活动故障不影响建号")
	require.True(t, created)
}
