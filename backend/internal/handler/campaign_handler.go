package handler

import (
	"github.com/Wei-Shaw/sub2api/internal/handler/dto"
	"github.com/Wei-Shaw/sub2api/internal/pkg/ip"
	"github.com/Wei-Shaw/sub2api/internal/pkg/response"
	middleware2 "github.com/Wei-Shaw/sub2api/internal/server/middleware"
	"github.com/Wei-Shaw/sub2api/internal/service"

	"github.com/gin-gonic/gin"
)

// CampaignHandler 面向访客与用户的活动接口。
type CampaignHandler struct {
	campaignService *service.CampaignService
}

func NewCampaignHandler(campaignService *service.CampaignService) *CampaignHandler {
	return &CampaignHandler{campaignService: campaignService}
}

// SignupClientIP 把注册方 IP 放入请求上下文。IP 解析口径与注册限流一致，不直接信任转发头。
func SignupClientIP() gin.HandlerFunc {
	return func(c *gin.Context) {
		c.Request = c.Request.WithContext(service.WithSignupClientIP(c.Request.Context(), ip.GetSecurityClientIP(c, false)))
		c.Next()
	}
}

// GetSignupBanner 注册页活动横幅；没有进行中的活动时 data 为 null。
// GET /api/v1/settings/signup-campaign
func (h *CampaignHandler) GetSignupBanner(c *gin.Context) {
	campaign, err := h.campaignService.GetSignupBanner(c.Request.Context())
	if err != nil {
		response.ErrorFrom(c, err)
		return
	}
	if campaign == nil {
		response.Success(c, nil)
		return
	}
	response.Success(c, dto.SignupCampaignBanner{
		Name:         campaign.Name,
		BonusAmount:  campaign.BonusAmount,
		Remaining:    campaign.Remaining(),
		EndsAt:       campaign.EndsAt,
		BannerText:   campaign.Rules.BannerText,
		EmailDomains: append([]string{}, campaign.Rules.EmailDomains...),
	})
}

// ListNotices 当前用户未确认的到账提示。
// GET /api/v1/campaigns/notices
func (h *CampaignHandler) ListNotices(c *gin.Context) {
	subject, ok := middleware2.GetAuthSubjectFromContext(c)
	if !ok {
		response.Unauthorized(c, "User not found in context")
		return
	}
	grants, err := h.campaignService.ListNotices(c.Request.Context(), subject.UserID)
	if err != nil {
		response.ErrorFrom(c, err)
		return
	}
	out := make([]dto.CampaignNotice, 0, len(grants))
	for _, g := range grants {
		out = append(out, dto.CampaignNotice{ID: g.ID, CampaignName: g.CampaignName, Amount: g.Amount, GrantedAt: g.GrantedAt})
	}
	response.Success(c, out)
}

// AckNotices 关闭到账提示。
// POST /api/v1/campaigns/notices/ack
func (h *CampaignHandler) AckNotices(c *gin.Context) {
	subject, ok := middleware2.GetAuthSubjectFromContext(c)
	if !ok {
		response.Unauthorized(c, "User not found in context")
		return
	}
	if err := h.campaignService.AckNotices(c.Request.Context(), subject.UserID); err != nil {
		response.ErrorFrom(c, err)
		return
	}
	response.Success(c, gin.H{"message": "ok"})
}
