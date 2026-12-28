package repository

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"time"

	"github.com/Wei-Shaw/sub2api/internal/service"
	"github.com/lib/pq"
)

type iqDetectionRepository struct {
	db *sql.DB
}

// NewIQDetectionRepository 创建基于 *sql.DB 的智商检测仓储实现。
func NewIQDetectionRepository(db *sql.DB) service.IQDetectionRepository {
	return &iqDetectionRepository{db: db}
}

const iqDetectionConfigColumns = `version, enabled, interval_minutes,
	COALESCE(benchmark_type, 'candy_logic'),
	COALESCE(benchmark_types, ARRAY[COALESCE(benchmark_type, 'candy_logic')]::TEXT[]),
	COALESCE(group_ids, '{}'), model, reasoning_effort, tests_per_group,
	last_scheduled_at, updated_at, updated_by, user_visible,
	COALESCE(group_models, '{}'::jsonb), COALESCE(group_benchmarks, '{}'::jsonb),
	auto_quarantine_enabled, quarantine_group_id, recovery_group_id,
	quarantine_duration_minutes, quarantine_min_available,
	group_intervals, group_last_scheduled_at, group_fingerprint_modes, group_user_visible, group_quarantine_groups,
	fingerprint_match_mode, fingerprint_confidence_threshold, fingerprint_fail_streak, quarantine_keep_schedulable,
	quarantine_recheck_enabled, quarantine_recheck_interval_minutes, quarantine_recheck_required_passes,
	COALESCE(group_benchmark_settings, '{}'::jsonb), COALESCE(group_benchmark_last_scheduled_at, '{}'::jsonb),
	COALESCE(benchmark_efforts, '{}'::jsonb), fingerprint_pass_ratio`

func scanIQDetectionConfig(row *sql.Row) (*service.IQDetectionConfig, error) {
	var (
		cfg                                       service.IQDetectionConfig
		rawGroupModels                            []byte
		rawGroupBenchmarks                        []byte
		intervals, last, modes, visible, targets  []byte
		benchmarkSettings, benchmarkLast, efforts []byte
	)
	err := row.Scan(
		&cfg.Version,
		&cfg.Enabled,
		&cfg.IntervalMinutes,
		&cfg.BenchmarkType,
		pq.Array(&cfg.BenchmarkTypes),
		pq.Array(&cfg.GroupIDs),
		&cfg.Model,
		&cfg.ReasoningEffort,
		&cfg.TestsPerGroup,
		&cfg.LastScheduledAt,
		&cfg.UpdatedAt,
		&cfg.UpdatedBy,
		&cfg.UserVisible,
		&rawGroupModels,
		&rawGroupBenchmarks,
		&cfg.AutoQuarantineEnabled,
		&cfg.QuarantineGroupID,
		&cfg.RecoveryGroupID,
		&cfg.QuarantineDurationMinutes,
		&cfg.QuarantineMinAvailable,
		&intervals, &last, &modes, &visible, &targets,
		&cfg.FingerprintMatchMode, &cfg.FingerprintConfidenceThreshold, &cfg.FingerprintFailStreak, &cfg.QuarantineKeepSchedulable,
		&cfg.QuarantineRecheckEnabled, &cfg.QuarantineRecheckIntervalMinutes, &cfg.QuarantineRecheckRequiredPasses,
		&benchmarkSettings, &benchmarkLast, &efforts, &cfg.FingerprintPassRatio,
	)
	if err != nil {
		return nil, err
	}
	if cfg.GroupIDs == nil {
		cfg.GroupIDs = []int64{}
	}
	for _, field := range []struct {
		data []byte
		dest any
	}{
		{intervals, &cfg.GroupIntervals},
		{last, &cfg.GroupLastScheduledAt},
		{modes, &cfg.GroupFingerprintModes},
		{visible, &cfg.GroupUserVisible},
		{targets, &cfg.GroupQuarantineGroups},
		{benchmarkSettings, &cfg.GroupBenchmarkSettings},
		{benchmarkLast, &cfg.GroupBenchmarkLastScheduledAt},
		{efforts, &cfg.BenchmarkEfforts},
	} {
		if len(field.data) == 0 {
			continue
		}
		if err := json.Unmarshal(field.data, field.dest); err != nil {
			return nil, fmt.Errorf("decode iq group settings: %w", err)
		}
	}
	cfg.GroupModels = unmarshalIQGroupModels(rawGroupModels)
	cfg.GroupBenchmarks = unmarshalIQGroupBenchmarks(rawGroupBenchmarks)
	cfg.BenchmarkTypes = service.EffectiveIQBenchmarkTypes(&cfg)
	cfg.BenchmarkType = cfg.BenchmarkTypes[0]
	cfg.BuiltinPrompt = service.IQDetectionPromptForBenchmark(cfg.BenchmarkType)
	cfg.BuiltinPrompts = service.BuiltinIQDetectionPrompts()
	return &cfg, nil
}

