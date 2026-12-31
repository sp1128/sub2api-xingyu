package service

import (
	"context"
	"errors"
	"fmt"
	"math"
	"slices"
	"strings"
	"time"
	"unicode/utf8"

	infraerrors "github.com/Wei-Shaw/sub2api/internal/pkg/errors"
	"github.com/Wei-Shaw/sub2api/internal/pkg/logger"
	"github.com/Wei-Shaw/sub2api/internal/pkg/pagination"
)

// campaignSignupSources 可选的注册渠道，与 users.signup_source 的取值一致。
var campaignSignupSources = []string{"email", bridgeSignupSource, "linuxdo", "wechat", "oidc", "github", "google", "dingtalk"}

const campaignGrantTimeout = 5 * time.Second

// CampaignService 活动管理与发放。
type CampaignService struct {
	repo                 CampaignRepository
	userRepo             UserRepository
	billingCacheService  *BillingCacheService
	authCacheInvalidator APIKeyAuthCacheInvalidator
	now                  func() time.Time
}

// NewCampaignService 创建活动服务。
func NewCampaignService(
	repo CampaignRepository,
	userRepo UserRepository,
	billingCacheService *BillingCacheService,
	authCacheInvalidator APIKeyAuthCacheInvalidator,
) *CampaignService {
	return &CampaignService{
		repo:                 repo,
		userRepo:             userRepo,
		billingCacheService:  billingCacheService,
		authCacheInvalidator: authCacheInvalidator,
		now:                  time.Now,
	}
}

// CampaignInput 创建或编辑活动时管理员可填写的全部字段。
type CampaignInput struct {
	Name        string
	Type        string
	StartsAt    *time.Time
	EndsAt      *time.Time
	BonusAmount float64
	MaxGrants   int
	Rules       CampaignRules
}

func campaignInvalid(message string) error {
	return infraerrors.BadRequest("CAMPAIGN_INVALID", message)
}

// normalizeCampaignInput 校验并归一化；任何非法项直接报错，不做静默修正。
func normalizeCampaignInput(in CampaignInput) (CampaignInput, error) {
	in.Name = strings.TrimSpace(in.Name)
	if in.Name == "" || utf8.RuneCountInString(in.Name) > campaignMaxNameRunes {
		return in, campaignInvalid(fmt.Sprintf("name is required and must be at most %d characters", campaignMaxNameRunes))
	}
	if in.Type == "" {
		in.Type = CampaignTypeSignupBonus
	}
	if in.Type != CampaignTypeSignupBonus {
		return in, campaignInvalid("unsupported campaign type")
	}
	if math.IsNaN(in.BonusAmount) || in.BonusAmount < 0.01 || in.BonusAmount > campaignMaxBonusAmount {
		return in, campaignInvalid(fmt.Sprintf("bonus amount must be between 0.01 and %d", campaignMaxBonusAmount))
	}
	if in.MaxGrants < 0 || in.MaxGrants > campaignMaxGrants {
		return in, campaignInvalid(fmt.Sprintf("max grants must be between 0 and %d", campaignMaxGrants))
	}
	if in.StartsAt != nil && in.EndsAt != nil && !in.EndsAt.After(*in.StartsAt) {
		return in, campaignInvalid("end time must be after start time")
	}

	rules := in.Rules
	sources := make([]string, 0, len(rules.SignupSources))
	for _, raw := range rules.SignupSources {
		source := strings.ToLower(strings.TrimSpace(raw))
		if !slices.Contains(campaignSignupSources, source) {
			return in, campaignInvalid("unsupported signup source: " + source)
		}
		if !slices.Contains(sources, source) {
			sources = append(sources, source)
		}
	}
	if len(sources) == 0 {
		return in, campaignInvalid("at least one signup source is required")
	}
	rules.SignupSources = sources

	if rules.MaxGrantsPerIP < 0 {
		return in, campaignInvalid("max grants per ip must not be negative")
	}
	domains := make([]string, 0, len(rules.EmailDomains))
	for _, raw := range rules.EmailDomains {
		if strings.TrimSpace(raw) == "" {
			continue
		}
		domain := NormalizeRegistrationEmailDomain(raw)
		if domain == "" {
			return in, campaignInvalid("invalid email domain: " + strings.TrimSpace(raw))
		}
		if !slices.Contains(domains, domain) {
			domains = append(domains, domain)
		}
	}
	if len(domains) > campaignMaxEmailDomains {
		return in, campaignInvalid(fmt.Sprintf("at most %d email domains are allowed", campaignMaxEmailDomains))
	}
	rules.EmailDomains = domains
	rules.BannerText = strings.TrimSpace(rules.BannerText)
	if utf8.RuneCountInString(rules.BannerText) > campaignMaxBannerRunes {
		return in, campaignInvalid(fmt.Sprintf("banner text must be at most %d characters", campaignMaxBannerRunes))
	}
	in.Rules = rules
	return in, nil
}

