//go:build integration

package repository

import (
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/Wei-Shaw/sub2api/internal/handler/admin"
	"github.com/Wei-Shaw/sub2api/internal/service"
	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/require"
)

// 管理端接口从建草稿到补发的完整流程（真实数据库，不含鉴权中间件）。
func TestCampaignAdminHTTPFlow(t *testing.T) {
	gin.SetMode(gin.TestMode)
	svc := service.NewCampaignService(NewCampaignRepository(integrationEntClient), NewUserRepository(integrationEntClient, integrationDB), nil, nil)
	h := admin.NewCampaignHandler(svc)
	r := gin.New()
	r.GET("/campaigns", h.List)
	r.POST("/campaigns", h.Create)
	r.GET("/campaigns/:id", h.GetByID)
	r.PUT("/campaigns/:id", h.Update)
	r.DELETE("/campaigns/:id", h.Delete)
	r.POST("/campaigns/:id/status", h.SetStatus)
	r.GET("/campaigns/:id/grants", h.ListGrants)
	r.POST("/campaigns/:id/grants", h.ManualGrant)

	call := func(method, path, body string, wantStatus int) map[string]any {
		t.Helper()
		req := httptest.NewRequest(method, path, strings.NewReader(body))
		req.Header.Set("Content-Type", "application/json")
		w := httptest.NewRecorder()
		r.ServeHTTP(w, req)
		require.Equal(t, wantStatus, w.Code, w.Body.String())
		var out map[string]any
		require.NoError(t, json.Unmarshal(w.Body.Bytes(), &out))
		return out
	}
	data := func(out map[string]any) map[string]any {
		t.Helper()
		d, ok := out["data"].(map[string]any)
		require.True(t, ok)
		return d
	}

	const body = `{"name":"HTTP 流程","type":"signup_bonus","starts_at":null,"ends_at":"2099-01-01T00:00:00Z","bonus_amount":%s,"max_grants":2,
		"rules":{"signup_sources":["email"],"max_grants_per_ip":2,"email_domains":["@QQ.com"],"show_banner":true,"banner_text":""}}`

	require.Equal(t, "CAMPAIGN_INVALID", call(http.MethodPost, "/campaigns", fmt.Sprintf(body, "-5"), http.StatusBadRequest)["reason"])
	created := data(call(http.MethodPost, "/campaigns", fmt.Sprintf(body, "5"), http.StatusOK))
	path := fmt.Sprintf("/campaigns/%d", int64(created["id"].(float64)))
	t.Cleanup(func() { _, _ = integrationDB.Exec("DELETE FROM campaigns WHERE id = $1", int64(created["id"].(float64))) })
	require.Equal(t, "draft", created["phase"])

	user := newCommittedCampaignUser(t, "http")
	grantBody := fmt.Sprintf(`{"user_id":%d}`, user.ID)
	call(http.MethodPost, path+"/grants", grantBody, http.StatusConflict)
	require.Equal(t, "running", data(call(http.MethodPost, path+"/status", `{"status":"active"}`, http.StatusOK))["phase"])

	grant := data(call(http.MethodPost, path+"/grants", grantBody, http.StatusOK))
	require.Equal(t, "granted", grant["status"])
	require.Equal(t, "CAMPAIGN_ALREADY_GRANTED", call(http.MethodPost, path+"/grants", grantBody, http.StatusConflict)["reason"])
	call(http.MethodPost, path+"/grants", `{"user_id":999999999}`, http.StatusNotFound)

	records := data(call(http.MethodGet, path+"/grants?status=granted&search="+user.Email, "", http.StatusOK))
	require.EqualValues(t, 1, records["total"])

	updated := data(call(http.MethodPut, path, fmt.Sprintf(body, "3"), http.StatusOK))
	require.EqualValues(t, 1, updated["granted_count"])
	require.EqualValues(t, 3, updated["bonus_amount"])

	require.Equal(t, "CAMPAIGN_HAS_RECORDS", call(http.MethodDelete, path, "", http.StatusConflict)["reason"])
	require.Equal(t, "ended", data(call(http.MethodPost, path+"/status", `{"status":"ended"}`, http.StatusOK))["phase"])
	call(http.MethodPost, path+"/status", `{"status":"active"}`, http.StatusConflict)
	call(http.MethodGet, "/campaigns/abc", "", http.StatusBadRequest)
}