func (r *iqDetectionRepository) GetConfig(ctx context.Context) (*service.IQDetectionConfig, error) {
	row := r.db.QueryRowContext(ctx, `SELECT `+iqDetectionConfigColumns+` FROM iq_detection_config WHERE id = 1`)
	cfg, err := scanIQDetectionConfig(row)
	if errors.Is(err, sql.ErrNoRows) {
		_, _ = r.db.ExecContext(ctx, `INSERT INTO iq_detection_config (id) VALUES (1) ON CONFLICT (id) DO NOTHING`)
		def := service.DefaultIQDetectionConfig()
		def.UpdatedAt = time.Now().UTC()
		return &def, nil
	}
	if err != nil {
		return nil, fmt.Errorf("get iq detection config: %w", err)
	}
	return cfg, nil
}

func (r *iqDetectionRepository) UpdateConfig(
	ctx context.Context,
	cfg service.IQDetectionConfig,
	expectedVersion int64,
) (*service.IQDetectionConfig, error) {
	if cfg.GroupIDs == nil {
		cfg.GroupIDs = []int64{}
	}
	cfg.BenchmarkTypes = service.EffectiveIQBenchmarkTypes(&cfg)
	cfg.BenchmarkType = cfg.BenchmarkTypes[0]
	// Direct legacy callers omit all fingerprint and recheck settings.
	if cfg.FingerprintMatchMode == "" {
		cfg.FingerprintMatchMode = "family"
		if cfg.FingerprintConfidenceThreshold == 0 {
			cfg.FingerprintConfidenceThreshold = 75
		}
		if cfg.FingerprintPassRatio == 0 {
			cfg.FingerprintPassRatio = service.IQDetectionDefaultFingerprintPassRatio
		}
	}
	if cfg.FingerprintFailStreak == 0 {
		cfg.FingerprintFailStreak = 1
	}
	if cfg.QuarantineRecheckIntervalMinutes == 0 {
		cfg.QuarantineRecheckIntervalMinutes = 15
	}
	if cfg.QuarantineRecheckRequiredPasses == 0 {
		cfg.QuarantineRecheckRequiredPasses = 2
	}
	benchmarkSettingsBytes, err := marshalIQJSONObject(cfg.GroupBenchmarkSettings)
	if err != nil {
		return nil, fmt.Errorf("marshal iq group benchmark settings: %w", err)
	}
	benchmarkEffortsBytes, err := marshalIQJSONObject(cfg.BenchmarkEfforts)
	if err != nil {
		return nil, fmt.Errorf("marshal iq benchmark efforts: %w", err)
	}
	groupModelsBytes := marshalIQMap(cfg.GroupModels)
	groupBenchmarksBytes := marshalIQMap(cfg.GroupBenchmarks)

	row := r.db.QueryRowContext(ctx, `
		UPDATE iq_detection_config
		SET version = version + 1,
		    enabled = $1,
		    interval_minutes = $2,
		    interval_hours = $3,
		    benchmark_type = $4,
		    benchmark_types = $5,
		    group_ids = $6,
		    model = $7,
		    reasoning_effort = $8,
		    tests_per_group = $9,
		    last_scheduled_at = CASE
		        WHEN COALESCE(benchmark_types, ARRAY[COALESCE(benchmark_type, 'candy_logic')]::TEXT[]) IS DISTINCT FROM $5::text[]
		          OR COALESCE(group_benchmarks, '{}'::jsonb) IS DISTINCT FROM $14::jsonb
		        THEN NULL
		        ELSE last_scheduled_at
		    END,
		    updated_by = $10,
		    user_visible = $12,
		    group_models = $13,
		    group_benchmarks = $14,
		    auto_quarantine_enabled = $15,
		    quarantine_group_id = $16,
		    recovery_group_id = $17,
		    quarantine_duration_minutes = $18,
		    quarantine_min_available = $19,
		    group_intervals = $20,
		    group_fingerprint_modes = $21,
		    group_user_visible = $22,
		    group_quarantine_groups = $23,
		    fingerprint_match_mode = $24,
		    fingerprint_confidence_threshold = $25,
		    fingerprint_fail_streak = $26,
		    quarantine_keep_schedulable = $27,
		    quarantine_recheck_enabled = $28,
		    quarantine_recheck_interval_minutes = $29,
		    quarantine_recheck_required_passes = $30,
		    group_benchmark_settings = $31,
		    benchmark_efforts = $32,
		    fingerprint_pass_ratio = $33,
		    group_last_scheduled_at = CASE
		        WHEN benchmark_types IS DISTINCT FROM $5::text[]
		          OR group_benchmarks IS DISTINCT FROM $14::jsonb
		          OR $20::jsonb = '{}'::jsonb
		        THEN '{}'::jsonb
		        ELSE group_last_scheduled_at
		    END,
		    updated_at = NOW()
		WHERE id = 1 AND version = $11
		RETURNING `+iqDetectionConfigColumns,
		cfg.Enabled,
		cfg.IntervalMinutes,
		cfg.IntervalMinutes/60,
		cfg.BenchmarkType,
		pq.Array(cfg.BenchmarkTypes),
		pq.Array(cfg.GroupIDs),
		cfg.Model,
		cfg.ReasoningEffort,
		cfg.TestsPerGroup,
		cfg.UpdatedBy,
		expectedVersion,
		cfg.UserVisible,
		groupModelsBytes,
		groupBenchmarksBytes,
		cfg.AutoQuarantineEnabled,
		cfg.QuarantineGroupID,
		cfg.RecoveryGroupID,
		cfg.QuarantineDurationMinutes,
		cfg.QuarantineMinAvailable,
		marshalIQMap(cfg.GroupIntervals), marshalIQMap(cfg.GroupFingerprintModes), marshalIQMap(cfg.GroupUserVisible), marshalIQMap(cfg.GroupQuarantineGroups),
		cfg.FingerprintMatchMode, cfg.FingerprintConfidenceThreshold, cfg.FingerprintFailStreak, cfg.QuarantineKeepSchedulable,
		cfg.QuarantineRecheckEnabled, cfg.QuarantineRecheckIntervalMinutes, cfg.QuarantineRecheckRequiredPasses,
		benchmarkSettingsBytes, benchmarkEffortsBytes, cfg.FingerprintPassRatio,
	)
	updated, err := scanIQDetectionConfig(row)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, service.ErrIQDetectionConfigConflict
	}
	if err != nil {
		return nil, fmt.Errorf("update iq detection config: %w", err)
	}
	return updated, nil
}

