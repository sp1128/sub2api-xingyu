//go:build unit

package service

import (
	"context"
	"database/sql"
	"testing"

	dbent "github.com/Wei-Shaw/sub2api/ent"
	"github.com/Wei-Shaw/sub2api/ent/authidentity"
	"github.com/Wei-Shaw/sub2api/ent/enttest"
	"github.com/stretchr/testify/require"

	"entgo.io/ent/dialect"
	entsql "entgo.io/ent/dialect/sql"
	_ "modernc.org/sqlite"
)

// bridge.1 联调回归：auth_identity provider_type 白名单漏了 xingyu-store，
// 自动建号后绑定被 ent validator 拒绝（生产另有 DB check constraint，
// 由 migrations/255 放宽）。此处用真实 ent client（sqlite）走绑定全路径，
// 不再用 entClient=nil 跳过。

func newBridgeIdentityTestClient(t *testing.T) *dbent.Client {
	t.Helper()

	db, err := sql.Open("sqlite", "file:auth_bridge_identity?mode=memory&cache=shared&_fk=1")
	require.NoError(t, err)
	t.Cleanup(func() { _ = db.Close() })

	_, err = db.Exec("PRAGMA foreign_keys = ON")
	require.NoError(t, err)

	drv := entsql.OpenDB(dialect.SQLite, db)
	client := enttest.NewClient(t, enttest.WithOptions(dbent.Driver(drv)))
	t.Cleanup(func() { _ = client.Close() })
	return client
}

func createBridgeTestEntUser(t *testing.T, client *dbent.Client, email string) *dbent.User {
	t.Helper()
	user, err := client.User.Create().
		SetEmail(email).
		SetPasswordHash("hash").
		SetRole(RoleUser).
		SetStatus(StatusActive).
		SetSignupSource(bridgeSignupSource).
		Save(context.Background())
	require.NoError(t, err)
	return user
}

func TestEnsureBridgeIdentity_BindsXingyuStoreProvider(t *testing.T) {
	client := newBridgeIdentityTestClient(t)
	ctx := context.Background()
	svc := &AuthService{entClient: client}

	entUser := createBridgeTestEntUser(t, client, "bridge@example.com")
	require.Equal(t, bridgeSignupSource, entUser.SignupSource)

	user := &User{ID: entUser.ID, Email: entUser.Email, Role: RoleUser, Status: StatusActive}
	ticket := &bridgeTicket{StoreUID: "42", Email: entUser.Email}

	// 首次兑换：绑定落库成功。
	require.NoError(t, svc.ensureBridgeIdentity(ctx, user, ticket))

	bound, err := client.AuthIdentity.Query().Where(
		authidentity.ProviderTypeEQ(bridgeProviderType),
		authidentity.ProviderKeyEQ(bridgeProviderKey),
		authidentity.ProviderSubjectEQ("42"),
	).Only(ctx)
	require.NoError(t, err)
	require.Equal(t, entUser.ID, bound.UserID)
	require.NotNil(t, bound.VerifiedAt)

	// 重复兑换认领同一账号：幂等成功，不新增绑定。
	require.NoError(t, svc.ensureBridgeIdentity(ctx, user, ticket))
	count, err := client.AuthIdentity.Query().
		Where(authidentity.ProviderTypeEQ(bridgeProviderType)).Count(ctx)
	require.NoError(t, err)
	require.Equal(t, 1, count)
}

func TestEnsureBridgeIdentity_ConflictsRejected(t *testing.T) {
	client := newBridgeIdentityTestClient(t)
	ctx := context.Background()
	svc := &AuthService{entClient: client}

	owner := createBridgeTestEntUser(t, client, "owner@example.com")
	other := createBridgeTestEntUser(t, client, "other@example.com")

	ownerUser := &User{ID: owner.ID, Email: owner.Email, Role: RoleUser, Status: StatusActive}
	require.NoError(t, svc.ensureBridgeIdentity(ctx, ownerUser,
		&bridgeTicket{StoreUID: "42", Email: owner.Email}))

	// 同商城 uid 绑他人：冲突拒绝。
	otherUser := &User{ID: other.ID, Email: other.Email, Role: RoleUser, Status: StatusActive}
	err := svc.ensureBridgeIdentity(ctx, otherUser,
		&bridgeTicket{StoreUID: "42", Email: other.Email})
	require.ErrorIs(t, err, ErrBridgeIdentityConflict)

	// 同用户已绑其他 uid：冲突拒绝。
	err = svc.ensureBridgeIdentity(ctx, ownerUser,
		&bridgeTicket{StoreUID: "43", Email: owner.Email})
	require.ErrorIs(t, err, ErrBridgeIdentityConflict)
}

func TestAuthIdentityProviderTypes_ExistingUnaffected(t *testing.T) {
	client := newBridgeIdentityTestClient(t)
	ctx := context.Background()
	entUser := createBridgeTestEntUser(t, client, "providers@example.com")

	for _, providerType := range []string{
		"email", "linuxdo", "wechat", "oidc", "github", "google", "dingtalk", bridgeProviderType,
	} {
		_, err := client.AuthIdentity.Create().
			SetUserID(entUser.ID).
			SetProviderType(providerType).
			SetProviderKey(providerType).
			SetProviderSubject("subject-" + providerType).
			Save(ctx)
		require.NoError(t, err, "provider_type %s should be accepted", providerType)
	}

	// 未知类型仍被 validator 拒绝。
	_, err := client.AuthIdentity.Create().
		SetUserID(entUser.ID).
		SetProviderType("unknown-provider").
		SetProviderKey("unknown-provider").
		SetProviderSubject("subject-unknown").
		Save(ctx)
	require.Error(t, err)
}
