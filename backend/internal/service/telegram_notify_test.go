//go:build unit

package service

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/Wei-Shaw/sub2api/internal/config"

	"github.com/stretchr/testify/require"
)

func newTGTestService(serverURL string) *TelegramNotifyService {
	cfg := &config.Config{}
	cfg.XingyuTG.BotToken = "test-bot-token"
	cfg.XingyuTG.AdminChatID = "12345"
	cfg.XingyuTG.LargeRechargeCNY = 100
	cfg.XingyuTG.APIBase = serverURL
	svc := NewTelegramNotifyService(cfg)
	svc.sleep = func(time.Duration) {}
	return svc
}

func TestTelegramNotify_UnconfiguredSkips(t *testing.T) {
	svc := NewTelegramNotifyService(&config.Config{})
	require.False(t, svc.Configured())
	// 未配置时全部静默跳过，不 panic、不发请求。
	svc.NotifyUserRegistered("a@example.com", "email")
	svc.NotifyRecharge(RechargeNotifyInput{Email: "a@example.com", PayAmountCNY: 10})
	svc.NotifyCallbackAnomaly("easypay", "sub2_x", "验签失败")
}

func TestTelegramNotify_SendSuccess(t *testing.T) {
	var gotPath string
	var gotBody map[string]any
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotPath = r.URL.Path
		body, _ := io.ReadAll(r.Body)
		_ = json.Unmarshal(body, &gotBody)
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write([]byte(`{"ok":true}`))
	}))
	defer server.Close()

	svc := newTGTestService(server.URL)
	require.True(t, svc.Configured())
	err := svc.sendWithRetry(context.Background(), "hello")
	require.NoError(t, err)
	require.Equal(t, "/bottest-bot-token/sendMessage", gotPath)
	require.Equal(t, "12345", gotBody["chat_id"])
	require.Equal(t, "hello", gotBody["text"])
	_, hasParseMode := gotBody["parse_mode"]
	require.False(t, hasParseMode, "纯文本发送，不设 parse_mode")
}

func TestTelegramNotify_RetryOn5xxThenSuccess(t *testing.T) {
	var calls atomic.Int32
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if calls.Add(1) < 3 {
			w.WriteHeader(http.StatusBadGateway)
			_, _ = w.Write([]byte(`{"ok":false,"description":"bad gateway"}`))
			return
		}
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write([]byte(`{"ok":true}`))
	}))
	defer server.Close()

	svc := newTGTestService(server.URL)
	require.NoError(t, svc.sendWithRetry(context.Background(), "hello"))
	require.Equal(t, int32(3), calls.Load())
}

func TestTelegramNotify_NoRetryOn4xxAndNoTokenInError(t *testing.T) {
	var calls atomic.Int32
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		calls.Add(1)
		w.WriteHeader(http.StatusBadRequest)
		_, _ = w.Write([]byte(`{"ok":false,"description":"chat not found"}`))
	}))
	defer server.Close()

	svc := newTGTestService(server.URL)
	err := svc.sendWithRetry(context.Background(), "hello")
	require.Error(t, err)
	require.Equal(t, int32(1), calls.Load(), "永久性 4xx 不重试")
	require.NotContains(t, err.Error(), "test-bot-token", "错误文案不得含 bot token")
}

func TestFormatTGRecharge_AmountSemantics(t *testing.T) {
	now := time.Date(2026, 12, 31, 16, 0, 0, 0, time.Local)
	text := formatTGRecharge(RechargeNotifyInput{
		Email:           "user@example.com",
		PayAmountCNY:    30,
		CreditedBalance: 300,
		CurrentBalance:  "315.50",
		Channel:         "alipay",
		OrderID:         88,
	}, 100, now)
	require.Contains(t, text, "充值到账")
	require.NotContains(t, text, "大额")
	require.Contains(t, text, "实付：¥30.00")
	require.Contains(t, text, "到账余额：$300.00")
	require.Contains(t, text, "当前余额：$315.50")
	require.Contains(t, text, "通道：支付宝")
	require.Contains(t, text, "订单：#88")
}

func TestFormatTGRecharge_LargeThreshold(t *testing.T) {
	now := time.Now()
	large := formatTGRecharge(RechargeNotifyInput{
		Email: "u@example.com", PayAmountCNY: 100, CreditedBalance: 1000, Channel: "wxpay", OrderID: 1,
	}, 100, now)
	require.Contains(t, large, "大额充值到账")
	require.Contains(t, large, "通道：微信")

	below := formatTGRecharge(RechargeNotifyInput{
		Email: "u@example.com", PayAmountCNY: 99.99, CreditedBalance: 999.9, Channel: "wxpay", OrderID: 2,
	}, 100, now)
	require.NotContains(t, below, "大额")
}

func TestFormatTGUserRegistered_SourceLabels(t *testing.T) {
	now := time.Now()
	require.Contains(t, formatTGUserRegistered("a@example.com", "email", now), "邮箱自注册")
	require.Contains(t, formatTGUserRegistered("a@example.com", "xingyu-store", now), "商城账号互通")
}

func TestTelegramNotify_AnomalyThrottle(t *testing.T) {
	var calls atomic.Int32
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		calls.Add(1)
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write([]byte(`{"ok":true}`))
	}))
	defer server.Close()

	svc := newTGTestService(server.URL)
	now := time.Now()
	svc.now = func() time.Time { return now }

	svc.NotifyCallbackAnomaly("easypay", "sub2_1", "验签失败")
	svc.NotifyCallbackAnomaly("easypay", "sub2_2", "验签失败")
	svc.NotifyCallbackAnomaly("easypay", "sub2_3", "验签失败")
	// 不同原因不节流
	svc.NotifyCallbackAnomaly("easypay", "sub2_4", "入账处理失败")

	require.Eventually(t, func() bool { return calls.Load() == 2 },
		2*time.Second, 10*time.Millisecond, "同类异常 1 分钟内只发一条")

	// 窗口过后可再发，并汇总抑制数
	now = now.Add(2 * time.Minute)
	svc.NotifyCallbackAnomaly("easypay", "sub2_5", "验签失败")
	require.Eventually(t, func() bool { return calls.Load() == 3 },
		2*time.Second, 10*time.Millisecond)
}

func TestTGCleanField_StripsControlAndTruncates(t *testing.T) {
	require.Equal(t, "ab", tgCleanField("a\nb\r"))
	require.True(t, strings.HasSuffix(tgCleanField(strings.Repeat("x", 200)), "…"))
	require.Equal(t, "-", tgCleanField("  "))
}