// ClaimScheduledTasks 在事务 + FOR UPDATE 内计算本轮到期的 (分组, 题型)，写回各 key 的调度时间与 last_scheduled_at。
// 无到期任务时返回 nil 配置（仍会冻结无记录 key 的回退时间）。
func (r *iqDetectionRepository) ClaimScheduledTasks(
	ctx context.Context,
	now time.Time,
) (*service.IQDetectionConfig, []service.IQScheduledTask, error) {
	now = now.UTC()
	tx, err := r.db.BeginTx(ctx, nil)
	if err != nil {
		return nil, nil, fmt.Errorf("begin iq detection schedule claim: %w", err)
	}
	defer func() { _ = tx.Rollback() }()
	cfg, err := scanIQDetectionConfig(tx.QueryRowContext(ctx, `SELECT `+iqDetectionConfigColumns+` FROM iq_detection_config
		WHERE id = 1 AND enabled = TRUE FOR UPDATE`))
	if errors.Is(err, sql.ErrNoRows) {
		return nil, nil, nil
	}
	if err != nil {
		return nil, nil, fmt.Errorf("lock iq detection config: %w", err)
	}
	tasks, last, changed := service.ComputeDueIQScheduledTasks(cfg, now)
	if !changed {
		return nil, nil, nil
	}
	data, err := json.Marshal(last)
	if err != nil {
		return nil, nil, fmt.Errorf("marshal iq benchmark schedule: %w", err)
	}
	var scheduledAt any
	if len(tasks) > 0 {
		scheduledAt = now
	}
	if _, err = tx.ExecContext(ctx, `UPDATE iq_detection_config
		SET group_benchmark_last_scheduled_at = $1,
		    last_scheduled_at = COALESCE($2::timestamptz, last_scheduled_at)
		WHERE id = 1`, data, scheduledAt); err != nil {
		return nil, nil, fmt.Errorf("claim iq detection scheduled tasks: %w", err)
	}
	if err = tx.Commit(); err != nil {
		return nil, nil, fmt.Errorf("commit iq detection schedule claim: %w", err)
	}
	if len(tasks) == 0 {
		return nil, nil, nil
	}
	cfg.LastScheduledAt = &now
	cfg.GroupBenchmarkLastScheduledAt = last
	return cfg, tasks, nil
}

