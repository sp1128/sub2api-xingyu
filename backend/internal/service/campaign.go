package service

import (
	"context"
	"net/netip"
	"strings"
	"time"

	infraerrors "github.com/Wei-Shaw/sub2api/internal/pkg/errors"
	"github.com/Wei-Shaw/sub2api/internal/pkg/pagination"
)

// 活动类型。新增类型时在此登记，并在 CampaignService 中实现对应的触发入口。
const (
	// CampaignTypeSignupBonus 注册送额度：活动期间新建的账号自动获得赠送余额。
	CampaignTypeSignupBonus = "signup_bonus"
)

// 管理员设置的活动状态（落库值）。
const (
	CampaignStatusDraft  = "draft"
	CampaignStatusActive = "active"
	CampaignStatusPaused = "paused"
	CampaignStatusEnded  = "ended"
)

// 活动阶段：由状态、起止时间和名额推导，仅用于展示与发放判定，不落库。
const (
	CampaignPhaseDraft     = "draft"
	CampaignPhaseScheduled = "scheduled"
	CampaignPhaseRunning   = "running"
	CampaignPhaseSoldOut   = "sold_out"
	CampaignPhasePaused    = "paused"
	CampaignPhaseEnded     = "ended"
)

// 赠送记录状态与未赠送原因。
const (
	CampaignGrantStatusGranted  = "granted"
	CampaignGrantStatusRejected = "rejected"

	CampaignRejectSoldOut        = "sold_out"
	CampaignRejectEmailDomain    = "email_domain"
	CampaignRejectDuplicateEmail = "duplicate_email"
	CampaignRejectIPLimit        = "ip_limit"
	CampaignRejectError          = "error"
)

const (
	campaignMaxNameRunes    = 100
	campaignMaxBannerRunes  = 200
	campaignMaxBonusAmount  = 1000
	campaignMaxGrants       = 1_000_000
	campaignMaxEmailDomains = 200
)

var (
	ErrCampaignNotFound          = infraerrors.NotFound("CAMPAIGN_NOT_FOUND", "campaign not found")
	ErrCampaignInvalidTransition = infraerrors.Conflict("CAMPAIGN_INVALID_TRANSITION", "campaign status cannot be changed this way")
	ErrCampaignEnded             = infraerrors.Conflict("CAMPAIGN_ENDED", "campaign has already ended")
	ErrCampaignNotStarted        = infraerrors.Conflict("CAMPAIGN_NOT_STARTED", "campaign has not started")
	ErrCampaignHasRecords        = infraerrors.Conflict("CAMPAIGN_HAS_RECORDS", "campaign with grant records cannot be deleted")
	ErrCampaignSoldOut           = infraerrors.Conflict("CAMPAIGN_SOLD_OUT", "campaign has no remaining quota")
	ErrCampaignAlreadyGranted    = infraerrors.Conflict("CAMPAIGN_ALREADY_GRANTED", "this user or mailbox has already received the bonus")
)

// CampaignRules 活动规则（JSONB）。
type CampaignRules struct {
	// SignupSources 参与的注册渠道，取值同 users.signup_source；不在名单内的渠道不参与、也不留记录。
	SignupSources []string `json:"signup_sources"`
	// MaxGrantsPerIP 同一 IP 在整个活动期间最多获赠的账号数，0 表示不限。
	MaxGrantsPerIP int `json:"max_grants_per_ip"`
	// EmailDomains 允许获赠的邮箱域名，空表示不限。名单外的邮箱照常注册，只是不送。
	EmailDomains []string `json:"email_domains"`
	// ShowBanner 是否在注册页展示活动横幅。
	ShowBanner bool `json:"show_banner"`
	// BannerText 横幅附加说明，可空。
	BannerText string `json:"banner_text"`
}

// Campaign 一次活动。
type Campaign struct {
	ID            int64
	Name          string
	Type          string
	Status        string
	StartsAt      *time.Time
	EndsAt        *time.Time
	BonusAmount   float64
	MaxGrants     int
	GrantedCount  int
	GrantedAmount float64
	Rules         CampaignRules
	CreatedBy     *int64
	CreatedAt     time.Time
	UpdatedAt     time.Time
}

// SoldOut 名额是否已发完。
func (c *Campaign) SoldOut() bool {
	return c.MaxGrants > 0 && c.GrantedCount >= c.MaxGrants
}

// Remaining 剩余名额；不限名额时返回 nil。
func (c *Campaign) Remaining() *int {
	if c.MaxGrants <= 0 {
		return nil
	}
	left := max(c.MaxGrants-c.GrantedCount, 0)
	return &left
}

// InWindow 活动是否处于启用状态且在起止时间内（含开始时刻，不含结束时刻），不考虑名额。
func (c *Campaign) InWindow(now time.Time) bool {
	if c.Status != CampaignStatusActive {
		return false
	}
	if c.StartsAt != nil && now.Before(*c.StartsAt) {
		return false
	}
	return c.EndsAt == nil || now.Before(*c.EndsAt)
}

