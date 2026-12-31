package repository

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"strings"

	dbent "github.com/Wei-Shaw/sub2api/ent"
	"github.com/Wei-Shaw/sub2api/internal/pkg/pagination"
	"github.com/Wei-Shaw/sub2api/internal/service"
)

const campaignColumns = `id, name, type, status, starts_at, ends_at, bonus_amount::double precision,
       max_grants, granted_count, granted_amount::double precision, rules, created_by, created_at, updated_at`

const campaignGrantColumns = `g.id, g.campaign_id, c.name, g.user_id, g.email, g.email_identity, g.signup_source,
       g.ip_key, g.amount::double precision, g.status, g.reason, g.operator_id, g.granted_at, g.created_at`

type campaignRepository struct {
	client *dbent.Client
}

// NewCampaignRepository 创建活动仓储。
func NewCampaignRepository(client *dbent.Client) service.CampaignRepository {
	return &campaignRepository{client: client}
}

func scanCampaign(rows *sql.Rows) (*service.Campaign, error) {
	var (
		c        service.Campaign
		startsAt sql.NullTime
		endsAt   sql.NullTime
		rules    []byte
		creator  sql.NullInt64
	)
	if err := rows.Scan(&c.ID, &c.Name, &c.Type, &c.Status, &startsAt, &endsAt, &c.BonusAmount,
		&c.MaxGrants, &c.GrantedCount, &c.GrantedAmount, &rules, &creator, &c.CreatedAt, &c.UpdatedAt); err != nil {
		return nil, err
	}
	if err := json.Unmarshal(rules, &c.Rules); err != nil {
		return nil, fmt.Errorf("decode campaign rules: %w", err)
	}
	if startsAt.Valid {
		c.StartsAt = &startsAt.Time
	}
	if endsAt.Valid {
		c.EndsAt = &endsAt.Time
	}
	c.CreatedBy = nullableInt64Ptr(creator)
	return &c, nil
}

func scanCampaignGrant(rows *sql.Rows) (*service.CampaignGrant, error) {
	var (
		g         service.CampaignGrant
		operator  sql.NullInt64
		grantedAt sql.NullTime
	)
	if err := rows.Scan(&g.ID, &g.CampaignID, &g.CampaignName, &g.UserID, &g.Email, &g.EmailIdentity, &g.SignupSource,
		&g.IPKey, &g.Amount, &g.Status, &g.Reason, &operator, &grantedAt, &g.CreatedAt); err != nil {
		return nil, err
	}
	g.OperatorID = nullableInt64Ptr(operator)
	if grantedAt.Valid {
		g.GrantedAt = &grantedAt.Time
	}
	return &g, nil
}

func queryCampaignRows[T any](ctx context.Context, client *dbent.Client, scan func(*sql.Rows) (*T, error), query string, args ...any) ([]T, error) {
	rows, err := client.QueryContext(ctx, query, args...)
	if err != nil {
		return nil, err
	}
	defer func() { _ = rows.Close() }()
	out := make([]T, 0)
	for rows.Next() {
		item, err := scan(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, *item)
	}
	return out, rows.Err()
}

func (r *campaignRepository) Create(ctx context.Context, c *service.Campaign) error {
	rules, err := json.Marshal(c.Rules)
	if err != nil {
		return fmt.Errorf("encode campaign rules: %w", err)
	}
	created, err := queryCampaignRows(ctx, clientFromContext(ctx, r.client), scanCampaign, `
INSERT INTO campaigns (name, type, status, starts_at, ends_at, bonus_amount, max_grants, rules, created_by)
VALUES ($1, $2, $3, $4, $5, $6, $7, $8::jsonb, $9)
RETURNING `+campaignColumns,
		c.Name, c.Type, c.Status, c.StartsAt, c.EndsAt, c.BonusAmount, c.MaxGrants, string(rules), nullableInt64Arg(c.CreatedBy))
	if err != nil {
		return fmt.Errorf("create campaign: %w", err)
	}
	if len(created) != 1 {
		return errors.New("create campaign: no row returned")
	}
	*c = created[0]
	return nil
}