func marshalIQJSONObject(value any) ([]byte, error) {
	data, err := json.Marshal(value)
	if err != nil {
		return nil, err
	}
	if string(data) == "null" {
		return []byte("{}"), nil
	}
	return data, nil
}

func unmarshalIQGroupModels(raw []byte) map[int64]string {
	out := map[int64]string{}
	if len(raw) == 0 {
		return out
	}
	if err := json.Unmarshal(raw, &out); err != nil || out == nil {
		return map[int64]string{}
	}
	return out
}

func unmarshalIQGroupBenchmarks(raw []byte) map[int64][]string {
	out := map[int64][]string{}
	if len(raw) == 0 {
		return out
	}
	if err := json.Unmarshal(raw, &out); err != nil || out == nil {
		return map[int64][]string{}
	}
	return out
}

func marshalIQMap[T int | int64 | bool | string | []string](values map[int64]T) []byte {
	if len(values) == 0 {
		return []byte("{}")
	}
	data, _ := json.Marshal(values)
	return data
}

func (r *iqDetectionRepository) CreateRun(ctx context.Context, run *service.IQDetectionRun) error {
	return createIQRun(ctx, r.db, run)
}

func createIQRun(ctx context.Context, db interface {
	QueryRowContext(context.Context, string, ...any) *sql.Row
}, run *service.IQDetectionRun) error {
	if run == nil {
		return errors.New("iq detection run is nil")
	}
	samples := run.Samples
	if samples == nil {
		samples = []service.IQDetectionSample{}
	}
	samplesBytes, err := json.Marshal(samples)
	if err != nil {
		return fmt.Errorf("marshal iq detection samples: %w", err)
	}
	run.BenchmarkType = service.NormalizeIQBenchmarkType(run.BenchmarkType)

	// 单样本隔离在探针结束后立即生效，汇总批次落库时再原子关联本次的记录。
	err = db.QueryRowContext(ctx, `
		WITH saved_run AS (
		INSERT INTO iq_detection_runs (
			group_id, group_name, platform, trigger_type, benchmark_type,
			requested_model, reasoning_effort,
			tests_count, graded_count, correct_count, avg_score, verdict,
			avg_input_tokens, avg_output_tokens, avg_reasoning_tokens,
			avg_latency_ms, avg_tps, response_model,
			answer_preview, error_message, samples,
			started_at, completed_at, run_mode
		) VALUES (
			$1, $2, $3, $4, $5,
			$6, $7,
			$8, $9, $10, $11, $12,
			$13, $14, $15,
			$16, $17, $18,
			$19, $20, $21,
			$22, $23, $24
		)
		RETURNING id, created_at
		), linked AS (
		    UPDATE iq_detection_quarantine_logs
		    SET run_id = (SELECT id FROM saved_run)
		    WHERE id = ANY($25::bigint[]) AND run_id IS NULL
		)
		SELECT id, created_at FROM saved_run`,
		run.GroupID,
		run.GroupName,
		run.Platform,
		run.TriggerType,
		run.BenchmarkType,
		run.RequestedModel,
		run.ReasoningEffort,
		run.TestsCount,
		run.GradedCount,
		run.CorrectCount,
		run.AvgScore,
		run.Verdict,
		run.AvgInputTokens,
		run.AvgOutputTokens,
		run.AvgReasoningTokens,
		run.AvgLatencyMs,
		run.AvgTPS,
		run.ResponseModel,
		run.AnswerPreview,
		run.ErrorMessage,
		samplesBytes,
		run.StartedAt.UTC(),
		run.CompletedAt.UTC(),
		run.RunMode,
		pq.Array(run.QuarantineLogIDs),
	).Scan(&run.ID, &run.CreatedAt)
	if err != nil {
		return fmt.Errorf("insert iq detection run: %w", err)
	}
	return nil
}

