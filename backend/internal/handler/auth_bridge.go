package handler

import (
	"log/slog"

	"github.com/Wei-Shaw/sub2api/internal/pkg/ip"
	"github.com/Wei-Shaw/sub2api/internal/pkg/response"
	"github.com/Wei-Shaw/sub2api/internal/service"

	"github.com/gin-gonic/gin"
)

// BridgeExchangeRequest 商城 SSO 票据兑换请求。字段名 bridge_token 命中审计脱敏子串，
// 且该路由在审计中间件中整体不记请求体，票据原文不落日志。
type BridgeExchangeRequest struct {
	BridgeToken string `json:"bridge_token" binding:"required"`
}

// BridgeExchange 兑换星屿机场 SSO 票据登录。
// POST /api/v1/auth/bridge/exchange
// 落地页 /auth/bridge?ticket=<JWT> 读票后立即清 URL，再调用本接口；
// 成功返回与普通登录一致的 AuthResponse（或 TOTP 挑战），前端跳控制台；
// 失败返回统一错误，前端跳登录页带错误提示。
func (h *AuthHandler) BridgeExchange(c *gin.Context) {
	var req BridgeExchangeRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		response.BadRequest(c, "Invalid request: "+err.Error())
		return
	}

	user, _, err := h.authService.ExchangeBridgeTicket(c.Request.Context(), req.BridgeToken)
	if err != nil {
		response.ErrorFrom(c, err)
		return
	}

	if err := h.ensureBackendModeAllowsUser(c.Request.Context(), user); err != nil {
		response.ErrorFrom(c, err)
		return
	}

	// 与密码登录一致：开了 TOTP 的用户必须完成 2FA 挑战后才签发正式 token。
	if h.totpService != nil && h.settingSvc.IsTotpEnabled(c.Request.Context()) && user.TotpEnabled {
		tempToken, err := h.totpService.CreateLoginSession(c.Request.Context(), user.ID, user.Email)
		if err != nil {
			response.InternalError(c, "Failed to create 2FA session")
			return
		}
		response.Success(c, TotpLoginResponse{
			Requires2FA:     true,
			TempToken:       tempToken,
			UserEmailMasked: service.MaskEmail(user.Email),
		})
		return
	}

	h.authService.RecordSuccessfulLogin(c.Request.Context(), user.ID)
	slog.Info("bridge login success", "user_id", user.ID, "client_ip", ip.GetClientIP(c))
	h.respondWithTokenPair(c, user)
}
