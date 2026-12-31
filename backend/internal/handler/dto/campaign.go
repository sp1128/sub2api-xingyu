package dto

import (
	"time"

	"github.com/Wei-Shaw/sub2api/internal/service"
)

// Campaign 管理端活动视图。
type Campaign struct {
	ID            int64                 `json:"id"`
	Name          string                `json:"name"`
	Type          string                `json:"type"`
	Status        string                `json:"status"`
	Phase         string                `json:"phase"`
	StartsAt      *time.Time            `json:"starts_at"`
	EndsAt        *time.Time            `json:"ends_at"`
	BonusAmount   float64               `json:"bonus_amount"`
	MaxGrants     int                   `json:"max_grants"`
	GrantedCount  int                   `json:"granted_count"`
	GrantedAmount float64               `json:"granted_amount"`
	Rules         service.CampaignRules `json:"rules"`
	CreatedAt     time.Time             `json:"created_at"`
	UpdatedAt     time.Time             `json:"updated_at"`
}

func CampaignFromService(c *service.Campaign) Campaign {
	return Campaign{
		ID:            c.ID,
		Name:          c.Name,
		Type:          c.Type,
		Status:        c.Status,
		Phase:         c.Phase(time.Now()),
		StartsAt:      c.StartsAt,
		EndsAt:        c.EndsAt,
		BonusAmount:   c.BonusAmount,
		MaxGrants:     c.MaxGrants,
		GrantedCount:  c.GrantedCount,
		GrantedAmount: c.GrantedAmount,
		Rules:         c.Rules,
		CreatedAt:     c.CreatedAt,
		UpdatedAt:     c.UpdatedAt,
	}
}

// CampaignGrant 管理端赠送记录视图。
type CampaignGrant struct {
	ID           int64      `json:"id"`
	UserID       int64      `json:"user_id"`
	Email        string     `json:"email"`
	SignupSource string     `json:"signup_source"`
	IP           string     `json:"ip"`
	Amount       float64    `json:"amount"`
	Status       string     `json:"status"`
	Reason       string     `json:"reason"`
	Manual       bool       `json:"manual"`
	GrantedAt    *time.Time `json:"granted_at"`
	CreatedAt    time.Time  `json:"created_at"`
}

func CampaignGrantFromService(g *service.CampaignGrant) CampaignGrant {
	return CampaignGrant{
		ID:           g.ID,
		UserID:       g.UserID,
		Email:        g.Email,
		SignupSource: g.SignupSource,
		IP:           g.IPKey,
		Amount:       g.Amount,
		Status:       g.Status,
		Reason:       g.Reason,
		Manual:       g.OperatorID != nil,
		GrantedAt:    g.GrantedAt,
		CreatedAt:    g.CreatedAt,
	}
}

// SignupCampaignBanner 注册页横幅（公开接口，只含展示所需字段）。
type SignupCampaignBanner struct {
	Name        string     `json:"name"`
	BonusAmount float64    `json:"bonus_amount"`
	Remaining   *int       `json:"remaining"`
	EndsAt      *time.Time `json:"ends_at"`
	BannerText  string     `json:"banner_text"`
	// EmailDomains 可获赠的邮箱域名，空表示不限；注册页据此提前告知不参与的邮箱。
	EmailDomains []string `json:"email_domains"`
}

// CampaignNotice 用户到账提示。
type CampaignNotice struct {
	ID           int64      `json:"id"`
	CampaignName string     `json:"campaign_name"`
	Amount       float64    `json:"amount"`
	GrantedAt    *time.Time `json:"granted_at"`
}
