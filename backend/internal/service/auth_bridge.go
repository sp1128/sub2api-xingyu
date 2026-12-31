package service

import (
	"context"
	"errors"
	"fmt"
	"net/mail"
	"strconv"
	"strings"
	"time"

	dbent "github.com/Wei-Shaw/sub2api/ent"
	"github.com/Wei-Shaw/sub2api/ent/authidentity"
	infraerrors "github.com/Wei-Shaw/sub2api/internal/pkg/errors"
	"github.com/Wei-Shaw/sub2api/internal/pkg/logger"

	"github.com/golang-jwt/jwt/v5"
	"github.com/redis/go-redis/v9"
)

// 星屿机场（Xboard 商城）SSO 票据兑换登录。
//
// 票据约定（商城侧已定稿，见 account-bridge-store-prep.md）：
//   - HS256 JWT，TTL 60 秒，共享密钥 XINGYU_API_SSO_SECRET（两边同名同值）
//   - iss=xingyu350.com，aud=api.xingyu350.com
//   - claims：sub/uid（商城 user_id）、email（小写）、iat、exp、nonce、jti
//   - 落地 URL：https://api.xingyu350.com/auth/bridge?ticket=<JWT>
//
// email_verified 策略：商城票据不带该 claim。商城注册已做邮箱验证、签票要求
// 登录态且 banned 用户不签票，因此「商城签发即视为邮箱已验证」；若票据带
// email_verified 且为 false 则拒绝。后续建议商城补带该 claim 后改为强制校验。
//
// 安全约束：
//   - 固定 HS256，禁止算法混淆；票据寿命 exp-iat 上限 90 秒，iat 不得超前。
//   - jti 与 nonce 双键 Redis SET NX 原子消费（TTL 120s），在任何建号/登录
//     副作用之前消费；Redis 不可用 fail-close，不降级内存（多实例/重启重放）。
//   - 邮箱为唯一键自动建号/认领；auth_identity 绑定 (xingyu-store, 商城uid)，
//     绑定冲突（同 uid 绑他人 / 同邮箱已绑其他 uid）拒绝，防认领冒用串号。
//   - 管理员账号拒绝互通（商城管理员禁互通的对侧兜底）；disabled 拒绝。
//   - 对外统一错误文案，内部日志只记原因类别，绝不记录票据原文。

var (
	ErrBridgeNotConfigured    = infraerrors.ServiceUnavailable("BRIDGE_NOT_CONFIGURED", "bridge login is not configured")
	ErrBridgeInvalidTicket    = infraerrors.Unauthorized("BRIDGE_INVALID_TICKET", "invalid or expired bridge ticket")
	ErrBridgeReplay           = infraerrors.Unauthorized("BRIDGE_TICKET_REPLAYED", "bridge ticket has already been used")
	ErrBridgeAdminForbidden   = infraerrors.Forbidden("BRIDGE_ADMIN_FORBIDDEN", "admin accounts cannot use bridge login")
	ErrBridgeIdentityConflict = infraerrors.Conflict("BRIDGE_IDENTITY_CONFLICT", "bridge identity conflicts with an existing account")
)

const (
	bridgeProviderType = "xingyu-store"
	bridgeProviderKey  = "xingyu-store"
	bridgeSignupSource = "xingyu-store"

	bridgeMaxTicketLifetime = 90 * time.Second
	bridgeClockSkew         = 30 * time.Second
	bridgeNonceTTL          = 120 * time.Second
	bridgeRedisKeyPrefix    = "xingyu:bridge:used:"

	// 互通新用户默认值（与开放注册默认一致）：余额 0、并发 2、RPM 5。
	// 分组走公开分组默认可绑（OpenAI 组为公开组），专属 beta 组不在默认范围。
	bridgeDefaultBalance     = 0.0
	bridgeDefaultConcurrency = 2
	bridgeDefaultRPMLimit    = 5
)

// BridgeNonceStore 票据单次消费存储。Consume 必须原子：首次返回 true，重复返回 false。
type BridgeNonceStore interface {
	Consume(ctx context.Context, key string, ttl time.Duration) (bool, error)
}