func (r *iqDetectionRepository) GetLatestRunsByGroupIDs(
	ctx context.Context,
	groupIDs []int64,
) (map[int64]*service.IQDetectionRun, error) {
	result := make(map[int64]*service.IQDetectionRun, len(groupIDs))
	if len(groupIDs) == 0 {
		return result, nil
	}

	rows, err := r.db.QueryContext(ctx, `
		SELECT DISTINCT ON (group_id)
			id, group_id, group_name, platform, trigger_type, COALESCE(benchmark_type, 'candy_logic'),
			requested_model, reasoning_effort,
			tests_count, graded_count, correct_count, avg_score, verdict,
			avg_input_tokens, avg_output_tokens, avg_reasoning_tokens,
			avg_latency_ms, avg_tps, response_model,
			answer_preview, error_message, COALESCE(samples, '[]'::jsonb),
			started_at, completed_at, created_at, run_mode
		FROM iq_detection_runs
		WHERE group_id = ANY($1)
		ORDER BY group_id, created_at DESC, id DESC`,
		pq.Array(groupIDs),
	)
	if err != nil {
		return nil, fmt.Errorf("query latest iq detection runs: %w", err)
	}
	defer func() { _ = rows.Close() }()

	for rows.Next() {
		run, scanErr := scanIQDetectionRunRow(rows)
		if scanErr != nil {
			return nil, scanErr
		}
		result[run.GroupID] = &run
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("iterate latest iq detection runs: %w", err)
	}
	return result, nil
}

func (r *iqDetectionRepository) GetLatestRunsByGroupAndBenchmark(
	ctx context.Context,
	groupIDs []int64,
) (map[int64]map[string]*service.IQDetectionRun, error) {
	result := make(map[int64]map[string]*service.IQDetectionRun, len(groupIDs))
	if len(groupIDs) == 0 {
		return result, nil
	}

	rows, err := r.db.QueryContext(ctx, `
		SELECT DISTINCT ON (group_id, COALESCE(benchmark_type, 'candy_logic'))
			id, group_id, group_name, platform, trigger_type, COALESCE(benchmark_type, 'candy_logic'),
			requested_model, reasoning_effort,
			tests_count, graded_count, correct_count, avg_score, verdict,
			avg_input_tokens, avg_output_tokens, avg_reasoning_tokens,
			avg_latency_ms, avg_tps, response_model,
			answer_preview, error_message, COALESCE(samples, '[]'::jsonb),
			started_at, completed_at, created_at, run_mode
		FROM iq_detection_runs
		WHERE group_id = ANY($1)
		ORDER BY group_id, COALESCE(benchmark_type, 'candy_logic'), created_at DESC, id DESC`,
		pq.Array(groupIDs),
	)
	if err != nil {
		return nil, fmt.Errorf("query latest iq detection runs by benchmark: %w", err)
	}
	defer func() { _ = rows.Close() }()

	for rows.Next() {
		run, scanErr := scanIQDetectionRunRow(rows)
		if scanErr != nil {
			return nil, scanErr
		}
		if result[run.GroupID] == nil {
			result[run.GroupID] = make(map[string]*service.IQDetectionRun, 2)
		}
		result[run.GroupID][run.BenchmarkType] = &run
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("iterate latest iq detection runs by benchmark: %w", err)
	}
	return result, nil
}

