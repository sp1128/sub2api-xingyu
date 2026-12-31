package service

import (
	"bytes"
	"context"
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"strconv"
	"strings"
	"sync"
	"time"

	dbent "github.com/Wei-Shaw/sub2api/ent"
	"github.com/Wei-Shaw/sub2api/ent/authidentity"
	"github.com/Wei-Shaw/sub2api/internal/pkg/logger"
)

// 星屿机场同邮箱同密码登录（账号互通第二期）。
//
// 契约见 workspace/xingyu-relay/password-bridge-contract.md：
//   - 商城内部接口 POST 验证 email+password，HMAC-SHA256 签名
//     （timestamp\nnonce\nsha256hex(body)），独立密钥
//     XINGYU_API_PASSWORD_VERIFY_SECRET，商城侧 IP 白名单+限流。
//   - 响应只回 valid/uid/email/email_verified/banned，绝不回密码哈希。
//   - 商城为密码权威源：已绑身份用户商城优先（封禁/改密即时生效），
//     商城不可达时本地 bcrypt 兜底；成功即刷新本地哈希。
//   - 密码只经 TLS 传输一次，两边均不落日志；错误统一文案防枚举。

const (
	storeVerifyTimeout    = 3 * time.Second
	storeVerifyMaxBody    = 64 << 10
	passwordBridgeFailMax = 10 // 每邮箱 5 分钟内商城验证失败上限
	passwordBridgeFailWin = 5 * time.Minute
)

// StoreVerifyResult 商城密码验证结果。Valid=false 时其余字段无意义。
type StoreVerifyResult struct {
	Valid         bool   `json:"valid"`
	UID           int64  `json:"uid"`
	Email         string `json:"email"`
	EmailVerified bool   `json:"email_verified"`
	Banned        bool   `json:"banned"`
}

// StorePasswordVerifier 商城密码验证客户端（便于单测注入）。
// 返回 error 表示商城不可达/超时/5xx/响应异常，调用方走本地兜底。
type StorePasswordVerifier interface {
	Verify(ctx context.Context, email, password string) (*StoreVerifyResult, error)
}

type httpStorePasswordVerifier struct {
	url    string
	secret string
	client *http.Client
	now    func() time.Time
}

func newHTTPStorePasswordVerifier(url, secret string) *httpStorePasswordVerifier {
	return &httpStorePasswordVerifier{
		url:    strings.TrimSpace(url),
		secret: secret,
		client: &http.Client{Timeout: storeVerifyTimeout},
		now:    time.Now,
	}
}

// signStoreVerifyRequest 计算契约签名：HMAC-SHA256(secret, ts\nnonce\nsha256hex(body))。
func signStoreVerifyRequest(secret, timestamp, nonce string, body []byte) string {
	bodyHash := sha256.Sum256(body)
	mac := hmac.New(sha256.New, []byte(secret))
	fmt.Fprintf(mac, "%s\n%s\n%s", timestamp, nonce, hex.EncodeToString(bodyHash[:]))
	return hex.EncodeToString(mac.Sum(nil))
}

func (v *httpStorePasswordVerifier) Verify(ctx context.Context, email, password string) (*StoreVerifyResult, error) {
	body, err := json.Marshal(map[string]string{"email": email, "password": password})
	if err != nil {
		return nil, err
	}
	nonceBytes := make([]byte, 16)
	if _, err := rand.Read(nonceBytes); err != nil {
		return nil, err
	}
	nonce := hex.EncodeToString(nonceBytes)
	timestamp := strconv.FormatInt(v.now().Unix(), 10)

	req, err := http.NewRequestWithContext(ctx, http.MethodPost, v.url, bytes.NewReader(body))
	if err != nil {
		return nil, err
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("X-Xingyu-Timestamp", timestamp)
	req.Header.Set("X-Xingyu-Nonce", nonce)
	req.Header.Set("X-Xingyu-Signature", signStoreVerifyRequest(v.secret, timestamp, nonce, body))

	resp, err := v.client.Do(req)
	if err != nil {
		return nil, err
	}
	defer func() { _ = resp.Body.Close() }()
	respBody, err := io.ReadAll(io.LimitReader(resp.Body, storeVerifyMaxBody))
	if err != nil {
		return nil, err
	}
	if resp.StatusCode == http.StatusTooManyRequests {
		// 商城侧限流：按验证失败处理（不走本地兜底放行撞库），统一拒绝。
		return &StoreVerifyResult{Valid: false}, nil
	}
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("store verify status %d", resp.StatusCode)
	}
	var result StoreVerifyResult
	if err := json.Unmarshal(respBody, &result); err != nil {
		return nil, err
	}
	return &result, nil
}

// SetStorePasswordVerifier 注入商城验证客户端（单测/装配）。
func (s *AuthService) SetStorePasswordVerifier(v StorePasswordVerifier) {
	s.storeVerifier = v
}

// storeVerifierOrNil 返回已注入客户端，或按配置惰性构造；未配置返回 nil（功能关闭）。
func (s *AuthService) storeVerifierOrNil() StorePasswordVerifier {
	if s.storeVerifier != nil {
		return s.storeVerifier
	}
	if s.cfg == nil {
		return nil
	}
	url := strings.TrimSpace(s.cfg.XingyuBridge.StoreVerifyURL)
	secret := strings.TrimSpace(s.cfg.XingyuBridge.PasswordVerifySecret)
	if url == "" || secret == "" {
		return nil
	}
	s.storeVerifier = newHTTPStorePasswordVerifier(url, secret)
	return s.storeVerifier
}