// RedisBridgeNonceStore 基于 Redis SET NX 的防重放存储。
type RedisBridgeNonceStore struct {
	client *redis.Client
}

func NewRedisBridgeNonceStore(client *redis.Client) *RedisBridgeNonceStore {
	if client == nil {
		return nil
	}
	return &RedisBridgeNonceStore{client: client}
}

func (s *RedisBridgeNonceStore) Consume(ctx context.Context, key string, ttl time.Duration) (bool, error) {
	if s == nil || s.client == nil {
		return false, errors.New("bridge nonce store unavailable")
	}
	ok, err := s.client.SetNX(ctx, bridgeRedisKeyPrefix+key, "1", ttl).Result()
	if err != nil {
		return false, err
	}
	return ok, nil
}

// SetBridgeNonceStore 注入防重放存储（wire 装配）。
func (s *AuthService) SetBridgeNonceStore(store BridgeNonceStore) {
	s.bridgeNonceStore = store
}

// SetTelegramNotify 注入管理员 TG 通知服务（wire 装配）。
func (s *AuthService) SetTelegramNotify(notify *TelegramNotifyService) {
	s.telegramNotify = notify
}

// bridgeTicketClaims 商城 SSO 票据 claims。UID 兼容数字与字符串两种签发形式。
type bridgeTicketClaims struct {
	UID           bridgeUID `json:"uid"`
	Email         string    `json:"email"`
	Nonce         string    `json:"nonce"`
	EmailVerified *bool     `json:"email_verified,omitempty"`
	jwt.RegisteredClaims
}

type bridgeUID string

func (u *bridgeUID) UnmarshalJSON(data []byte) error {
	s := strings.TrimSpace(string(data))
	s = strings.Trim(s, `"`)
	*u = bridgeUID(s)
	return nil
}

func (u bridgeUID) String() string { return string(u) }

// bridgeTicket 校验通过后的票据要素。
type bridgeTicket struct {
	StoreUID string
	Email    string
	Nonce    string
	JTI      string
}

// parseBridgeTicket 验签并校验 claims；secret/issuer/audience 由调用方传入便于单测。
func parseBridgeTicket(tokenString, secret, issuer, audience string, now time.Time) (*bridgeTicket, error) {
	tokenString = strings.TrimSpace(tokenString)
	if tokenString == "" || len(tokenString) > maxTokenLength {
		return nil, ErrBridgeInvalidTicket
	}
	claims := &bridgeTicketClaims{}
	token, err := jwt.ParseWithClaims(tokenString, claims, func(t *jwt.Token) (any, error) {
		if t.Method != jwt.SigningMethodHS256 {
			return nil, fmt.Errorf("unexpected signing method %v", t.Header["alg"])
		}
		return []byte(secret), nil
	},
		jwt.WithIssuer(issuer),
		jwt.WithAudience(audience),
		jwt.WithValidMethods([]string{jwt.SigningMethodHS256.Alg()}),
		jwt.WithLeeway(bridgeClockSkew),
		jwt.WithTimeFunc(func() time.Time { return now }),
	)
	if err != nil || !token.Valid {
		return nil, ErrBridgeInvalidTicket
	}

	// sub 与 uid 至少一个非空；两者都在时必须一致。
	sub := strings.TrimSpace(claims.Subject)
	uid := strings.TrimSpace(claims.UID.String())
	if sub != "" && uid != "" && sub != uid {
		return nil, ErrBridgeInvalidTicket
	}
	storeUID := uid
	if storeUID == "" {
		storeUID = sub
	}
	if storeUID == "" {
		return nil, ErrBridgeInvalidTicket
	}
	if _, err := strconv.ParseInt(storeUID, 10, 64); err != nil {
		return nil, ErrBridgeInvalidTicket
	}

	email := strings.ToLower(strings.TrimSpace(claims.Email))
	if email == "" || len(email) > 255 {
		return nil, ErrBridgeInvalidTicket
	}
	if _, err := mail.ParseAddress(email); err != nil {
		return nil, ErrBridgeInvalidTicket
	}
	if isReservedEmail(email) || strings.HasSuffix(email, "@sub2api.local") {
		return nil, ErrBridgeInvalidTicket
	}

	// email_verified 缺失按「商城签发即已验证」处理（见文件头策略说明）；
	// 明确为 false 时拒绝。
	if claims.EmailVerified != nil && !*claims.EmailVerified {
		return nil, ErrBridgeInvalidTicket
	}

	if claims.ExpiresAt == nil || claims.IssuedAt == nil {
		return nil, ErrBridgeInvalidTicket
	}
	if claims.ExpiresAt.Time.Sub(claims.IssuedAt.Time) > bridgeMaxTicketLifetime {
		return nil, ErrBridgeInvalidTicket
	}
	if claims.IssuedAt.Time.After(now.Add(bridgeClockSkew)) {
		return nil, ErrBridgeInvalidTicket
	}

	nonce := strings.TrimSpace(claims.Nonce)
	jti := strings.TrimSpace(claims.ID)
	if nonce == "" || jti == "" {
		return nil, ErrBridgeInvalidTicket
	}

	return &bridgeTicket{StoreUID: storeUID, Email: email, Nonce: nonce, JTI: jti}, nil
}

