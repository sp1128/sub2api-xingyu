package service

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/Wei-Shaw/sub2api/internal/config"
)

// TelegramNotifyService 管理员 Telegram 直发通知（星屿 API 运营事件）。
//
// 设计约束：
//   - bot token / 管理员 chat_id 只从环境变量注入（XINGYU_TG_BOT_TOKEN /
//     XINGYU_TG_ADMIN_CHAT_ID），未配置时静默跳过，绝不阻塞主流程。
//   - 全部异步发送，失败重试上限 3 次（仅网络错误/429/5xx，429 遵循
//     retry_after），永久性 4xx 不重试。
//   - 纯文本发送（不设 parse_mode），字段做长度与控制字符清理，
//     通知内容不含密码/API Key/完整敏感信息。
//   - 回调异常按 provider+原因节流（1 分钟一条，窗口内抑制计数随下一条汇总），
//     防扫描器把管理员私聊刷爆。
type TelegramNotifyService struct {
	botToken         string
	adminChatID      string
	largeRechargeCNY float64
	apiBase          string
	httpClient       *http.Client
	now              func() time.Time
	sleep            func(time.Duration)

	mu        sync.Mutex
	throttled map[string]*tgThrottleState
}

type tgThrottleState struct {
	lastSent   time.Time
	suppressed int
}

const (
	tgNotifyMaxAttempts     = 3
	tgNotifyHTTPTimeout     = 10 * time.Second
	tgAnomalyThrottleWindow = time.Minute
	tgFieldMaxRunes         = 128
)

// NewTelegramNotifyService 从配置构建通知服务；cfg 为 nil 时返回未配置实例（全部跳过）。
func NewTelegramNotifyService(cfg *config.Config) *TelegramNotifyService {
	svc := &TelegramNotifyService{
		largeRechargeCNY: 100,
		apiBase:          "https://api.telegram.org",
		httpClient:       &http.Client{Timeout: tgNotifyHTTPTimeout},
		now:              time.Now,
		sleep:            time.Sleep,
		throttled:        make(map[string]*tgThrottleState),
	}
	if cfg != nil {
		svc.botToken = strings.TrimSpace(cfg.XingyuTG.BotToken)
		svc.adminChatID = strings.TrimSpace(cfg.XingyuTG.AdminChatID)
		if cfg.XingyuTG.LargeRechargeCNY > 0 {
			svc.largeRechargeCNY = cfg.XingyuTG.LargeRechargeCNY
		}
		if base := strings.TrimRight(strings.TrimSpace(cfg.XingyuTG.APIBase), "/"); base != "" {
			svc.apiBase = base
		}
	}
	return svc
}

// Configured 是否已配置 bot token 与管理员 chat_id。
func (s *TelegramNotifyService) Configured() bool {
	return s != nil && s.botToken != "" && s.adminChatID != ""
}

// LargeRechargeCNY 大额充值标注阈值（元）。
func (s *TelegramNotifyService) LargeRechargeCNY() float64 {
	if s == nil || s.largeRechargeCNY <= 0 {
		return 100
	}
	return s.largeRechargeCNY
}

// NotifyAsync 异步发送一条纯文本通知；未配置时静默跳过。
func (s *TelegramNotifyService) NotifyAsync(text string) {
	if !s.Configured() || strings.TrimSpace(text) == "" {
		return
	}
	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), 45*time.Second)
		defer cancel()
		if err := s.sendWithRetry(ctx, text); err != nil {
			// 不记录 token / 完整 URL，仅记失败原因类别。
			slog.Warn("telegram notify failed", "err", err.Error())
		}
	}()
}

// NotifyUserRegistered 新用户注册通知。source: email（自注册）/ xingyu-store（商城互通）等。
func (s *TelegramNotifyService) NotifyUserRegistered(email, source string) {
	s.NotifyAsync(formatTGUserRegistered(email, source, s.now()))
}

// RechargeNotifyInput 充值到账通知字段。PayAmountCNY 为实付人民币，
// CreditedBalance 为到账站内余额（$），CurrentBalance 为到账后余额（未知时传空）。
type RechargeNotifyInput struct {
	Email           string
	PayAmountCNY    float64
	CreditedBalance float64
	CurrentBalance  string
	Channel         string // alipay / wxpay 等支付类型
	OrderID         int64
	OrderType       string // balance / subscription 等
}

// NotifyRecharge 充值到账通知；实付达到阈值时单独标注大额。
func (s *TelegramNotifyService) NotifyRecharge(in RechargeNotifyInput) {
	s.NotifyAsync(formatTGRecharge(in, s.LargeRechargeCNY(), s.now()))
}

// NotifyCallbackAnomaly 支付回调异常通知（验签/确认/处理失败）。
// 异常回调里的订单号等字段未经验证，仅作线索并在文案中标注。
// 同 provider+reason 1 分钟内只发一条，抑制数在下一条汇总。
func (s *TelegramNotifyService) NotifyCallbackAnomaly(providerKey, orderID, reason string) {
	if !s.Configured() {
		return
	}
	key := strings.TrimSpace(providerKey) + "|" + strings.TrimSpace(reason)
	now := s.now()
	s.mu.Lock()
	st := s.throttled[key]
	if st == nil {
		st = &tgThrottleState{}
		s.throttled[key] = st
	}
	if !st.lastSent.IsZero() && now.Sub(st.lastSent) < tgAnomalyThrottleWindow {
		st.suppressed++
		s.mu.Unlock()
		return
	}
	suppressed := st.suppressed
	st.suppressed = 0
	st.lastSent = now
	s.mu.Unlock()

	s.NotifyAsync(formatTGCallbackAnomaly(providerKey, orderID, reason, suppressed, now))
}