// GetLatestRunsByGroupBenchmarkModel 按 (group_id, benchmark_type, requested_model) 取最新一条记录。
func (r *iqDetectionRepository) GetLatestRunsByGroupBenchmarkModel(
	ctx context.Context,
	groupIDs []int64,
) (map[int64]map[string]map[string]*service.IQDetectionRun, error) {
	result := make(map[int64]map[string]map[string]*service.IQDetectionRun, len(groupIDs))
	if len(groupIDs) == 0 {
		return result, nil
	}

	rows, err := r.db.QueryContext(ctx, `
		SELECT DISTINCT ON (group_id, COALESCE(benchmark_type, 'candy_logic'), requested_model)
			id, group_id, group_name, platform, trigger_type, COALESCE(benchmark_type, 'candy_logic'),
			requested_model, reasoning_effort,
			tests_count, graded_count, correct_count, avg_score, verdict,
			avg_input_tokens, avg_output_tokens, avg_reasoning_tokens,
			avg_latency_ms, avg_tps, response_model,
			answer_preview, error_message, COALESCE(samples, '[]'::jsonb),
			started_at, completed_at, created_at, run_mode
		FROM iq_detection_runs
		WHERE group_id = ANY($1)
		ORDER BY group_id, COALESCE(benchmark_type, 'candy_logic'), requested_model, created_at DESC, id DESC`,
		pq.Array(groupIDs),
	)
	if err != nil {
		return nil, fmt.Errorf("query latest iq detection runs by model: %w", err)
	}
	defer func() { _ = rows.Close() }()

	for rows.Next() {
		run, scanErr := scanIQDetectionRunRow(rows)
		if scanErr != nil {
			return nil, scanErr
		}
		if result[run.GroupID] == nil {
			result[run.GroupID] = make(map[string]map[string]*service.IQDetectionRun, 3)
		}
		if result[run.GroupID][run.BenchmarkType] == nil {
			result[run.GroupID][run.BenchmarkType] = make(map[string]*service.IQDetectionRun, 1)
		}
		result[run.GroupID][run.BenchmarkType][run.RequestedModel] = &run
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("iterate latest iq detection runs by model: %w", err)
	}
	return result, nil
}