// Phase 推导当前阶段。
func (c *Campaign) Phase(now time.Time) string {
	switch {
	case c.Status == CampaignStatusDraft:
		return CampaignPhaseDraft
	case c.Status == CampaignStatusEnded, c.EndsAt != nil && !now.Before(*c.EndsAt):
		return CampaignPhaseEnded
	case c.Status == CampaignStatusPaused:
		return CampaignPhasePaused
	case c.StartsAt != nil && now.Before(*c.StartsAt):
		return CampaignPhaseScheduled
	case c.SoldOut():
		return CampaignPhaseSoldOut
	default:
		return CampaignPhaseRunning
	}
}

// AcceptsSource 该注册渠道是否参与活动。
func (c *Campaign) AcceptsSource(source string) bool {
	for _, item := range c.Rules.SignupSources {
		if item == source {
			return true
		}
	}
	return false
}

// AcceptsEmail 该邮箱域名是否在可获赠范围内。
func (c *Campaign) AcceptsEmail(email string) bool {
	if len(c.Rules.EmailDomains) == 0 {
		return true
	}
	domain := RegistrationEmailDomain(email)
	for _, item := range c.Rules.EmailDomains {
		if item == domain {
			return true
		}
	}
	return false
}

// CampaignGrant 一条赠送（或未赠送）记录，每个活动每个用户最多一条。
type CampaignGrant struct {
	ID            int64
	CampaignID    int64
	CampaignName  string
	UserID        int64
	Email         string
	EmailIdentity string
	SignupSource  string
	IPKey         string
	Amount        float64
	Status        string
	Reason        string
	OperatorID    *int64
	GrantedAt     *time.Time
	CreatedAt     time.Time
}

// CampaignListFilter 活动列表筛选。
type CampaignListFilter struct {
	Status string
	Search string
}

// CampaignGrantFilter 赠送记录筛选。
type CampaignGrantFilter struct {
	Status string
	Search string
}

// CampaignRepository 活动仓储。
type CampaignRepository interface {
	Create(ctx context.Context, c *Campaign) error
	GetByID(ctx context.Context, id int64) (*Campaign, error)
	// Update 只写管理员可编辑字段与状态，不写发放计数，避免覆盖并发发放的递增。
	Update(ctx context.Context, c *Campaign) error
	// Delete 仅删除没有任何赠送记录的活动，否则返回 ErrCampaignHasRecords。
	Delete(ctx context.Context, id int64) error
	List(ctx context.Context, params pagination.PaginationParams, filter CampaignListFilter) ([]Campaign, int64, error)
	// ListActive 返回指定类型、状态为 active 的活动，赠送金额高的在前。
	ListActive(ctx context.Context, campaignType string) ([]Campaign, error)

	// WithLocked 开启事务并以 FOR UPDATE 锁定活动行后执行 fn，fn 返回错误则整体回滚。
	// 同一活动的发放与管理员修改因此串行，名额与 IP 计数在 fn 内是准确的。
	WithLocked(ctx context.Context, id int64, fn func(txCtx context.Context, c *Campaign) error) error
	GetGrantByUser(ctx context.Context, campaignID, userID int64) (*CampaignGrant, error)
	HasGrantedEmail(ctx context.Context, campaignID int64, emailIdentity string) (bool, error)
	CountGrantedByIP(ctx context.Context, campaignID int64, ipKey string) (int, error)
	// SaveGrant 写入记录；同一用户已有未赠送记录时改写它，已赠送的记录不会被改写
	// 并返回 ErrCampaignAlreadyGranted。
	SaveGrant(ctx context.Context, grant *CampaignGrant) error
	// CreditGrant 给用户加余额并递增活动计数，须与 SaveGrant 在同一事务内调用。
	CreditGrant(ctx context.Context, campaignID, userID int64, amount float64) error

	ListGrants(ctx context.Context, campaignID int64, params pagination.PaginationParams, filter CampaignGrantFilter) ([]CampaignGrant, int64, error)
	ListUnnotifiedGrants(ctx context.Context, userID int64) ([]CampaignGrant, error)
	MarkGrantsNotified(ctx context.Context, userID int64) error
}

type signupClientIPKey struct{}

// WithSignupClientIP 在请求上下文中携带注册方 IP，供活动同 IP 限额使用。
// 建号入口分散在邮箱注册、机场登录与第三方登录，走上下文可避免逐个改函数签名。
func WithSignupClientIP(ctx context.Context, clientIP string) context.Context {
	return context.WithValue(ctx, signupClientIPKey{}, clientIP)
}

func signupClientIPFromContext(ctx context.Context) string {
	value, _ := ctx.Value(signupClientIPKey{}).(string)
	return value
}

var campaignSharedAddressSpace = netip.MustParsePrefix("100.64.0.0/10")

// campaignIPKey 归一化限额用 IP：IPv4 取原值；IPv6 取 /64（单个用户通常拥有整段）。
// 内网、回环等地址说明没拿到真实 IP，返回空串不参与限额，避免误伤所有人。
func campaignIPKey(raw string) string {
	addr, err := netip.ParseAddr(strings.TrimSpace(raw))
	if err != nil {
		return ""
	}
	addr = addr.Unmap().WithZone("")
	if !addr.IsGlobalUnicast() || addr.IsPrivate() || campaignSharedAddressSpace.Contains(addr) {
		return ""
	}
	if addr.Is4() {
		return addr.String()
	}
	prefix, err := addr.Prefix(64)
	if err != nil {
		return ""
	}
	return prefix.String()
}