func (in CampaignInput) applyTo(c *Campaign) {
	c.Name = in.Name
	c.Type = in.Type
	c.StartsAt = in.StartsAt
	c.EndsAt = in.EndsAt
	c.BonusAmount = in.BonusAmount
	c.MaxGrants = in.MaxGrants
	c.Rules = in.Rules
}

// Create 新建活动，初始为草稿。
func (s *CampaignService) Create(ctx context.Context, operatorID int64, input CampaignInput) (*Campaign, error) {
	input, err := normalizeCampaignInput(input)
	if err != nil {
		return nil, err
	}
	campaign := &Campaign{Status: CampaignStatusDraft}
	if operatorID > 0 {
		campaign.CreatedBy = &operatorID
	}
	input.applyTo(campaign)
	if err := s.repo.Create(ctx, campaign); err != nil {
		return nil, err
	}
	return campaign, nil
}

// Update 编辑活动。修改金额只影响之后的发放，已发放的记录不变。
func (s *CampaignService) Update(ctx context.Context, id int64, input CampaignInput) (*Campaign, error) {
	input, err := normalizeCampaignInput(input)
	if err != nil {
		return nil, err
	}
	var updated *Campaign
	err = s.repo.WithLocked(ctx, id, func(txCtx context.Context, c *Campaign) error {
		if c.Status == CampaignStatusEnded {
			return ErrCampaignEnded
		}
		input.applyTo(c)
		updated = c
		return s.repo.Update(txCtx, c)
	})
	if err != nil {
		return nil, err
	}
	return updated, nil
}

// SetStatus 切换活动状态。已结束不可恢复，避免误操作重新放开赠送。
func (s *CampaignService) SetStatus(ctx context.Context, id int64, status string) (*Campaign, error) {
	allowed := map[string][]string{
		CampaignStatusDraft:  {CampaignStatusActive},
		CampaignStatusActive: {CampaignStatusPaused, CampaignStatusEnded},
		CampaignStatusPaused: {CampaignStatusActive, CampaignStatusEnded},
	}
	var updated *Campaign
	err := s.repo.WithLocked(ctx, id, func(txCtx context.Context, c *Campaign) error {
		if !slices.Contains(allowed[c.Status], status) {
			return ErrCampaignInvalidTransition
		}
		if status == CampaignStatusActive && c.EndsAt != nil && !s.now().Before(*c.EndsAt) {
			return ErrCampaignEnded
		}
		c.Status = status
		updated = c
		return s.repo.Update(txCtx, c)
	})
	if err != nil {
		return nil, err
	}
	return updated, nil
}

func (s *CampaignService) GetByID(ctx context.Context, id int64) (*Campaign, error) {
	return s.repo.GetByID(ctx, id)
}

func (s *CampaignService) Delete(ctx context.Context, id int64) error {
	return s.repo.Delete(ctx, id)
}

func (s *CampaignService) List(ctx context.Context, params pagination.PaginationParams, filter CampaignListFilter) ([]Campaign, int64, error) {
	return s.repo.List(ctx, params, filter)
}

func (s *CampaignService) ListGrants(ctx context.Context, campaignID int64, params pagination.PaginationParams, filter CampaignGrantFilter) ([]CampaignGrant, int64, error) {
	if _, err := s.repo.GetByID(ctx, campaignID); err != nil {
		return nil, 0, err
	}
	return s.repo.ListGrants(ctx, campaignID, params, filter)
}