func (s *TelegramNotifyService) sendWithRetry(ctx context.Context, text string) error {
	var lastErr error
	for attempt := 1; attempt <= tgNotifyMaxAttempts; attempt++ {
		retryAfter, retryable, err := s.sendOnce(ctx, text)
		if err == nil {
			return nil
		}
		lastErr = err
		if !retryable || attempt == tgNotifyMaxAttempts {
			break
		}
		delay := time.Duration(attempt) * time.Second
		if retryAfter > 0 {
			delay = retryAfter
		}
		if delay > 30*time.Second {
			delay = 30 * time.Second
		}
		s.sleep(delay)
	}
	return lastErr
}

// sendOnce 发送一次；返回 (retry_after, 是否可重试, error)。
// error 文案不包含 bot token 与请求 URL。
func (s *TelegramNotifyService) sendOnce(ctx context.Context, text string) (time.Duration, bool, error) {
	payload, err := json.Marshal(map[string]any{
		"chat_id":                  s.adminChatID,
		"text":                     text,
		"disable_web_page_preview": true,
	})
	if err != nil {
		return 0, false, fmt.Errorf("marshal telegram payload: %w", err)
	}
	url := s.apiBase + "/bot" + s.botToken + "/sendMessage"
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, url, bytes.NewReader(payload))
	if err != nil {
		return 0, false, fmt.Errorf("build telegram request: %w", err)
	}
	req.Header.Set("Content-Type", "application/json")

	resp, err := s.httpClient.Do(req)
	if err != nil {
		return 0, true, fmt.Errorf("telegram request failed: %w", err)
	}
	defer func() { _ = resp.Body.Close() }()
	body, _ := io.ReadAll(io.LimitReader(resp.Body, 64*1024))

	if resp.StatusCode == http.StatusOK {
		return 0, false, nil
	}
	var tgErr struct {
		Description string `json:"description"`
		Parameters  struct {
			RetryAfter int `json:"retry_after"`
		} `json:"parameters"`
	}
	_ = json.Unmarshal(body, &tgErr)
	desc := tgCleanField(tgErr.Description)
	if resp.StatusCode == http.StatusTooManyRequests {
		return time.Duration(tgErr.Parameters.RetryAfter) * time.Second, true,
			fmt.Errorf("telegram rate limited: %s", desc)
	}
	if resp.StatusCode >= 500 {
		return 0, true, fmt.Errorf("telegram server error %d: %s", resp.StatusCode, desc)
	}
	return 0, false, fmt.Errorf("telegram rejected %d: %s", resp.StatusCode, desc)
}

// --- 文案格式化（纯函数，便于单测金额口径） ---

func formatTGUserRegistered(email, source string, now time.Time) string {
	return fmt.Sprintf("🆕 星屿 API 新用户注册\n邮箱：%s\n来源：%s\n时间：%s",
		tgCleanField(email), tgSourceLabel(source), tgTimeLabel(now))
}

func formatTGRecharge(in RechargeNotifyInput, largeThresholdCNY float64, now time.Time) string {
	title := "💰 星屿 API 充值到账"
	if largeThresholdCNY > 0 && in.PayAmountCNY >= largeThresholdCNY {
		title = "💰 星屿 API 大额充值到账"
	}
	lines := []string{
		title,
		"邮箱：" + tgCleanField(in.Email),
		fmt.Sprintf("实付：¥%.2f", in.PayAmountCNY),
		fmt.Sprintf("到账余额：$%.2f", in.CreditedBalance),
	}
	if strings.TrimSpace(in.CurrentBalance) != "" {
		lines = append(lines, "当前余额：$"+tgCleanField(in.CurrentBalance))
	}
	lines = append(lines,
		"通道："+tgChannelLabel(in.Channel),
		"订单：#"+strconv.FormatInt(in.OrderID, 10),
		"时间："+tgTimeLabel(now),
	)
	return strings.Join(lines, "\n")
}

func formatTGCallbackAnomaly(providerKey, orderID, reason string, suppressed int, now time.Time) string {
	lines := []string{
		"⚠️ 星屿 API 支付回调异常",
		"渠道：" + tgCleanField(providerKey),
		"原因：" + tgCleanField(reason),
	}
	if strings.TrimSpace(orderID) != "" {
		lines = append(lines, "订单号（未验证）："+tgCleanField(orderID))
	}
	if suppressed > 0 {
		lines = append(lines, fmt.Sprintf("另有 %d 条同类异常已被节流抑制", suppressed))
	}
	lines = append(lines, "时间："+tgTimeLabel(now))
	return strings.Join(lines, "\n")
}

func tgSourceLabel(source string) string {
	switch strings.TrimSpace(source) {
	case "xingyu-store":
		return "商城账号互通"
	case "email", "":
		return "邮箱自注册"
	default:
		return tgCleanField(source)
	}
}

func tgChannelLabel(channel string) string {
	switch strings.ToLower(strings.TrimSpace(channel)) {
	case "alipay":
		return "支付宝"
	case "wxpay", "wechat":
		return "微信"
	case "":
		return "未知"
	default:
		return tgCleanField(channel)
	}
}

func tgTimeLabel(now time.Time) string {
	return now.Format("2006-01-02 15:04:05")
}

// tgCleanField 清理通知字段：去控制字符、限长，防注入多行伪造通知内容。
func tgCleanField(v string) string {
	v = strings.Map(func(r rune) rune {
		if r < 0x20 || r == 0x7f {
			return -1
		}
		return r
	}, strings.TrimSpace(v))
	runes := []rune(v)
	if len(runes) > tgFieldMaxRunes {
		v = string(runes[:tgFieldMaxRunes]) + "…"
	}
	if v == "" {
		return "-"
	}
	return v
}
