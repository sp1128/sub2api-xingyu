//go:build unit

package service

import (
	"context"
	"errors"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/Wei-Shaw/sub2api/internal/config"

	"github.com/golang-jwt/jwt/v5"
	"github.com/stretchr/testify/require"
)

const (
	bridgeTestSecret   = "test-bridge-secret-0123456789abcdef"
	bridgeTestIssuer   = "xingyu350.com"
	bridgeTestAudience = "api.xingyu350.com"
)

type bridgeUserRepoStub struct {
	UserRepository
	mu     sync.Mutex
	byMail map[string]*User
	nextID int64
}

func newBridgeUserRepoStub(seed ...*User) *bridgeUserRepoStub {
	r := &bridgeUserRepoStub{byMail: make(map[string]*User), nextID: 100}
	for _, u := range seed {
		r.byMail[strings.ToLower(u.Email)] = u
		if u.ID >= r.nextID {
			r.nextID = u.ID + 1
		}
	}
	return r
}

func (r *bridgeUserRepoStub) GetByEmail(_ context.Context, email string) (*User, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	if u, ok := r.byMail[strings.ToLower(email)]; ok {
		return u, nil
	}
	return nil, ErrUserNotFound
}

func (r *bridgeUserRepoStub) Create(_ context.Context, user *User) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	key := strings.ToLower(user.Email)
	if _, ok := r.byMail[key]; ok {
		return ErrEmailExists
	}
	user.ID = r.nextID
	r.nextID++
	r.byMail[key] = user
	return nil
}

func (r *bridgeUserRepoStub) Update(_ context.Context, user *User, _ UserUpdateFields) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.byMail[strings.ToLower(user.Email)] = user
	return nil
}

type bridgeNonceStub struct {
	mu   sync.Mutex
	used map[string]bool
	err  error
}

func newBridgeNonceStub() *bridgeNonceStub {
	return &bridgeNonceStub{used: make(map[string]bool)}
}

func (s *bridgeNonceStub) Consume(_ context.Context, key string, _ time.Duration) (bool, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.err != nil {
		return false, s.err
	}
	if s.used[key] {
		return false, nil
	}
	s.used[key] = true
	return true, nil
}

func signBridgeTicket(t *testing.T, mutate func(claims jwt.MapClaims)) string {
	t.Helper()
	now := time.Now()
	claims := jwt.MapClaims{
		"iss":   bridgeTestIssuer,
		"aud":   bridgeTestAudience,
		"sub":   "42",
		"uid":   42,
		"email": "user@example.com",
		"iat":   now.Unix(),
		"exp":   now.Add(60 * time.Second).Unix(),
		"nonce": "nonce-abc",
		"jti":   "jti-abc",
	}
	if mutate != nil {
		mutate(claims)
	}
	token := jwt.NewWithClaims(jwt.SigningMethodHS256, claims)
	signed, err := token.SignedString([]byte(bridgeTestSecret))
	require.NoError(t, err)
	return signed
}

func newBridgeTestService(repo *bridgeUserRepoStub, nonce *bridgeNonceStub) *AuthService {
	cfg := &config.Config{}
	cfg.XingyuBridge.APISecret = bridgeTestSecret
	cfg.XingyuBridge.Issuer = bridgeTestIssuer
	cfg.XingyuBridge.Audience = bridgeTestAudience
	svc := &AuthService{userRepo: repo, cfg: cfg}
	if nonce != nil {
		svc.SetBridgeNonceStore(nonce)
	}
	return svc
}

func TestParseBridgeTicket_Valid(t *testing.T) {
	parsed, err := parseBridgeTicket(signBridgeTicket(t, nil),
		bridgeTestSecret, bridgeTestIssuer, bridgeTestAudience, time.Now())
	require.NoError(t, err)
	require.Equal(t, "42", parsed.StoreUID)
	require.Equal(t, "user@example.com", parsed.Email)
	require.Equal(t, "nonce-abc", parsed.Nonce)
	require.Equal(t, "jti-abc", parsed.JTI)
}

func TestParseBridgeTicket_Rejections(t *testing.T) {
	now := time.Now()
	cases := []struct {
		name   string
		mutate func(jwt.MapClaims)
		secret string
	}{
		{"wrong secret", nil, "another-secret-0123456789abcdef00"},
		{"wrong issuer", func(c jwt.MapClaims) { c["iss"] = "evil.example.com" }, bridgeTestSecret},
		{"wrong audience", func(c jwt.MapClaims) { c["aud"] = "other.example.com" }, bridgeTestSecret},
		{"expired", func(c jwt.MapClaims) {
			c["iat"] = now.Add(-2 * time.Minute).Unix()
			c["exp"] = now.Add(-time.Minute).Unix()
		}, bridgeTestSecret},
		{"lifetime too long", func(c jwt.MapClaims) {
			c["exp"] = now.Add(10 * time.Minute).Unix()
		}, bridgeTestSecret},
		{"future iat", func(c jwt.MapClaims) {
			c["iat"] = now.Add(5 * time.Minute).Unix()
			c["exp"] = now.Add(6 * time.Minute).Unix()
		}, bridgeTestSecret},
		{"sub uid mismatch", func(c jwt.MapClaims) { c["uid"] = 43 }, bridgeTestSecret},
		{"missing nonce", func(c jwt.MapClaims) { delete(c, "nonce") }, bridgeTestSecret},
		{"missing jti", func(c jwt.MapClaims) { delete(c, "jti") }, bridgeTestSecret},
		{"email not verified", func(c jwt.MapClaims) { c["email_verified"] = false }, bridgeTestSecret},
		{"synthetic beta email", func(c jwt.MapClaims) { c["email"] = "tg-beta-01@sub2api.local" }, bridgeTestSecret},
		{"bad email", func(c jwt.MapClaims) { c["email"] = "not-an-email" }, bridgeTestSecret},
		{"non numeric uid", func(c jwt.MapClaims) { c["sub"] = "abc"; c["uid"] = "abc" }, bridgeTestSecret},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			_, err := parseBridgeTicket(signBridgeTicket(t, tc.mutate),
				tc.secret, bridgeTestIssuer, bridgeTestAudience, now)
			require.ErrorIs(t, err, ErrBridgeInvalidTicket)
		})
	}
}