func (r *campaignRepository) GetByID(ctx context.Context, id int64) (*service.Campaign, error) {
	return getCampaign(ctx, clientFromContext(ctx, r.client), id, "")
}

func getCampaign(ctx context.Context, client *dbent.Client, id int64, suffix string) (*service.Campaign, error) {
	items, err := queryCampaignRows(ctx, client, scanCampaign,
		"SELECT "+campaignColumns+" FROM campaigns WHERE id = $1"+suffix, id)
	if err != nil {
		return nil, fmt.Errorf("get campaign: %w", err)
	}
	if len(items) == 0 {
		return nil, service.ErrCampaignNotFound
	}
	return &items[0], nil
}

func (r *campaignRepository) Update(ctx context.Context, c *service.Campaign) error {
	rules, err := json.Marshal(c.Rules)
	if err != nil {
		return fmt.Errorf("encode campaign rules: %w", err)
	}
	updated, err := queryCampaignRows(ctx, clientFromContext(ctx, r.client), scanCampaign, `
UPDATE campaigns
SET name = $2, status = $3, starts_at = $4, ends_at = $5, bonus_amount = $6, max_grants = $7,
    rules = $8::jsonb, updated_at = NOW()
WHERE id = $1
RETURNING `+campaignColumns,
		c.ID, c.Name, c.Status, c.StartsAt, c.EndsAt, c.BonusAmount, c.MaxGrants, string(rules))
	if err != nil {
		return fmt.Errorf("update campaign: %w", err)
	}
	if len(updated) == 0 {
		return service.ErrCampaignNotFound
	}
	*c = updated[0]
	return nil
}

func (r *campaignRepository) Delete(ctx context.Context, id int64) error {
	return r.WithLocked(ctx, id, func(txCtx context.Context, _ *service.Campaign) error {
		client := clientFromContext(txCtx, r.client)
		count, err := scanInt64(txCtx, client, "SELECT COUNT(*) FROM campaign_grants WHERE campaign_id = $1", id)
		if err != nil {
			return fmt.Errorf("count campaign grants: %w", err)
		}
		if count > 0 {
			return service.ErrCampaignHasRecords
		}
		if _, err := client.ExecContext(txCtx, "DELETE FROM campaigns WHERE id = $1", id); err != nil {
			return fmt.Errorf("delete campaign: %w", err)
		}
		return nil
	})
}

func (r *campaignRepository) List(ctx context.Context, params pagination.PaginationParams, filter service.CampaignListFilter) ([]service.Campaign, int64, error) {
	where, args := "WHERE TRUE", make([]any, 0, 4)
	if filter.Status != "" {
		args = append(args, filter.Status)
		where += fmt.Sprintf(" AND status = $%d", len(args))
	}
	if search := strings.TrimSpace(filter.Search); search != "" {
		args = append(args, "%"+escapeLike(search)+"%")
		where += fmt.Sprintf(" AND name ILIKE $%d", len(args))
	}
	client := clientFromContext(ctx, r.client)
	total, err := scanInt64(ctx, client, "SELECT COUNT(*) FROM campaigns "+where, args...)
	if err != nil {
		return nil, 0, fmt.Errorf("count campaigns: %w", err)
	}
	args = append(args, params.Limit(), params.Offset())
	items, err := queryCampaignRows(ctx, client, scanCampaign,
		fmt.Sprintf("SELECT %s FROM campaigns %s ORDER BY id DESC LIMIT $%d OFFSET $%d", campaignColumns, where, len(args)-1, len(args)), args...)
	if err != nil {
		return nil, 0, fmt.Errorf("list campaigns: %w", err)
	}
	return items, total, nil
}

