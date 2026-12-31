//go:build unit

package service

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/Wei-Shaw/sub2api/internal/config"
	"github.com/stretchr/testify/require"
)

type storeVerifierStub struct {
	result *StoreVerifyResult
	err    error
	calls  int
}

func (s *storeVerifierStub) Verify(_ context.Context, _, _ string) (*StoreVerifyResult, error) {
	s.calls++
	return s.result, s.err
}

func newPasswordBridgeService(repo *bridgeUserRepoStub, verifier StorePasswordVerifier) *AuthService {
	cfg := &config.Config{}
	cfg.JWT.Secret = "test-jwt-secret-0123456789abcdef"
	cfg.JWT.ExpireHour = 1
	svc := &AuthService{userRepo: repo, cfg: cfg}
	if verifier != nil {
		svc.SetStorePasswordVerifier(verifier)
	}
	return svc
}

func validStoreResult(email string) *StoreVerifyResult {
	return &StoreVerifyResult{Valid: true, UID: 42, Email: email, EmailVerified: true}
}

func TestPasswordBridge_NewUserCreated(t *testing.T) {
	repo := newBridgeUserRepoStub()
	verifier := &storeVerifierStub{result: validStoreResult("new@example.com")}
	svc := newPasswordBridgeService(repo, verifier)

	token, user, err := svc.Login(context.Background(), "New@Example.com", "store-pass")
	require.NoError(t, err)
	require.NotEmpty(t, token)
	require.Equal(t, "new@example.com", user.Email)
	require.Equal(t, bridgeSignupSource, user.SignupSource)
	// 本地哈希已存本次密码，商城不可达时可兜底。
	require.True(t, svc.CheckPassword("store-pass", user.PasswordHash))
}

func TestPasswordBridge_ClaimExistingAndRefreshHash(t *testing.T) {
	repo := newBridgeUserRepoStub()
	seedSvc := newPasswordBridgeService(repo, nil)
	oldHash, err := seedSvc.HashPassword("old-local-pass")
	require.NoError(t, err)
	existing := &User{ID: 7, Email: "claim@example.com", PasswordHash: oldHash,
		Role: RoleUser, Balance: 55, Status: StatusActive}
	repo.byMail[existing.Email] = existing

	verifier := &storeVerifierStub{result: validStoreResult("claim@example.com")}
	svc := newPasswordBridgeService(repo, verifier)
	_, user, err := svc.Login(context.Background(), "claim@example.com", "store-pass")
	require.NoError(t, err)
	require.Equal(t, int64(7), user.ID)
	require.Equal(t, 55.0, user.Balance) // 认领不动余额
	require.True(t, svc.CheckPassword("store-pass", user.PasswordHash))
	require.False(t, svc.CheckPassword("old-local-pass", user.PasswordHash))
}

func TestPasswordBridge_WrongPasswordRejected(t *testing.T) {
	repo := newBridgeUserRepoStub()
	verifier := &storeVerifierStub{result: &StoreVerifyResult{Valid: false}}
	svc := newPasswordBridgeService(repo, verifier)
	_, _, err := svc.Login(context.Background(), "nope@example.com", "bad")
	require.ErrorIs(t, err, ErrInvalidCredentials)
	require.Empty(t, repo.byMail)
}

func TestPasswordBridge_BannedRejected(t *testing.T) {
	repo := newBridgeUserRepoStub()
	result := validStoreResult("banned@example.com")
	result.Banned = true
	svc := newPasswordBridgeService(repo, &storeVerifierStub{result: result})
	_, _, err := svc.Login(context.Background(), "banned@example.com", "store-pass")
	require.ErrorIs(t, err, ErrInvalidCredentials)
	require.Empty(t, repo.byMail)
}

func TestPasswordBridge_UnverifiedEmailRejected(t *testing.T) {
	repo := newBridgeUserRepoStub()
	result := validStoreResult("unv@example.com")
	result.EmailVerified = false
	svc := newPasswordBridgeService(repo, &storeVerifierStub{result: result})
	_, _, err := svc.Login(context.Background(), "unv@example.com", "store-pass")
	require.ErrorIs(t, err, ErrInvalidCredentials)
}

