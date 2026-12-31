package admin

import (
	"strconv"
	"strings"
	"time"

	"github.com/Wei-Shaw/sub2api/internal/handler/dto"
	"github.com/Wei-Shaw/sub2api/internal/pkg/pagination"
	"github.com/Wei-Shaw/sub2api/internal/pkg/response"
	"github.com/Wei-Shaw/sub2api/internal/service"

	"github.com/gin-gonic/gin"
)

// CampaignHandler 活动管理。
type CampaignHandler struct {
	campaignService *service.CampaignService
}

func NewCampaignHandler(campaignService *service.CampaignService) *CampaignHandler {
	return &CampaignHandler{campaignService: campaignService}
}

// CampaignRequest 创建与编辑共用；编辑为整体覆盖。字段校验在服务层统一完成。
type CampaignRequest struct {
	Name        string                `json:"name"`
	Type        string                `json:"type"`
	StartsAt    *time.Time            `json:"starts_at"`
	EndsAt      *time.Time            `json:"ends_at"`
	BonusAmount float64               `json:"bonus_amount"`
	MaxGrants   int                   `json:"max_grants"`
	Rules       service.CampaignRules `json:"rules"`
}

func (r CampaignRequest) toInput() service.CampaignInput {
	return service.CampaignInput{
		Name:        r.Name,
		Type:        r.Type,
		StartsAt:    r.StartsAt,
		EndsAt:      r.EndsAt,
		BonusAmount: r.BonusAmount,
		MaxGrants:   r.MaxGrants,
		Rules:       r.Rules,
	}
}

type campaignStatusRequest struct {
	Status string `json:"status" binding:"required"`
}

type campaignManualGrantRequest struct {
	UserID int64 `json:"user_id" binding:"required,min=1"`
}

func parseCampaignID(c *gin.Context) (int64, bool) {
	id, err := strconv.ParseInt(c.Param("id"), 10, 64)
	if err != nil || id <= 0 {
		response.BadRequest(c, "Invalid campaign ID")
		return 0, false
	}
	return id, true
}

// List GET /api/v1/admin/campaigns
func (h *CampaignHandler) List(c *gin.Context) {
	page, pageSize := response.ParsePagination(c)
	items, total, err := h.campaignService.List(c.Request.Context(),
		pagination.PaginationParams{Page: page, PageSize: pageSize},
		service.CampaignListFilter{Status: c.Query("status"), Search: strings.TrimSpace(c.Query("search"))})
	if err != nil {
		response.ErrorFrom(c, err)
		return
	}
	out := make([]dto.Campaign, 0, len(items))
	for i := range items {
		out = append(out, dto.CampaignFromService(&items[i]))
	}
	response.Paginated(c, out, total, page, pageSize)
}

// GetByID GET /api/v1/admin/campaigns/:id
func (h *CampaignHandler) GetByID(c *gin.Context) {
	id, ok := parseCampaignID(c)
	if !ok {
		return
	}
	campaign, err := h.campaignService.GetByID(c.Request.Context(), id)
	respondCampaign(c, campaign, err)
}

// Create POST /api/v1/admin/campaigns
func (h *CampaignHandler) Create(c *gin.Context) {
	var req CampaignRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		response.BadRequest(c, "Invalid request: "+err.Error())
		return
	}
	campaign, err := h.campaignService.Create(c.Request.Context(), getAdminIDFromContext(c), req.toInput())
	respondCampaign(c, campaign, err)
}

// Update PUT /api/v1/admin/campaigns/:id
func (h *CampaignHandler) Update(c *gin.Context) {
	id, ok := parseCampaignID(c)
	if !ok {
		return
	}
	var req CampaignRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		response.BadRequest(c, "Invalid request: "+err.Error())
		return
	}
	campaign, err := h.campaignService.Update(c.Request.Context(), id, req.toInput())
	respondCampaign(c, campaign, err)
}

// SetStatus POST /api/v1/admin/campaigns/:id/status
func (h *CampaignHandler) SetStatus(c *gin.Context) {
	id, ok := parseCampaignID(c)
	if !ok {
		return
	}
	var req campaignStatusRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		response.BadRequest(c, "Invalid request: "+err.Error())
		return
	}
	campaign, err := h.campaignService.SetStatus(c.Request.Context(), id, req.Status)
	respondCampaign(c, campaign, err)
}

// Delete DELETE /api/v1/admin/campaigns/:id
func (h *CampaignHandler) Delete(c *gin.Context) {
	id, ok := parseCampaignID(c)
	if !ok {
		return
	}
	if err := h.campaignService.Delete(c.Request.Context(), id); err != nil {
		response.ErrorFrom(c, err)
		return
	}
	response.Success(c, gin.H{"message": "ok"})
}

// ListGrants GET /api/v1/admin/campaigns/:id/grants
func (h *CampaignHandler) ListGrants(c *gin.Context) {
	id, ok := parseCampaignID(c)
	if !ok {
		return
	}
	page, pageSize := response.ParsePagination(c)
	items, total, err := h.campaignService.ListGrants(c.Request.Context(), id,
		pagination.PaginationParams{Page: page, PageSize: pageSize},
		service.CampaignGrantFilter{Status: c.Query("status"), Search: strings.TrimSpace(c.Query("search"))})
	if err != nil {
		response.ErrorFrom(c, err)
		return
	}
	out := make([]dto.CampaignGrant, 0, len(items))
	for i := range items {
		out = append(out, dto.CampaignGrantFromService(&items[i]))
	}
	response.Paginated(c, out, total, page, pageSize)
}

// ManualGrant POST /api/v1/admin/campaigns/:id/grants
func (h *CampaignHandler) ManualGrant(c *gin.Context) {
	id, ok := parseCampaignID(c)
	if !ok {
		return
	}
	var req campaignManualGrantRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		response.BadRequest(c, "Invalid request: "+err.Error())
		return
	}
	grant, err := h.campaignService.ManualGrant(c.Request.Context(), id, req.UserID, getAdminIDFromContext(c))
	if err != nil {
		response.ErrorFrom(c, err)
		return
	}
	response.Success(c, dto.CampaignGrantFromService(grant))
}

func respondCampaign(c *gin.Context, campaign *service.Campaign, err error) {
	if err != nil {
		response.ErrorFrom(c, err)
		return
	}
	response.Success(c, dto.CampaignFromService(campaign))
}
