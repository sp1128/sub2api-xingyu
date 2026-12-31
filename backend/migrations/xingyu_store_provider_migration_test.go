package migrations

import (
	"strings"
	"testing"

	"github.com/stretchr/testify/require"
)

// bridge.1 联调回归：xingyu-store 不在 provider_type/signup_source
// check constraint 白名单内，SSO 自动建号后身份绑定失败。
// 255 必须幂等放宽五处约束且保留全部存量取值。
func TestMigration255AllowsXingyuStoreProviderType(t *testing.T) {
	content, err := FS.ReadFile("256_add_xingyu_store_provider_type.sql")
	require.NoError(t, err)
	sql := string(content)

	constraints := []struct {
		drop string
		add  string
	}{
		{"DROP CONSTRAINT IF EXISTS users_signup_source_check",
			"ADD CONSTRAINT users_signup_source_check"},
		{"DROP CONSTRAINT IF EXISTS auth_identities_provider_type_check",
			"ADD CONSTRAINT auth_identities_provider_type_check"},
		{"DROP CONSTRAINT IF EXISTS auth_identity_channels_provider_type_check",
			"ADD CONSTRAINT auth_identity_channels_provider_type_check"},
		{"DROP CONSTRAINT IF EXISTS pending_auth_sessions_provider_type_check",
			"ADD CONSTRAINT pending_auth_sessions_provider_type_check"},
		{"DROP CONSTRAINT IF EXISTS user_provider_default_grants_provider_type_check",
			"ADD CONSTRAINT user_provider_default_grants_provider_type_check"},
	}
	for _, c := range constraints {
		require.Contains(t, sql, c.drop, "migration must be idempotent for %s", c.drop)
		require.Contains(t, sql, c.add)
	}

	// 五处 CHECK 均含完整取值集（存量 7 个 + xingyu-store），不多不少。
	require.Equal(t, 5, strings.Count(sql,
		"IN ('email', 'linuxdo', 'wechat', 'oidc', 'github', 'google', 'dingtalk', 'xingyu-store')"))

	// 只放宽约束，不改存量数据。
	require.NotContains(t, sql, "UPDATE ")
	require.NotContains(t, sql, "DELETE ")
	require.NotContains(t, sql, "INSERT ")
}