// GetSignupBanner 返回注册页要展示的活动；没有可展示的活动时返回 nil。
func (s *CampaignService) GetSignupBanner(ctx context.Context) (*Campaign, error) {
	campaigns, err := s.repo.ListActive(ctx, CampaignTypeSignupBonus)
	if err != nil {
		return nil, err
	}
	now := s.now()
	for i := range campaigns {
		c := &campaigns[i]
		if c.Rules.ShowBanner && c.InWindow(now) && !c.SoldOut() && c.AcceptsSource("email") {
			return c, nil
		}
	}
	return nil, nil
}

// ListNotices 返回用户尚未确认的到账提示。
func (s *CampaignService) ListNotices(ctx context.Context, userID int64) ([]CampaignGrant, error) {
	return s.repo.ListUnnotifiedGrants(ctx, userID)
}

// AckNotices 用户关闭到账提示。
func (s *CampaignService) AckNotices(ctx context.Context, userID int64) error {
	return s.repo.MarkGrantsNotified(ctx, userID)
}

// GrantSignupBonus 为刚创建的账号发放注册活动赠送，返回是否有余额到账。
//
// 每个账号最多从一个活动获赠：按赠送金额从高到低尝试，第一个成功即停止。
// 本方法不返回错误——赠送失败绝不影响注册；失败会尽力留下记录供管理员补发。
func (s *CampaignService) GrantSignupBonus(ctx context.Context, user *User, signupSource string) bool {
	if s == nil || s.repo == nil || user == nil || user.ID <= 0 || user.Role == RoleAdmin {
		return false
	}
	// 用户关闭页面不应中断已经开始的发放。
	ctx, cancel := context.WithTimeout(context.WithoutCancel(ctx), campaignGrantTimeout)
	defer cancel()

	campaigns, err := s.repo.ListActive(ctx, CampaignTypeSignupBonus)
	if err != nil {
		logger.LegacyPrintf("service.campaign", "[Campaign] list active campaigns failed: user_id=%d err=%v", user.ID, err)
		return false
	}
	for i := range campaigns {
		if !campaigns[i].InWindow(s.now()) || !campaigns[i].AcceptsSource(signupSource) {
			continue
		}
		grant := s.newGrant(ctx, &campaigns[i], user, signupSource)
		granted, err := s.tryGrant(ctx, grant)
		if err != nil {
			logger.LegacyPrintf("service.campaign", "[Campaign] grant failed: campaign_id=%d user_id=%d err=%v", grant.CampaignID, user.ID, err)
			s.recordGrantError(ctx, grant)
			continue
		}
		if granted {
			s.invalidateBalanceCaches(ctx, user.ID)
			return true
		}
	}
	return false
}

func (s *CampaignService) newGrant(ctx context.Context, c *Campaign, user *User, signupSource string) *CampaignGrant {
	return &CampaignGrant{
		CampaignID:    c.ID,
		UserID:        user.ID,
		Email:         user.Email,
		EmailIdentity: NormalizeEmailForAliasDedup(user.Email),
		SignupSource:  signupSource,
		IPKey:         campaignIPKey(signupClientIPFromContext(ctx)),
	}
}

func (s *CampaignService) tryGrant(ctx context.Context, grant *CampaignGrant) (bool, error) {
	granted := false
	err := s.repo.WithLocked(ctx, grant.CampaignID, func(txCtx context.Context, c *Campaign) error {
		// 等锁期间活动可能被暂停、结束或改规则，以锁内状态为准。
		if !c.InWindow(s.now()) || !c.AcceptsSource(grant.SignupSource) {
			return nil
		}
		existing, err := s.repo.GetGrantByUser(txCtx, c.ID, grant.UserID)
		if err != nil {
			return err
		}
		if existing != nil {
			return nil
		}
		reason, err := s.rejectReason(txCtx, c, grant)
		if err != nil {
			return err
		}
		if reason != "" {
			grant.Status = CampaignGrantStatusRejected
			grant.Reason = reason
			return s.repo.SaveGrant(txCtx, grant)
		}
		if err := s.commitGrant(txCtx, c, grant); err != nil {
			return err
		}
		granted = true
		return nil
	})
	return granted && err == nil, err
}

