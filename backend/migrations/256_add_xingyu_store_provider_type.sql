-- 星屿机场（Xboard 商城）SSO 互通：auth_identity provider_type 与
-- users.signup_source 新增 'xingyu-store'（见 internal/service/auth_bridge.go）。
-- bridge.1 联调实测：ent validator 与 DB check constraint 均不含该值，
-- 自动建号后身份绑定失败。本迁移只放宽约束（幂等：DROP IF EXISTS 后重加），
-- 不改存量数据；回滚到旧镜像时约束保持放宽，旧代码读 xingyu-store 行不报错
-- （ent 读取不跑 validator），仅旧代码无法新建该类型绑定。
-- 与 migrations 135/136/140 保持五处约束口径一致。
-- 编号说明：本迁移在 v0.2.33-bridge.2 中为 255，生产已应用；升级 v0.2.34 时
-- 上游占用 255（ops_alert_silences），故顺延 256。运行器按文件名记录，256 会在
-- 生产重跑一次，本文件幂等（DROP IF EXISTS 后重加同约束），重跑无副作用。

ALTER TABLE users
    DROP CONSTRAINT IF EXISTS users_signup_source_check;

ALTER TABLE users
    ADD CONSTRAINT users_signup_source_check
    CHECK (signup_source IN ('email', 'linuxdo', 'wechat', 'oidc', 'github', 'google', 'dingtalk', 'xingyu-store'));

ALTER TABLE auth_identities
    DROP CONSTRAINT IF EXISTS auth_identities_provider_type_check;

ALTER TABLE auth_identities
    ADD CONSTRAINT auth_identities_provider_type_check
    CHECK (provider_type IN ('email', 'linuxdo', 'wechat', 'oidc', 'github', 'google', 'dingtalk', 'xingyu-store'));

ALTER TABLE auth_identity_channels
    DROP CONSTRAINT IF EXISTS auth_identity_channels_provider_type_check;

ALTER TABLE auth_identity_channels
    ADD CONSTRAINT auth_identity_channels_provider_type_check
    CHECK (provider_type IN ('email', 'linuxdo', 'wechat', 'oidc', 'github', 'google', 'dingtalk', 'xingyu-store'));

ALTER TABLE pending_auth_sessions
    DROP CONSTRAINT IF EXISTS pending_auth_sessions_provider_type_check;

ALTER TABLE pending_auth_sessions
    ADD CONSTRAINT pending_auth_sessions_provider_type_check
    CHECK (provider_type IN ('email', 'linuxdo', 'wechat', 'oidc', 'github', 'google', 'dingtalk', 'xingyu-store'));

ALTER TABLE user_provider_default_grants
    DROP CONSTRAINT IF EXISTS user_provider_default_grants_provider_type_check;

ALTER TABLE user_provider_default_grants
    ADD CONSTRAINT user_provider_default_grants_provider_type_check
    CHECK (provider_type IN ('email', 'linuxdo', 'wechat', 'oidc', 'github', 'google', 'dingtalk', 'xingyu-store'));