func (r *campaignRepository) ListActive(ctx context.Context, campaignType string) ([]service.Campaign, error) {
	items, err := queryCampaignRows(ctx, clientFromContext(ctx, r.client), scanCampaign,
		"SELECT "+campaignColumns+" FROM campaigns WHERE type = $1 AND status = 'active' ORDER BY bonus_amount DESC, id", campaignType)
	if err != nil {
		return nil, fmt.Errorf("list active campaigns: %w", err)
	}
	return items, nil
}

func (r *campaignRepository) WithLocked(ctx context.Context, id int64, fn func(txCtx context.Context, c *service.Campaign) error) error {
	run := func(txCtx context.Context, client *dbent.Client) error {
		c, err := getCampaign(txCtx, client, id, " FOR UPDATE")
		if err != nil {
			return err
		}
		return fn(txCtx, c)
	}
	if tx := dbent.TxFromContext(ctx); tx != nil {
		return run(ctx, tx.Client())
	}
	tx, err := r.client.Tx(ctx)
	if err != nil {
		return fmt.Errorf("begin campaign transaction: %w", err)
	}
	defer func() { _ = tx.Rollback() }()
	if err := run(dbent.NewTxContext(ctx, tx), tx.Client()); err != nil {
		return err
	}
	if err := tx.Commit(); err != nil {
		return fmt.Errorf("commit campaign transaction: %w", err)
	}
	return nil
}

func (r *campaignRepository) GetGrantByUser(ctx context.Context, campaignID, userID int64) (*service.CampaignGrant, error) {
	items, err := queryCampaignRows(ctx, clientFromContext(ctx, r.client), scanCampaignGrant,
		"SELECT "+campaignGrantColumns+` FROM campaign_grants g JOIN campaigns c ON c.id = g.campaign_id
WHERE g.campaign_id = $1 AND g.user_id = $2`, campaignID, userID)
	if err != nil {
		return nil, fmt.Errorf("get campaign grant: %w", err)
	}
	if len(items) == 0 {
		return nil, nil
	}
	return &items[0], nil
}

func (r *campaignRepository) HasGrantedEmail(ctx context.Context, campaignID int64, emailIdentity string) (bool, error) {
	count, err := scanInt64(ctx, clientFromContext(ctx, r.client),
		"SELECT COUNT(*) FROM campaign_grants WHERE campaign_id = $1 AND email_identity = $2 AND status = 'granted'",
		campaignID, emailIdentity)
	if err != nil {
		return false, fmt.Errorf("check campaign email: %w", err)
	}
	return count > 0, nil
}

func (r *campaignRepository) CountGrantedByIP(ctx context.Context, campaignID int64, ipKey string) (int, error) {
	count, err := scanInt64(ctx, clientFromContext(ctx, r.client),
		"SELECT COUNT(*) FROM campaign_grants WHERE campaign_id = $1 AND ip_key = $2 AND status = 'granted'",
		campaignID, ipKey)
	if err != nil {
		return 0, fmt.Errorf("count campaign grants by ip: %w", err)
	}
	return int(count), nil
}

func (r *campaignRepository) SaveGrant(ctx context.Context, g *service.CampaignGrant) error {
	// 补发时 ip_key 为空，保留原注册记录里的 IP。
	result, err := clientFromContext(ctx, r.client).ExecContext(ctx, `
INSERT INTO campaign_grants (campaign_id, user_id, email, email_identity, signup_source, ip_key,
                             amount, status, reason, operator_id, granted_at)
VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11)
ON CONFLICT (campaign_id, user_id) DO UPDATE
SET email = EXCLUDED.email,
    email_identity = EXCLUDED.email_identity,
    ip_key = COALESCE(NULLIF(EXCLUDED.ip_key, ''), campaign_grants.ip_key),
    amount = EXCLUDED.amount,
    status = EXCLUDED.status,
    reason = EXCLUDED.reason,
    operator_id = EXCLUDED.operator_id,
    granted_at = EXCLUDED.granted_at
WHERE campaign_grants.status <> 'granted'`,
		g.CampaignID, g.UserID, g.Email, g.EmailIdentity, g.SignupSource, g.IPKey,
		g.Amount, g.Status, g.Reason, nullableInt64Arg(g.OperatorID), g.GrantedAt)
	if err != nil {
		return fmt.Errorf("save campaign grant: %w", err)
	}
	affected, err := result.RowsAffected()
	if err != nil {
		return fmt.Errorf("save campaign grant: %w", err)
	}
	if affected == 0 {
		return service.ErrCampaignAlreadyGranted
	}
	return nil
}

