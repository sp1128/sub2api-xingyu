-- 修复 audit_logs 主键 duplicate key：数据库迁移/恢复后 id 序列可能落后于
-- 表内最大 id，批量 COPY 写入时整批报 duplicate key value violates unique
-- constraint "audit_logs_pkey"。把序列重同步到当前最大 id（空表归 1）。
-- 幂等：重复执行无副作用。
SELECT setval(
    pg_get_serial_sequence('audit_logs', 'id'),
    COALESCE((SELECT MAX(id) FROM audit_logs), 1),
    (SELECT MAX(id) FROM audit_logs) IS NOT NULL
);
