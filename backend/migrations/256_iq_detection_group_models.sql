-- 256_iq_detection_group_models.sql
-- 支持全平台智商检测：为每个已选分组独立配置探测模型（group_id -> model）

ALTER TABLE iq_detection_config
    ADD COLUMN IF NOT EXISTS group_models JSONB NOT NULL DEFAULT '{}'::jsonb;