// ExchangeBridgeTicket 兑换商城 SSO 票据：验签 → 防重放消费 → 建号/认领 → 返回用户。
// created 表示本次新建账号（用于注册通知）。调用方负责 TOTP 挑战与签发会话 token。
func (s *AuthService) ExchangeBridgeTicket(ctx context.Context, ticket string) (user *User, created bool, err error) {
	if s == nil || s.cfg == nil || strings.TrimSpace(s.cfg.XingyuBridge.APISecret) == "" {
		return nil, false, ErrBridgeNotConfigured
	}
	if s.bridgeNonceStore == nil {
		// 无防重放存储时 fail-close，绝不降级为无防重放兑换。
		return nil, false, ErrBridgeNotConfigured
	}

	parsed, err := parseBridgeTicket(ticket,
		s.cfg.XingyuBridge.APISecret,
		strings.TrimSpace(s.cfg.XingyuBridge.Issuer),
		strings.TrimSpace(s.cfg.XingyuBridge.Audience),
		time.Now())
	if err != nil {
		return nil, false, err
	}

	// 先消费票据（jti 与 nonce 双键），再做任何建号/登录副作用；
	// 后续业务失败也不回滚消费，用户回商城重新签票即可。
	for _, key := range []string{"jti:" + parsed.JTI, "nonce:" + parsed.Nonce} {
		ok, consumeErr := s.bridgeNonceStore.Consume(ctx, key, bridgeNonceTTL)
		if consumeErr != nil {
			logger.LegacyPrintf("service.auth", "[Bridge] nonce store unavailable: %v", consumeErr)
			return nil, false, ErrServiceUnavailable
		}
		if !ok {
			return nil, false, ErrBridgeReplay
		}
	}

	user, created, err = s.loginOrRegisterBridgeUser(ctx, parsed)
	if err != nil {
		return nil, false, err
	}
	if created && s.telegramNotify != nil {
		s.telegramNotify.NotifyUserRegistered(user.Email, bridgeSignupSource)
	}
	return user, created, nil
}

// loginOrRegisterBridgeUser 按邮箱认领已有账号或自动建号，并校验/落身份绑定。
func (s *AuthService) loginOrRegisterBridgeUser(ctx context.Context, ticket *bridgeTicket) (*User, bool, error) {
	user, err := s.userRepo.GetByEmail(ctx, ticket.Email)
	created := false
	if err != nil {
		if !errors.Is(err, ErrUserNotFound) {
			logger.LegacyPrintf("service.auth", "[Bridge] database error looking up user: %v", err)
			return nil, false, ErrServiceUnavailable
		}
		user, created, err = s.createBridgeUser(ctx, ticket)
		if err != nil {
			return nil, false, err
		}
	}

	if user.IsAdmin() {
		return nil, false, ErrBridgeAdminForbidden
	}
	if !user.IsActive() {
		return nil, false, ErrUserNotActive
	}

	if err := s.ensureBridgeIdentity(ctx, user, ticket); err != nil {
		return nil, false, err
	}
	s.postAuthUserBootstrap(ctx, user, bridgeSignupSource, true)
	return user, created, nil
}