func (r *campaignRepository) CreditGrant(ctx context.Context, campaignID, userID int64, amount float64) error {
	client := clientFromContext(ctx, r.client)
	// 不走 UpdateBalance：它会累加 total_recharged，而赠送不是充值。
	result, err := client.ExecContext(ctx,
		"UPDATE users SET balance = balance + $1, updated_at = NOW() WHERE id = $2 AND deleted_at IS NULL", amount, userID)
	if err != nil {
		return fmt.Errorf("credit campaign bonus: %w", err)
	}
	affected, err := result.RowsAffected()
	if err != nil {
		return fmt.Errorf("credit campaign bonus: %w", err)
	}
	if affected == 0 {
		return service.ErrUserNotFound
	}
	if _, err := client.ExecContext(ctx,
		"UPDATE campaigns SET granted_count = granted_count + 1, granted_amount = granted_amount + $1 WHERE id = $2", amount, campaignID); err != nil {
		return fmt.Errorf("update campaign counters: %w", err)
	}
	return nil
}

func (r *campaignRepository) ListGrants(ctx context.Context, campaignID int64, params pagination.PaginationParams, filter service.CampaignGrantFilter) ([]service.CampaignGrant, int64, error) {
	where, args := "WHERE g.campaign_id = $1", []any{campaignID}
	if filter.Status != "" {
		args = append(args, filter.Status)
		where += fmt.Sprintf(" AND g.status = $%d", len(args))
	}
	if search := strings.TrimSpace(filter.Search); search != "" {
		args = append(args, "%"+escapeLike(search)+"%")
		where += fmt.Sprintf(" AND (g.email ILIKE $%d OR g.ip_key ILIKE $%d)", len(args), len(args))
	}
	client := clientFromContext(ctx, r.client)
	total, err := scanInt64(ctx, client, "SELECT COUNT(*) FROM campaign_grants g "+where, args...)
	if err != nil {
		return nil, 0, fmt.Errorf("count campaign grants: %w", err)
	}
	args = append(args, params.Limit(), params.Offset())
	items, err := queryCampaignRows(ctx, client, scanCampaignGrant,
		fmt.Sprintf("SELECT %s FROM campaign_grants g JOIN campaigns c ON c.id = g.campaign_id %s ORDER BY g.id DESC LIMIT $%d OFFSET $%d",
			campaignGrantColumns, where, len(args)-1, len(args)), args...)
	if err != nil {
		return nil, 0, fmt.Errorf("list campaign grants: %w", err)
	}
	return items, total, nil
}

func (r *campaignRepository) ListUnnotifiedGrants(ctx context.Context, userID int64) ([]service.CampaignGrant, error) {
	items, err := queryCampaignRows(ctx, clientFromContext(ctx, r.client), scanCampaignGrant,
		"SELECT "+campaignGrantColumns+` FROM campaign_grants g JOIN campaigns c ON c.id = g.campaign_id
WHERE g.user_id = $1 AND g.status = 'granted' AND g.notified_at IS NULL
ORDER BY g.id`, userID)
	if err != nil {
		return nil, fmt.Errorf("list campaign notices: %w", err)
	}
	return items, nil
}

func (r *campaignRepository) MarkGrantsNotified(ctx context.Context, userID int64) error {
	if _, err := clientFromContext(ctx, r.client).ExecContext(ctx,
		"UPDATE campaign_grants SET notified_at = NOW() WHERE user_id = $1 AND status = 'granted' AND notified_at IS NULL", userID); err != nil {
		return fmt.Errorf("mark campaign notices: %w", err)
	}
	return nil
}
