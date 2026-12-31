-- 活动管理模块：活动定义 + 赠送记录。首个类型为 signup_bonus（注册送额度）。
-- 只新增表，不改存量数据；回滚到旧镜像时旧代码不读这两张表，无影响。
-- 幂等：全部使用 IF NOT EXISTS。

CREATE TABLE IF NOT EXISTS campaigns (
    id             BIGSERIAL PRIMARY KEY,
    name           VARCHAR(100)   NOT NULL,
    type           VARCHAR(32)    NOT NULL DEFAULT 'signup_bonus',
    status         VARCHAR(20)    NOT NULL DEFAULT 'draft',
    starts_at      TIMESTAMPTZ,
    ends_at        TIMESTAMPTZ,
    bonus_amount   DECIMAL(20, 8) NOT NULL DEFAULT 0,
    -- 名额上限，0 表示不限；granted_count / granted_amount 只由发放事务在行锁内递增
    max_grants     INTEGER        NOT NULL DEFAULT 0,
    granted_count  INTEGER        NOT NULL DEFAULT 0,
    granted_amount DECIMAL(20, 8) NOT NULL DEFAULT 0,
    -- 参与渠道、同 IP 上限、邮箱域名名单、横幅等规则
    rules          JSONB          NOT NULL DEFAULT '{}'::jsonb,
    created_by     BIGINT,
    created_at     TIMESTAMPTZ    NOT NULL DEFAULT NOW(),
    updated_at     TIMESTAMPTZ    NOT NULL DEFAULT NOW(),
    CONSTRAINT campaigns_status_check CHECK (status IN ('draft', 'active', 'paused', 'ended')),
    CONSTRAINT campaigns_amount_check CHECK (bonus_amount >= 0 AND max_grants >= 0)
);

CREATE INDEX IF NOT EXISTS idx_campaigns_type_status ON campaigns (type, status);

CREATE TABLE IF NOT EXISTS campaign_grants (
    id             BIGSERIAL PRIMARY KEY,
    campaign_id    BIGINT         NOT NULL REFERENCES campaigns (id) ON DELETE CASCADE,
    user_id        BIGINT         NOT NULL,
    email          VARCHAR(255)   NOT NULL DEFAULT '',
    -- 归一化后的收件箱身份（去 +别名 / Gmail 点号），删号重注册也按它去重
    email_identity VARCHAR(255)   NOT NULL DEFAULT '',
    signup_source  VARCHAR(32)    NOT NULL DEFAULT '',
    -- 限额用 IP：IPv4 原值，IPv6 取 /64；无法识别时为空，不参与限额
    ip_key         VARCHAR(64)    NOT NULL DEFAULT '',
    amount         DECIMAL(20, 8) NOT NULL DEFAULT 0,
    status         VARCHAR(20)    NOT NULL,
    reason         VARCHAR(32)    NOT NULL DEFAULT '',
    -- 手动补发的管理员；自动发放为空
    operator_id    BIGINT,
    granted_at     TIMESTAMPTZ,
    notified_at    TIMESTAMPTZ,
    created_at     TIMESTAMPTZ    NOT NULL DEFAULT NOW(),
    CONSTRAINT campaign_grants_status_check CHECK (status IN ('granted', 'rejected'))
);

CREATE UNIQUE INDEX IF NOT EXISTS idx_campaign_grants_campaign_user
    ON campaign_grants (campaign_id, user_id);
CREATE UNIQUE INDEX IF NOT EXISTS idx_campaign_grants_campaign_email
    ON campaign_grants (campaign_id, email_identity) WHERE status = 'granted';
CREATE INDEX IF NOT EXISTS idx_campaign_grants_campaign_ip
    ON campaign_grants (campaign_id, ip_key) WHERE status = 'granted';
CREATE INDEX IF NOT EXISTS idx_campaign_grants_user
    ON campaign_grants (user_id) WHERE status = 'granted';
