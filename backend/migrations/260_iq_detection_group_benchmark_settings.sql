-- Per (group, benchmark) IQ detection settings, per-benchmark reasoning effort,
-- per-(group, benchmark) schedule timestamps and the fingerprint group pass ratio.
-- Columns only: legacy rows are derived on read, no SQL backfill.
ALTER TABLE iq_detection_config
    ADD COLUMN IF NOT EXISTS group_benchmark_settings JSONB NOT NULL DEFAULT '{}'::jsonb,
    ADD COLUMN IF NOT EXISTS group_benchmark_last_scheduled_at JSONB NOT NULL DEFAULT '{}'::jsonb,
    ADD COLUMN IF NOT EXISTS benchmark_efforts JSONB NOT NULL DEFAULT '{}'::jsonb,
    ADD COLUMN IF NOT EXISTS fingerprint_pass_ratio INT NOT NULL DEFAULT 80;

ALTER TABLE iq_detection_config
    DROP CONSTRAINT IF EXISTS chk_iq_detection_config_fingerprint_pass_ratio;
ALTER TABLE iq_detection_config
    ADD CONSTRAINT chk_iq_detection_config_fingerprint_pass_ratio
    CHECK (fingerprint_pass_ratio BETWEEN 0 AND 100);