// passwordBridgeLimiter 每邮箱商城验证失败计数（进程内，单实例部署足够；
// 商城侧另有 email+IP 限流，登录路由另有 20 次/分钟/IP 限流）。
type passwordBridgeLimiter struct {
	mu    sync.Mutex
	fails map[string][]time.Time
	now   func() time.Time
}

func (l *passwordBridgeLimiter) allow(email string) bool {
	l.mu.Lock()
	defer l.mu.Unlock()
	if l.now == nil {
		l.now = time.Now
	}
	cutoff := l.now().Add(-passwordBridgeFailWin)
	kept := l.fails[email][:0]
	for _, t := range l.fails[email] {
		if t.After(cutoff) {
			kept = append(kept, t)
		}
	}
	l.fails[email] = kept
	return len(kept) < passwordBridgeFailMax
}

func (l *passwordBridgeLimiter) recordFail(email string) {
	l.mu.Lock()
	defer l.mu.Unlock()
	if l.fails == nil {
		l.fails = make(map[string][]time.Time)
	}
	if l.now == nil {
		l.now = time.Now
	}
	l.fails[email] = append(l.fails[email], l.now())
}

func (l *passwordBridgeLimiter) recordSuccess(email string) {
	l.mu.Lock()
	defer l.mu.Unlock()
	delete(l.fails, email)
}

func (s *AuthService) passwordLimiter() *passwordBridgeLimiter {
	s.passwordLimiterOnce.Do(func() {
		s.passwordFailLimiter = &passwordBridgeLimiter{fails: make(map[string][]time.Time)}
	})
	return s.passwordFailLimiter
}

// hasBridgeIdentity 该用户是否已绑 xingyu-store 身份。entClient 为 nil 时 false。
func (s *AuthService) hasBridgeIdentity(ctx context.Context, userID int64) bool {
	if s.entClient == nil {
		return false
	}
	client := s.entClient
	if tx := dbent.TxFromContext(ctx); tx != nil {
		client = tx.Client()
	}
	exists, err := client.AuthIdentity.Query().Where(
		authidentity.ProviderTypeEQ(bridgeProviderType),
		authidentity.ProviderKeyEQ(bridgeProviderKey),
		authidentity.UserIDEQ(userID),
	).Exist(ctx)
	if err != nil {
		logger.LegacyPrintf("service.auth", "[PasswordBridge] identity lookup failed: %v", err)
		return false
	}
	return exists
}

// loginViaStore 调商城验证并完成建号/认领/哈希刷新。
// 返回 (user, nil) 成功；(nil, ErrInvalidCredentials) 密码错/封禁/未验证邮箱；
// (nil, errStoreUnavailable) 商城不可达，调用方决定本地兜底。
var errStoreUnavailable = errors.New("store verify unavailable")

func (s *AuthService) loginViaStore(ctx context.Context, verifier StorePasswordVerifier, email, password string) (*User, error) {
	limiter := s.passwordLimiter()
	if !limiter.allow(email) {
		return nil, ErrInvalidCredentials
	}
	result, err := verifier.Verify(ctx, email, password)
	if err != nil {
		logger.LegacyPrintf("service.auth", "[PasswordBridge] store verify unavailable: %v", err)
		return nil, errStoreUnavailable
	}
	if !result.Valid || result.UID <= 0 || result.Banned || !result.EmailVerified {
		limiter.recordFail(email)
		if result.Valid && result.Banned {
			logger.LegacyPrintf("service.auth", "[PasswordBridge] banned store account rejected: uid=%d", result.UID)
		}
		return nil, ErrInvalidCredentials
	}
	// 响应邮箱必须与请求一致（防商城侧串号/中间人改包）。
	if strings.ToLower(strings.TrimSpace(result.Email)) != email {
		logger.LegacyPrintf("service.auth", "[PasswordBridge] store verify email mismatch")
		return nil, errStoreUnavailable
	}
	limiter.recordSuccess(email)

	ticket := &bridgeTicket{StoreUID: strconv.FormatInt(result.UID, 10), Email: email}
	user, created, err := s.loginOrRegisterBridgeUser(ctx, ticket)
	if err != nil {
		return nil, err
	}
	if created && s.telegramNotify != nil {
		s.telegramNotify.NotifyUserRegistered(user.Email, bridgeSignupSource)
	}
	// 刷新本地哈希兜底（商城改密后本地同步；一致则不重算）。
	if !s.CheckPassword(password, user.PasswordHash) {
		if hashed, hashErr := s.HashPassword(password); hashErr == nil {
			user.PasswordHash = hashed
			if updateErr := s.userRepo.Update(ctx, user, UserUpdateFields{PasswordHash: true}); updateErr != nil {
				logger.LegacyPrintf("service.auth", "[PasswordBridge] refresh local hash failed: user_id=%d err=%v", user.ID, updateErr)
			}
		}
	}
	return user, nil
}
