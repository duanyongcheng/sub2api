-- 257_iq_detection_group_benchmarks.sql
-- 支持按分组独立配置智商检测评测题型（group_benchmarks JSONB: group_id -> ["candy_logic", "pelican_svg"]）

ALTER TABLE iq_detection_config
    ADD COLUMN IF NOT EXISTS group_benchmarks JSONB NOT NULL DEFAULT '{}'::jsonb;