func TestPasswordBridge_StoreDownLocalFallback(t *testing.T) {
	repo := newBridgeUserRepoStub()
	seedSvc := newPasswordBridgeService(repo, nil)
	hash, err := seedSvc.HashPassword("local-pass")
	require.NoError(t, err)
	repo.byMail["fb@example.com"] = &User{ID: 9, Email: "fb@example.com",
		PasswordHash: hash, Role: RoleUser, Status: StatusActive}

	// 未绑身份用户本地先验，不调商城。
	verifier := &storeVerifierStub{err: errors.New("connection refused")}
	svc := newPasswordBridgeService(repo, verifier)
	token, user, err := svc.Login(context.Background(), "fb@example.com", "local-pass")
	require.NoError(t, err)
	require.NotEmpty(t, token)
	require.Equal(t, int64(9), user.ID)
	require.Equal(t, 0, verifier.calls)
}

func TestPasswordBridge_StoreDownNewUserRejected(t *testing.T) {
	repo := newBridgeUserRepoStub()
	svc := newPasswordBridgeService(repo, &storeVerifierStub{err: errors.New("timeout")})
	_, _, err := svc.Login(context.Background(), "ghost@example.com", "whatever")
	require.ErrorIs(t, err, ErrInvalidCredentials)
}

func TestPasswordBridge_AdminAndSyntheticSkipStore(t *testing.T) {
	repo := newBridgeUserRepoStub()
	seedSvc := newPasswordBridgeService(repo, nil)
	hash, err := seedSvc.HashPassword("admin-pass")
	require.NoError(t, err)
	repo.byMail["admin@example.com"] = &User{ID: 1, Email: "admin@example.com",
		PasswordHash: hash, Role: RoleAdmin, Status: StatusActive}

	verifier := &storeVerifierStub{result: validStoreResult("admin@example.com")}
	svc := newPasswordBridgeService(repo, verifier)
	_, _, err = svc.Login(context.Background(), "admin@example.com", "store-pass")
	require.ErrorIs(t, err, ErrInvalidCredentials)
	require.Equal(t, 0, verifier.calls)

	_, _, err = svc.Login(context.Background(), "tg-beta-01@sub2api.local", "store-pass")
	require.ErrorIs(t, err, ErrInvalidCredentials)
	require.Equal(t, 0, verifier.calls)
}

func TestPasswordBridge_FailLimiter(t *testing.T) {
	repo := newBridgeUserRepoStub()
	verifier := &storeVerifierStub{result: &StoreVerifyResult{Valid: false}}
	svc := newPasswordBridgeService(repo, verifier)
	for i := 0; i < passwordBridgeFailMax; i++ {
		_, _, err := svc.Login(context.Background(), "spam@example.com", "bad")
		require.ErrorIs(t, err, ErrInvalidCredentials)
	}
	callsBefore := verifier.calls
	_, _, err := svc.Login(context.Background(), "spam@example.com", "bad")
	require.ErrorIs(t, err, ErrInvalidCredentials)
	require.Equal(t, callsBefore, verifier.calls) // 限流后不再打商城
}

func TestPasswordBridge_UnconfiguredLocalOnly(t *testing.T) {
	repo := newBridgeUserRepoStub()
	svc := newPasswordBridgeService(repo, nil)
	_, _, err := svc.Login(context.Background(), "ghost@example.com", "whatever")
	require.ErrorIs(t, err, ErrInvalidCredentials)
}

func TestStoreVerifyHTTPSignatureAndResponse(t *testing.T) {
	var gotSignature, gotTimestamp, gotNonce string
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotSignature = r.Header.Get("X-Xingyu-Signature")
		gotTimestamp = r.Header.Get("X-Xingyu-Timestamp")
		gotNonce = r.Header.Get("X-Xingyu-Nonce")
		body := make([]byte, 1024)
		n, _ := r.Body.Read(body)
		expected := signStoreVerifyRequest("verify-secret", gotTimestamp, gotNonce, body[:n])
		if gotSignature != expected {
			w.WriteHeader(http.StatusForbidden)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"valid":true,"uid":42,"email":"u@example.com","email_verified":true,"banned":false}`))
	}))
	defer server.Close()

	verifier := newHTTPStorePasswordVerifier(server.URL, "verify-secret")
	result, err := verifier.Verify(context.Background(), "u@example.com", "pw")
	require.NoError(t, err)
	require.True(t, result.Valid)
	require.Equal(t, int64(42), result.UID)
	require.NotEmpty(t, gotNonce)
}

func TestStoreVerifyHTTP429IsInvalidNotUnavailable(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusTooManyRequests)
	}))
	defer server.Close()
	verifier := newHTTPStorePasswordVerifier(server.URL, "verify-secret")
	result, err := verifier.Verify(context.Background(), "u@example.com", "pw")
	require.NoError(t, err)
	require.False(t, result.Valid)
}
