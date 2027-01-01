-- OpenAI 账号池分组（groups.kind + group_pool_refs）与账号当前阻塞错误码（accounts.blocking_error_code）。
-- 幂等迁移：存量分组全部回填为 user，存量仍处于 401 错误或 401 临时冷却窗口的账号回填 blocking_error_code = 401。

ALTER TABLE groups
    ADD COLUMN IF NOT EXISTS kind VARCHAR(20) NOT NULL DEFAULT 'user';

UPDATE groups
SET kind = 'user'
WHERE kind IS NULL OR kind = '';

ALTER TABLE groups
    DROP CONSTRAINT IF EXISTS chk_groups_kind;
ALTER TABLE groups
    ADD CONSTRAINT chk_groups_kind
    CHECK (kind IN ('user', 'pool'));

CREATE INDEX IF NOT EXISTS idx_groups_kind
    ON groups (kind);
CREATE INDEX IF NOT EXISTS idx_groups_kind_status_active
    ON groups (kind, status)
    WHERE deleted_at IS NULL;

CREATE TABLE IF NOT EXISTS group_pool_refs (
    id BIGSERIAL PRIMARY KEY,
    group_id BIGINT NOT NULL REFERENCES groups(id) ON DELETE CASCADE,
    pool_group_id BIGINT NOT NULL REFERENCES groups(id) ON DELETE RESTRICT,
    sort_order INT NOT NULL DEFAULT 0,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    CONSTRAINT chk_group_pool_refs_no_self CHECK (group_id <> pool_group_id),
    CONSTRAINT uq_group_pool_refs_pair UNIQUE (group_id, pool_group_id)
);

CREATE INDEX IF NOT EXISTS idx_group_pool_refs_group_sort
    ON group_pool_refs (group_id, sort_order, id);
CREATE INDEX IF NOT EXISTS idx_group_pool_refs_pool_group
    ON group_pool_refs (pool_group_id);

ALTER TABLE accounts
    ADD COLUMN IF NOT EXISTS blocking_error_code INT;

UPDATE accounts
SET blocking_error_code = 401
WHERE deleted_at IS NULL
  AND blocking_error_code IS NULL
  AND (
      (
          status = 'error'
          AND COALESCE(error_message, '') ~ '(\(401\)|(^|[^0-9A-Za-z])(OAuth 401|HTTP 401|status 401|returned 401:|error code 401:)([^0-9]|$))'
      )
      OR (
          status = 'active'
          AND temp_unschedulable_until > NOW()
          AND COALESCE(temp_unschedulable_reason, '') ~ '(\(401\)|(^|[^0-9A-Za-z])(OAuth 401|HTTP 401|status 401|returned 401:|error code 401:)([^0-9]|$)|"status_code"\s*:\s*401([^0-9]|$))'
      )
  );