func (r *iqDetectionRepository) ListRuns(
	ctx context.Context,
	filter service.IQDetectionRunFilter,
) ([]service.IQDetectionRun, int64, error) {
	page := filter.Page
	if page <= 0 {
		page = 1
	}
	pageSize := filter.PageSize
	if pageSize <= 0 {
		pageSize = 20
	}
	offset := (page - 1) * pageSize

	// GroupIDs == nil 表示不限制分组（管理端）；非 nil（含空切片）表示仅返回该集合内的分组记录。
	var groupScope any
	if filter.GroupIDs != nil {
		if len(filter.GroupIDs) == 0 {
			return []service.IQDetectionRun{}, 0, nil
		}
		groupScope = pq.Array(filter.GroupIDs)
	}

	var total int64
	err := r.db.QueryRowContext(ctx, `
		SELECT COUNT(*)
		FROM iq_detection_runs
		WHERE ($1::bigint = 0 OR group_id = $1)
		  AND ($2::text = '' OR verdict = $2)
		  AND ($3::text = '' OR COALESCE(benchmark_type, 'candy_logic') = $3)
		  AND ($4::bigint[] IS NULL OR trigger_type <> 'quarantine_recheck')
		  AND ($4::bigint[] IS NULL OR group_id = ANY($4))
		  AND ($5::text = '' OR requested_model = $5)`,
		filter.GroupID,
		filter.Verdict,
		filter.BenchmarkType,
		groupScope,
		filter.Model,
	).Scan(&total)
	if err != nil {
		return nil, 0, fmt.Errorf("count iq detection runs: %w", err)
	}
	if total == 0 {
		return []service.IQDetectionRun{}, 0, nil
	}

	rows, err := r.db.QueryContext(ctx, `
		SELECT
			id, group_id, group_name, platform, trigger_type, COALESCE(benchmark_type, 'candy_logic'),
			requested_model, reasoning_effort,
			tests_count, graded_count, correct_count, avg_score, verdict,
			avg_input_tokens, avg_output_tokens, avg_reasoning_tokens,
			avg_latency_ms, avg_tps, response_model,
			answer_preview, error_message, COALESCE(samples, '[]'::jsonb),
			started_at, completed_at, created_at, run_mode
		FROM iq_detection_runs
		WHERE ($1::bigint = 0 OR group_id = $1)
		  AND ($2::text = '' OR verdict = $2)
		  AND ($3::text = '' OR COALESCE(benchmark_type, 'candy_logic') = $3)
		  AND ($4::bigint[] IS NULL OR trigger_type <> 'quarantine_recheck')
		  AND ($4::bigint[] IS NULL OR group_id = ANY($4))
		  AND ($5::text = '' OR requested_model = $5)
		ORDER BY created_at DESC, id DESC
		LIMIT $6 OFFSET $7`,
		filter.GroupID,
		filter.Verdict,
		filter.BenchmarkType,
		groupScope,
		filter.Model,
		pageSize,
		offset,
	)
	if err != nil {
		return nil, 0, fmt.Errorf("list iq detection runs: %w", err)
	}
	defer func() { _ = rows.Close() }()

	items := make([]service.IQDetectionRun, 0, pageSize)
	for rows.Next() {
		run, scanErr := scanIQDetectionRunRow(rows)
		if scanErr != nil {
			return nil, 0, scanErr
		}
		items = append(items, run)
	}
	if err := rows.Err(); err != nil {
		return nil, 0, fmt.Errorf("iterate iq detection runs: %w", err)
	}
	return items, total, nil
}

func (r *iqDetectionRepository) PruneGroupRuns(ctx context.Context, groupID int64, keepLatest int) error {
	if keepLatest <= 0 {
		return nil
	}
	_, err := r.db.ExecContext(ctx, `
		DELETE FROM iq_detection_runs
		WHERE id IN (
		    SELECT id FROM (
		        SELECT id,
		               ROW_NUMBER() OVER (
		                   PARTITION BY COALESCE(benchmark_type, 'candy_logic'), requested_model
		                   ORDER BY created_at DESC, id DESC
		               ) AS rn
		        FROM iq_detection_runs
		        WHERE group_id = $1
		    ) ranked
		    WHERE ranked.rn > $2
		)`,
		groupID,
		keepLatest,
	)
	if err != nil {
		return fmt.Errorf("prune iq detection runs: %w", err)
	}
	return nil
}

func scanIQDetectionRunRow(rows *sql.Rows) (service.IQDetectionRun, error) {
	var (
		run        service.IQDetectionRun
		rawSamples []byte
	)
	err := rows.Scan(
		&run.ID,
		&run.GroupID,
		&run.GroupName,
		&run.Platform,
		&run.TriggerType,
		&run.BenchmarkType,
		&run.RequestedModel,
		&run.ReasoningEffort,
		&run.TestsCount,
		&run.GradedCount,
		&run.CorrectCount,
		&run.AvgScore,
		&run.Verdict,
		&run.AvgInputTokens,
		&run.AvgOutputTokens,
		&run.AvgReasoningTokens,
		&run.AvgLatencyMs,
		&run.AvgTPS,
		&run.ResponseModel,
		&run.AnswerPreview,
		&run.ErrorMessage,
		&rawSamples,
		&run.StartedAt,
		&run.CompletedAt,
		&run.CreatedAt,
		&run.RunMode,
	)
	if err != nil {
		return run, fmt.Errorf("scan iq detection run: %w", err)
	}
	run.BenchmarkType = service.NormalizeIQBenchmarkType(run.BenchmarkType)
	if len(rawSamples) > 0 {
		_ = json.Unmarshal(rawSamples, &run.Samples)
	}
	if run.Samples == nil {
		run.Samples = []service.IQDetectionSample{}
	}
	return run, nil
}
