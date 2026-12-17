-- 智商检测降智隔离与恢复。账号和分组快照独立保留，历史检测批次可正常清理。
ALTER TABLE iq_detection_config
    ADD COLUMN IF NOT EXISTS auto_quarantine_enabled BOOLEAN NOT NULL DEFAULT FALSE,
    ADD COLUMN IF NOT EXISTS quarantine_group_id BIGINT,
    ADD COLUMN IF NOT EXISTS recovery_group_id BIGINT,
    ADD COLUMN IF NOT EXISTS quarantine_duration_minutes INT NOT NULL DEFAULT 180
        CHECK (quarantine_duration_minutes BETWEEN 15 AND 1440),
    ADD COLUMN IF NOT EXISTS quarantine_min_available INT NOT NULL DEFAULT 10
        CHECK (quarantine_min_available BETWEEN 0 AND 1000);

CREATE TABLE IF NOT EXISTS iq_detection_quarantine_logs (
    id BIGSERIAL PRIMARY KEY,
    account_id BIGINT NOT NULL,
    account_name VARCHAR(255) NOT NULL,
    platform VARCHAR(64) NOT NULL,
    run_id BIGINT,
    benchmark_type VARCHAR(32) NOT NULL DEFAULT '',
    trigger_reason VARCHAR(64) NOT NULL CHECK (trigger_reason IN ('candy_failed', 'overload_503', 'manual_quarantine')),
    reason_detail TEXT NOT NULL DEFAULT '',
    original_group_ids BIGINT[] NOT NULL DEFAULT '{}',
    original_group_names TEXT[] NOT NULL DEFAULT '{}',
    original_group_priorities INTEGER[] NOT NULL DEFAULT '{}',
    quarantine_group_id BIGINT NOT NULL,
    quarantine_group_name VARCHAR(255) NOT NULL,
    restored_group_ids BIGINT[] NOT NULL DEFAULT '{}',
    restored_group_names TEXT[] NOT NULL DEFAULT '{}',
    status VARCHAR(32) NOT NULL CHECK (status IN ('quarantined', 'recovered', 'skipped_low_capacity', 'cancelled')),
    quarantined_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    recover_after TIMESTAMPTZ,
    recovered_at TIMESTAMPTZ,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

CREATE UNIQUE INDEX IF NOT EXISTS idx_iq_quarantine_one_active_per_account
    ON iq_detection_quarantine_logs (account_id) WHERE status = 'quarantined';
CREATE INDEX IF NOT EXISTS idx_iq_quarantine_status_due
    ON iq_detection_quarantine_logs (status, recover_after);
CREATE INDEX IF NOT EXISTS idx_iq_quarantine_account_status
    ON iq_detection_quarantine_logs (account_id, status);
CREATE INDEX IF NOT EXISTS idx_iq_quarantine_created
    ON iq_detection_quarantine_logs (created_at DESC, id DESC);

-- 令牌刷新和额度更新也会改写 updated_at。旧停调记录以最后修改时间保守估算，
-- 新记录只在调度开关真正切换时开始或结束计时，涵盖批量操作和手动移组。
ALTER TABLE accounts ADD COLUMN IF NOT EXISTS schedulable_disabled_at TIMESTAMPTZ;
UPDATE accounts SET schedulable_disabled_at = updated_at
WHERE NOT schedulable AND schedulable_disabled_at IS NULL AND deleted_at IS NULL;

CREATE OR REPLACE FUNCTION track_account_schedulable_disabled_at()
RETURNS trigger LANGUAGE plpgsql AS $$
BEGIN
    IF NEW.schedulable THEN
        NEW.schedulable_disabled_at := NULL;
    ELSIF TG_OP = 'INSERT' OR OLD.schedulable THEN
        NEW.schedulable_disabled_at := NOW();
    END IF;
    RETURN NEW;
END;
$$;

DROP TRIGGER IF EXISTS trg_account_schedulable_disabled_at ON accounts;
CREATE TRIGGER trg_account_schedulable_disabled_at
    BEFORE INSERT OR UPDATE OF schedulable ON accounts
    FOR EACH ROW EXECUTE FUNCTION track_account_schedulable_disabled_at();
