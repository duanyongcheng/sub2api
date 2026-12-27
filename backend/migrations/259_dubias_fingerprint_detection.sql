-- Dubias model fingerprint detection, Scheme C probing and quarantine re-check settings.
ALTER TABLE iq_detection_config
    ADD COLUMN IF NOT EXISTS group_intervals JSONB NOT NULL DEFAULT '{}'::jsonb,
    ADD COLUMN IF NOT EXISTS group_last_scheduled_at JSONB NOT NULL DEFAULT '{}'::jsonb,
    ADD COLUMN IF NOT EXISTS group_fingerprint_modes JSONB NOT NULL DEFAULT '{}'::jsonb,
    ADD COLUMN IF NOT EXISTS group_user_visible JSONB NOT NULL DEFAULT '{}'::jsonb,
    ADD COLUMN IF NOT EXISTS group_quarantine_groups JSONB NOT NULL DEFAULT '{}'::jsonb,
    ADD COLUMN IF NOT EXISTS fingerprint_match_mode VARCHAR(32) NOT NULL DEFAULT 'family',
    ADD COLUMN IF NOT EXISTS fingerprint_confidence_threshold INT NOT NULL DEFAULT 75,
    ADD COLUMN IF NOT EXISTS fingerprint_fail_streak INT NOT NULL DEFAULT 1,
    ADD COLUMN IF NOT EXISTS quarantine_keep_schedulable BOOLEAN NOT NULL DEFAULT FALSE,
    ADD COLUMN IF NOT EXISTS quarantine_recheck_enabled BOOLEAN NOT NULL DEFAULT FALSE,
    ADD COLUMN IF NOT EXISTS quarantine_recheck_interval_minutes INT NOT NULL DEFAULT 15,
    ADD COLUMN IF NOT EXISTS quarantine_recheck_required_passes INT NOT NULL DEFAULT 2;

ALTER TABLE iq_detection_config
    DROP CONSTRAINT IF EXISTS chk_iq_detection_config_interval_minutes;
ALTER TABLE iq_detection_config
    ADD CONSTRAINT chk_iq_detection_config_interval_minutes
    CHECK (interval_minutes IN (5, 15, 30, 60, 360, 720, 1440));

ALTER TABLE iq_detection_config
    DROP CONSTRAINT IF EXISTS chk_iq_detection_config_benchmark_type;
ALTER TABLE iq_detection_config
    ADD CONSTRAINT chk_iq_detection_config_benchmark_type
    CHECK (benchmark_type IN ('candy_logic', 'pelican_svg', 'dubias_fingerprint'));

ALTER TABLE iq_detection_config
    DROP CONSTRAINT IF EXISTS chk_iq_detection_config_benchmark_types;
ALTER TABLE iq_detection_config
    ADD CONSTRAINT chk_iq_detection_config_benchmark_types
    CHECK (COALESCE(array_length(benchmark_types, 1), 0) >= 1
       AND benchmark_types <@ ARRAY['candy_logic', 'pelican_svg', 'dubias_fingerprint']::TEXT[]);

ALTER TABLE iq_detection_config
    DROP CONSTRAINT IF EXISTS chk_iq_detection_config_fingerprint_match_mode;
ALTER TABLE iq_detection_config
    ADD CONSTRAINT chk_iq_detection_config_fingerprint_match_mode
    CHECK (fingerprint_match_mode IN ('exact', 'family'));
ALTER TABLE iq_detection_config
    DROP CONSTRAINT IF EXISTS chk_iq_detection_config_fingerprint_confidence_threshold;
ALTER TABLE iq_detection_config
    ADD CONSTRAINT chk_iq_detection_config_fingerprint_confidence_threshold
    CHECK (fingerprint_confidence_threshold BETWEEN 0 AND 100);
ALTER TABLE iq_detection_config
    DROP CONSTRAINT IF EXISTS chk_iq_detection_config_fingerprint_fail_streak;
ALTER TABLE iq_detection_config
    ADD CONSTRAINT chk_iq_detection_config_fingerprint_fail_streak
    CHECK (fingerprint_fail_streak BETWEEN 1 AND 10);
ALTER TABLE iq_detection_config
    DROP CONSTRAINT IF EXISTS chk_iq_detection_config_quarantine_recheck_interval;
ALTER TABLE iq_detection_config
    ADD CONSTRAINT chk_iq_detection_config_quarantine_recheck_interval
    CHECK (quarantine_recheck_interval_minutes BETWEEN 5 AND 1440);
ALTER TABLE iq_detection_config
    DROP CONSTRAINT IF EXISTS chk_iq_detection_config_quarantine_recheck_passes;
ALTER TABLE iq_detection_config
    ADD CONSTRAINT chk_iq_detection_config_quarantine_recheck_passes
    CHECK (quarantine_recheck_required_passes BETWEEN 1 AND 10);

ALTER TABLE iq_detection_runs
    ADD COLUMN IF NOT EXISTS run_mode VARCHAR(32) NOT NULL DEFAULT '';

ALTER TABLE iq_detection_quarantine_logs
    DROP CONSTRAINT IF EXISTS iq_detection_quarantine_logs_trigger_reason_check;
ALTER TABLE iq_detection_quarantine_logs
    DROP CONSTRAINT IF EXISTS chk_iq_detection_quarantine_logs_trigger_reason;
ALTER TABLE iq_detection_quarantine_logs
    ADD CONSTRAINT chk_iq_detection_quarantine_logs_trigger_reason
    CHECK (trigger_reason IN ('candy_failed', 'overload_503', 'manual_quarantine', 'fingerprint_mismatch'));
ALTER TABLE iq_detection_quarantine_logs
    ADD COLUMN IF NOT EXISTS keep_schedulable BOOLEAN NOT NULL DEFAULT FALSE,
    ADD COLUMN IF NOT EXISTS requested_model VARCHAR(128) NOT NULL DEFAULT '',
    ADD COLUMN IF NOT EXISTS recheck_pass_count INT NOT NULL DEFAULT 0,
    ADD COLUMN IF NOT EXISTS recheck_required_passes INT NOT NULL DEFAULT 0,
    ADD COLUMN IF NOT EXISTS last_rechecked_at TIMESTAMPTZ;