func TestParseBridgeTicket_EmailVerifiedTrueAccepted(t *testing.T) {
	_, err := parseBridgeTicket(signBridgeTicket(t, func(c jwt.MapClaims) {
		c["email_verified"] = true
	}), bridgeTestSecret, bridgeTestIssuer, bridgeTestAudience, time.Now())
	require.NoError(t, err)
}

func TestExchangeBridgeTicket_CreateNewUser(t *testing.T) {
	repo := newBridgeUserRepoStub()
	svc := newBridgeTestService(repo, newBridgeNonceStub())

	user, created, err := svc.ExchangeBridgeTicket(context.Background(), signBridgeTicket(t, nil))
	require.NoError(t, err)
	require.True(t, created)
	require.Equal(t, "user@example.com", user.Email)
	require.Equal(t, RoleUser, user.Role)
	require.Equal(t, 0.0, user.Balance)
	require.Equal(t, 2, user.Concurrency)
	require.Equal(t, 5, user.RPMLimit)
	require.Equal(t, StatusActive, user.Status)
	require.Equal(t, bridgeSignupSource, user.SignupSource)
}

func TestExchangeBridgeTicket_ClaimExistingUser(t *testing.T) {
	existing := &User{ID: 7, Email: "user@example.com", Role: RoleUser, Balance: 55, Status: StatusActive}
	repo := newBridgeUserRepoStub(existing)
	svc := newBridgeTestService(repo, newBridgeNonceStub())

	user, created, err := svc.ExchangeBridgeTicket(context.Background(), signBridgeTicket(t, nil))
	require.NoError(t, err)
	require.False(t, created)
	require.Equal(t, int64(7), user.ID)
	require.Equal(t, 55.0, user.Balance, "认领不动车余额")
}

func TestExchangeBridgeTicket_ReplayRejected(t *testing.T) {
	repo := newBridgeUserRepoStub()
	svc := newBridgeTestService(repo, newBridgeNonceStub())
	ticket := signBridgeTicket(t, nil)

	_, _, err := svc.ExchangeBridgeTicket(context.Background(), ticket)
	require.NoError(t, err)
	_, _, err = svc.ExchangeBridgeTicket(context.Background(), ticket)
	require.ErrorIs(t, err, ErrBridgeReplay)
}

func TestExchangeBridgeTicket_AdminRejected(t *testing.T) {
	admin := &User{ID: 1, Email: "user@example.com", Role: RoleAdmin, Status: StatusActive}
	repo := newBridgeUserRepoStub(admin)
	svc := newBridgeTestService(repo, newBridgeNonceStub())

	_, _, err := svc.ExchangeBridgeTicket(context.Background(), signBridgeTicket(t, nil))
	require.ErrorIs(t, err, ErrBridgeAdminForbidden)
}

func TestExchangeBridgeTicket_DisabledRejected(t *testing.T) {
	disabled := &User{ID: 7, Email: "user@example.com", Role: RoleUser, Status: "disabled"}
	repo := newBridgeUserRepoStub(disabled)
	svc := newBridgeTestService(repo, newBridgeNonceStub())

	_, _, err := svc.ExchangeBridgeTicket(context.Background(), signBridgeTicket(t, nil))
	require.ErrorIs(t, err, ErrUserNotActive)
}

func TestExchangeBridgeTicket_NotConfiguredFailClose(t *testing.T) {
	repo := newBridgeUserRepoStub()
	// 无 nonce store：fail-close
	svc := newBridgeTestService(repo, nil)
	_, _, err := svc.ExchangeBridgeTicket(context.Background(), signBridgeTicket(t, nil))
	require.ErrorIs(t, err, ErrBridgeNotConfigured)

	// 无密钥：fail-close
	svc = newBridgeTestService(repo, newBridgeNonceStub())
	svc.cfg.XingyuBridge.APISecret = ""
	_, _, err = svc.ExchangeBridgeTicket(context.Background(), signBridgeTicket(t, nil))
	require.ErrorIs(t, err, ErrBridgeNotConfigured)
}

func TestExchangeBridgeTicket_NonceStoreDownFailClose(t *testing.T) {
	repo := newBridgeUserRepoStub()
	nonce := newBridgeNonceStub()
	nonce.err = errors.New("redis down")
	svc := newBridgeTestService(repo, nonce)

	_, _, err := svc.ExchangeBridgeTicket(context.Background(), signBridgeTicket(t, nil))
	require.ErrorIs(t, err, ErrServiceUnavailable)
	_, getErr := repo.GetByEmail(context.Background(), "user@example.com")
	require.ErrorIs(t, getErr, ErrUserNotFound, "消费失败不得建号")
}

func TestExchangeBridgeTicket_UppercaseEmailNormalized(t *testing.T) {
	repo := newBridgeUserRepoStub()
	svc := newBridgeTestService(repo, newBridgeNonceStub())
	ticket := signBridgeTicket(t, func(c jwt.MapClaims) { c["email"] = "User@Example.COM" })

	user, created, err := svc.ExchangeBridgeTicket(context.Background(), ticket)
	require.NoError(t, err)
	require.True(t, created)
	require.Equal(t, "user@example.com", user.Email)
}