func (s *AuthService) createBridgeUser(ctx context.Context, ticket *bridgeTicket) (*User, bool, error) {
	randomPassword, err := randomHexString(32)
	if err != nil {
		logger.LegacyPrintf("service.auth", "[Bridge] failed to generate random password: %v", err)
		return nil, false, ErrServiceUnavailable
	}
	hashedPassword, err := s.HashPassword(randomPassword)
	if err != nil {
		return nil, false, fmt.Errorf("hash password: %w", err)
	}
	newUser := &User{
		Email:        ticket.Email,
		PasswordHash: hashedPassword,
		Role:         RoleUser,
		Balance:      bridgeDefaultBalance,
		Concurrency:  bridgeDefaultConcurrency,
		RPMLimit:     bridgeDefaultRPMLimit,
		Status:       StatusActive,
		SignupSource: bridgeSignupSource,
	}
	if err := s.userRepo.Create(ctx, newUser); err != nil {
		if errors.Is(err, ErrEmailExists) {
			// 并发建号冲突：重新读取并按认领处理。
			existing, getErr := s.userRepo.GetByEmail(ctx, ticket.Email)
			if getErr != nil {
				logger.LegacyPrintf("service.auth", "[Bridge] database error getting user after conflict: %v", getErr)
				return nil, false, ErrServiceUnavailable
			}
			return existing, false, nil
		}
		logger.LegacyPrintf("service.auth", "[Bridge] database error creating user: %v", err)
		return nil, false, ErrServiceUnavailable
	}
	return newUser, true, nil
}

// ensureBridgeIdentity 校验并落 (xingyu-store, 商城uid) 身份绑定：
//   - 该 uid 已绑其他用户 → 冲突拒绝（防串号认领）
//   - 该用户已绑其他 uid → 冲突拒绝
//   - 未绑 → 新建绑定
//
// entClient 为 nil（单测/精简装配）时跳过绑定，仅靠邮箱认领。
func (s *AuthService) ensureBridgeIdentity(ctx context.Context, user *User, ticket *bridgeTicket) error {
	if s.entClient == nil {
		return nil
	}
	client := s.entClient
	if tx := dbent.TxFromContext(ctx); tx != nil {
		client = tx.Client()
	}

	bySubject, err := client.AuthIdentity.Query().Where(
		authidentity.ProviderTypeEQ(bridgeProviderType),
		authidentity.ProviderKeyEQ(bridgeProviderKey),
		authidentity.ProviderSubjectEQ(ticket.StoreUID),
	).Only(ctx)
	if err != nil && !dbent.IsNotFound(err) {
		logger.LegacyPrintf("service.auth", "[Bridge] identity lookup by subject failed: %v", err)
		return ErrServiceUnavailable
	}
	if bySubject != nil {
		if bySubject.UserID != user.ID {
			return ErrBridgeIdentityConflict
		}
		return nil
	}

	byUser, err := client.AuthIdentity.Query().Where(
		authidentity.ProviderTypeEQ(bridgeProviderType),
		authidentity.ProviderKeyEQ(bridgeProviderKey),
		authidentity.UserIDEQ(user.ID),
	).Only(ctx)
	if err != nil && !dbent.IsNotFound(err) {
		logger.LegacyPrintf("service.auth", "[Bridge] identity lookup by user failed: %v", err)
		return ErrServiceUnavailable
	}
	if byUser != nil {
		// bySubject 已确认该 uid 未绑任何人，此处必为绑了其他 uid。
		return ErrBridgeIdentityConflict
	}

	now := time.Now().UTC()
	if err := client.AuthIdentity.Create().
		SetUserID(user.ID).
		SetProviderType(bridgeProviderType).
		SetProviderKey(bridgeProviderKey).
		SetProviderSubject(ticket.StoreUID).
		SetVerifiedAt(now).
		SetMetadata(map[string]any{"source": bridgeSignupSource, "email": ticket.Email}).
		Exec(ctx); err != nil {
		logger.LegacyPrintf("service.auth", "[Bridge] failed to create identity binding: user_id=%d err=%v", user.ID, err)
		return ErrServiceUnavailable
	}
	return nil
}