// rejectReason 返回不发放的原因，空串表示可以发放。
// 名额放在最后判断：被记为 sold_out 的都是本来符合条件的人，方便加名额后补发。
func (s *CampaignService) rejectReason(ctx context.Context, c *Campaign, grant *CampaignGrant) (string, error) {
	if !c.AcceptsEmail(grant.Email) {
		return CampaignRejectEmailDomain, nil
	}
	duplicated, err := s.repo.HasGrantedEmail(ctx, c.ID, grant.EmailIdentity)
	if err != nil {
		return "", err
	}
	if duplicated {
		return CampaignRejectDuplicateEmail, nil
	}
	if c.Rules.MaxGrantsPerIP > 0 && grant.IPKey != "" {
		count, err := s.repo.CountGrantedByIP(ctx, c.ID, grant.IPKey)
		if err != nil {
			return "", err
		}
		if count >= c.Rules.MaxGrantsPerIP {
			return CampaignRejectIPLimit, nil
		}
	}
	if c.SoldOut() {
		return CampaignRejectSoldOut, nil
	}
	return "", nil
}

func (s *CampaignService) commitGrant(ctx context.Context, c *Campaign, grant *CampaignGrant) error {
	now := s.now()
	grant.Status = CampaignGrantStatusGranted
	grant.Reason = ""
	grant.Amount = c.BonusAmount
	grant.GrantedAt = &now
	if err := s.repo.SaveGrant(ctx, grant); err != nil {
		return err
	}
	return s.repo.CreditGrant(ctx, c.ID, grant.UserID, grant.Amount)
}

func (s *CampaignService) recordGrantError(ctx context.Context, grant *CampaignGrant) {
	grant.Status = CampaignGrantStatusRejected
	grant.Reason = CampaignRejectError
	grant.Amount = 0
	grant.GrantedAt = nil
	if err := s.repo.SaveGrant(ctx, grant); err != nil && !errors.Is(err, ErrCampaignAlreadyGranted) {
		logger.LegacyPrintf("service.campaign", "[Campaign] record grant error failed: campaign_id=%d user_id=%d err=%v", grant.CampaignID, grant.UserID, err)
	}
}

// ManualGrant 管理员补发。跳过时间、渠道、域名和 IP 规则，但仍受名额限制，
// 且同一用户、同一收件箱只能获赠一次；名额不足时需先调高名额。
func (s *CampaignService) ManualGrant(ctx context.Context, campaignID, userID, operatorID int64) (*CampaignGrant, error) {
	user, err := s.userRepo.GetByID(ctx, userID)
	if err != nil {
		return nil, err
	}
	grant := &CampaignGrant{
		CampaignID:    campaignID,
		UserID:        user.ID,
		Email:         user.Email,
		EmailIdentity: NormalizeEmailForAliasDedup(user.Email),
		SignupSource:  user.SignupSource,
	}
	if operatorID > 0 {
		grant.OperatorID = &operatorID
	}
	err = s.repo.WithLocked(ctx, campaignID, func(txCtx context.Context, c *Campaign) error {
		if c.Status == CampaignStatusDraft {
			return ErrCampaignNotStarted
		}
		duplicated, err := s.repo.HasGrantedEmail(txCtx, c.ID, grant.EmailIdentity)
		if err != nil {
			return err
		}
		if duplicated {
			return ErrCampaignAlreadyGranted
		}
		if c.SoldOut() {
			return ErrCampaignSoldOut
		}
		return s.commitGrant(txCtx, c, grant)
	})
	if err != nil {
		return nil, err
	}
	s.invalidateBalanceCaches(ctx, userID)
	return grant, nil
}

func (s *CampaignService) invalidateBalanceCaches(ctx context.Context, userID int64) {
	if s.authCacheInvalidator != nil {
		s.authCacheInvalidator.InvalidateAuthCacheByUserID(ctx, userID)
	}
	if s.billingCacheService != nil {
		if err := s.billingCacheService.InvalidateUserBalance(ctx, userID); err != nil {
			logger.LegacyPrintf("service.campaign", "[Campaign] invalidate balance cache failed: user_id=%d err=%v", userID, err)
		}
	}
}
