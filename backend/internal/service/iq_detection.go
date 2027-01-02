package service

import (
	"context"
	"errors"
	"fmt"
	"math"
	"math/rand/v2"
	"sort"
	"strings"
	"sync"
	"time"
	"unicode"
	"unicode/utf8"

	"github.com/Wei-Shaw/sub2api/internal/pkg/logger"
	"github.com/Wei-Shaw/sub2api/internal/pkg/openai"
	"golang.org/x/sync/errgroup"
)

const (
	IQDetectionDefaultModel              = openai.DefaultTestModel
	IQDetectionDefaultEffort             = "medium"
	IQDetectionDefaultIntervalMinutes    = 720
	IQDetectionDefaultTestsPerGroup      = 1
	IQDetectionMaxTestsPerGroup          = 5
	IQDetectionMaxRetentionPerGroup      = 50
	IQDetectionMaxAnswerPreviewRune      = 400
	IQDetectionMaxConcurrentGroups       = 3
	IQDetectionSingleProbeTimeout        = 3 * time.Minute
	IQDetectionPelicanSingleProbeTimeout = 8 * time.Minute
	IQDetectionBatchExecutionTimeout     = 30 * time.Minute
	IQDetectionDubiasProbeTimeout        = 5 * time.Minute

	IQDetectionTriggerManual            = "manual"
	IQDetectionTriggerScheduled         = "scheduled"
	IQDetectionTriggerQuarantineRecheck = "quarantine_recheck"

	IQVerdictNormal   = "normal"
	IQVerdictWarning  = "warning"
	IQVerdictDegraded = "degraded"
	IQVerdictError    = "error"

	IQDetectionCandyExpectedAnswer = "21"
)

// IQDetectionCandyPrompt 为社区广泛采用的 Codex 抽屉原理黑袋摸糖推理题（标准答案：21）。
// 来源参考：haowang02/codex-candy-eval。
const IQDetectionCandyPrompt = `不使用任何外部工具回答以下问题：

在一个黑色的袋子里放有三种口味的糖果，每种糖果有两种不同的形状（圆形和五角星形，不同的形状靠手感可以分辨）。现已知不同口味的糖和不同形状的数量统计如下表。参赛者需要在活动前决定摸出的糖果数目，那么，最少取出多少个糖果才能保证手中同时拥有不同形状的苹果味和桃子味的糖？（同时手中有圆形苹果味匹配五角星桃子味糖果，或者有圆形桃子味匹配五角星苹果味糖果都满足要求）

        苹果味  桃子味  西瓜味
圆形       7      9      8
五角星形   7      6      4`

var (
	ErrIQDetectionConfigConflict = errors.New("iq detection config version conflict")
	ErrIQDetectionInvalidConfig  = errors.New("invalid iq detection config")
	ErrIQDetectionNoGroups       = errors.New("no target groups configured for iq detection")
)

// IQDetectionConfig 管理端智商检测单例配置。
type IQDetectionConfig struct {
	Version         int64              `json:"version"`
	Enabled         bool               `json:"enabled"`
	UserVisible     bool               `json:"user_visible"`
	IntervalMinutes int                `json:"interval_minutes"`
	BenchmarkType   string             `json:"benchmark_type"`
	BenchmarkTypes  []string           `json:"benchmark_types"`
	GroupIDs        []int64            `json:"group_ids"`
	GroupModels     map[int64]string   `json:"group_models"`
	GroupBenchmarks map[int64][]string `json:"group_benchmarks"`
	Model           string             `json:"model"`
	ReasoningEffort string             `json:"reasoning_effort"`
	TestsPerGroup   int                `json:"tests_per_group"`
	LastScheduledAt *time.Time         `json:"last_scheduled_at"`
	UpdatedAt       time.Time          `json:"updated_at"`
	UpdatedBy       *int64             `json:"updated_by"`
	BuiltinPrompt   string             `json:"builtin_prompt"`
	BuiltinPrompts  map[string]string  `json:"builtin_prompts,omitempty"`

	AutoQuarantineEnabled            bool                `json:"auto_quarantine_enabled"`
	QuarantineGroupID                *int64              `json:"quarantine_group_id"`
	RecoveryGroupID                  *int64              `json:"recovery_group_id"`
	QuarantineDurationMinutes        int                 `json:"quarantine_duration_minutes"`
	QuarantineMinAvailable           int                 `json:"quarantine_min_available"`
	GroupIntervals                   map[int64]int       `json:"group_intervals"`
	GroupLastScheduledAt             map[int64]time.Time `json:"group_last_scheduled_at"`
	GroupFingerprintModes            map[int64]string    `json:"group_fingerprint_modes"`
	GroupUserVisible                 map[int64]bool      `json:"group_user_visible"`
	GroupQuarantineGroups            map[int64]int64     `json:"group_quarantine_groups"`
	FingerprintMatchMode             string              `json:"fingerprint_match_mode"`
	FingerprintConfidenceThreshold   int                 `json:"fingerprint_confidence_threshold"`
	FingerprintFailStreak            int                 `json:"fingerprint_fail_streak"`
	QuarantineKeepSchedulable        bool                `json:"quarantine_keep_schedulable"`
	QuarantineRecheckEnabled         bool                `json:"quarantine_recheck_enabled"`
	QuarantineRecheckIntervalMinutes int                 `json:"quarantine_recheck_interval_minutes"`
	QuarantineRecheckRequiredPasses  int                 `json:"quarantine_recheck_required_passes"`

	// GroupBenchmarkSettings 分组 × 题型独立设置（GET 恒为完整视图；缺省时由旧字段推导）。
	GroupBenchmarkSettings map[int64]map[string]IQGroupBenchmarkSetting `json:"group_benchmark_settings"`
	// GroupBenchmarkLastScheduledAt 调度器内部状态（key "<gid>:<benchmark>"），只读暴露，PUT 时忽略。
	GroupBenchmarkLastScheduledAt map[string]time.Time `json:"group_benchmark_last_scheduled_at"`
	// BenchmarkEfforts 按题型的推理强度（GET 恒三项齐全，缺省回退 reasoning_effort）。
	BenchmarkEfforts map[string]string `json:"benchmark_efforts"`
	// FingerprintPassRatio 指纹多账号判定 normal 所需匹配率（0..100，默认 80）。
	FingerprintPassRatio int `json:"fingerprint_pass_ratio"`
}

// IQDetectionSample 单次抽检请求样本明细。
type IQDetectionSample struct {
	RunIndex        int                         `json:"run_index"`
	AccountID       int64                       `json:"account_id,omitempty"`
	AccountName     string                      `json:"account_name,omitempty"`
	AccountType     string                      `json:"account_type,omitempty"`
	Protocol        string                      `json:"protocol,omitempty"`
	OK              bool                        `json:"ok"`
	Graded          bool                        `json:"graded"`
	Score           int                         `json:"score,omitempty"`
	InputTokens     int                         `json:"input_tokens"`
	OutputTokens    int                         `json:"output_tokens"`
	ReasoningTokens int                         `json:"reasoning_tokens"`
	LatencyMs       int                         `json:"latency_ms"`
	TPS             float64                     `json:"tps"`
	ResponseModel   string                      `json:"response_model"`
	AnswerText      string                      `json:"answer_text"`
	ArtifactHTML    string                      `json:"artifact_html,omitempty"`
	PelicanEval     *IQDetectionPelicanEval     `json:"pelican_eval,omitempty"`
	Verdict         string                      `json:"verdict,omitempty"`
	FingerprintEval *IQDetectionFingerprintEval `json:"fingerprint_eval,omitempty"`
	ErrorMessage    string                      `json:"error_message,omitempty"`
}

// IQDetectionRun 单个分组一次抽检批次的聚合记录。
type IQDetectionRun struct {
	ID                 int64               `json:"id"`
	GroupID            int64               `json:"group_id"`
	GroupName          string              `json:"group_name"`
	Platform           string              `json:"platform"`
	TriggerType        string              `json:"trigger_type"`
	RunMode            string              `json:"run_mode,omitempty"`
	BenchmarkType      string              `json:"benchmark_type"`
	RequestedModel     string              `json:"requested_model"`
	ReasoningEffort    string              `json:"reasoning_effort"`
	TestsCount         int                 `json:"tests_count"`
	GradedCount        int                 `json:"graded_count"`
	CorrectCount       int                 `json:"correct_count"`
	AvgScore           float64             `json:"avg_score"`
	Verdict            string              `json:"verdict"`
	AvgInputTokens     int                 `json:"avg_input_tokens"`
	AvgOutputTokens    int                 `json:"avg_output_tokens"`
	AvgReasoningTokens int                 `json:"avg_reasoning_tokens"`
	AvgLatencyMs       int                 `json:"avg_latency_ms"`
	AvgTPS             float64             `json:"avg_tps"`
	ResponseModel      string              `json:"response_model"`
	AnswerPreview      string              `json:"answer_preview"`
	ErrorMessage       string              `json:"error_message"`
	Samples            []IQDetectionSample `json:"samples"`
	QuarantineLogIDs   []int64             `json:"-"`
	// Skipped 表示本次探测因模型在全部候选账号上不可用而无任何样本，不应落库。
	Skipped     bool      `json:"-"`
	StartedAt   time.Time `json:"started_at"`
	CompletedAt time.Time `json:"completed_at"`
	CreatedAt   time.Time `json:"created_at"`
}

// IQDetectionGroupStatus 已配置分组的实时抽检状态视图。
type IQDetectionGroupStatus struct {
	GroupID                 int64                      `json:"group_id"`
	GroupName               string                     `json:"group_name"`
	GroupKind               string                     `json:"group_kind,omitempty"`
	Platform                string                     `json:"platform"`
	ConfiguredModel         string                     `json:"configured_model,omitempty"`
	ConfiguredBenchmarks    []string                   `json:"configured_benchmarks,omitempty"`
	GroupStatus             string                     `json:"group_status"`
	SchedulableAccountCount int                        `json:"schedulable_account_count"`
	InFlight                bool                       `json:"in_flight"`
	InFlightBenchmarks      []string                   `json:"in_flight_benchmarks,omitempty"`
	LatestRun               *IQDetectionRun            `json:"latest_run"`
	LatestRunsByBenchmark   map[string]*IQDetectionRun `json:"latest_runs_by_benchmark,omitempty"`
	// LatestRunsByBenchmarkModel 每个题型下每个请求模型的最新一条记录（恒为非 nil 对象）。
	LatestRunsByBenchmarkModel map[string]map[string]*IQDetectionRun `json:"latest_runs_by_benchmark_model"`
}

// IQDetectionOverviewSummary 管理端概览指标卡片汇总。
type IQDetectionOverviewSummary struct {
	QuarantinedCount int64 `json:"quarantined_count"`
	ConfiguredCount  int   `json:"configured_count"`
	TestedCount      int   `json:"tested_count"`
	NormalCount      int   `json:"normal_count"`
	WarningCount     int   `json:"warning_count"`
	DegradedCount    int   `json:"degraded_count"`
	ErrorCount       int   `json:"error_count"`
	UntestedCount    int   `json:"untested_count"`
}

// IQDetectionOverview 概览页完整返回结构。
type IQDetectionOverview struct {
	Config  *IQDetectionConfig         `json:"config"`
	Summary IQDetectionOverviewSummary `json:"summary"`
	Groups  []IQDetectionGroupStatus   `json:"groups"`
}

// IQDetectionRunFilter 抽检历史分页过滤参数。
type IQDetectionRunFilter struct {
	GroupID int64
	// GroupIDs 非 nil 时将结果限制在该分组集合内（用户侧只读视图的可见分组范围）；nil 表示不限制（管理端）。
	GroupIDs      []int64
	Verdict       string
	BenchmarkType string
	// Model 非空时精确匹配 requested_model。
	Model    string
	Page     int
	PageSize int
}

// IQDetectionRunNowInput 手动立即触发抽检入参（空字段回退当前已保存配置）。
type IQDetectionRunNowInput struct {
	GroupIDs        []int64  `json:"group_ids"`
	BenchmarkType   string   `json:"benchmark_type"`
	BenchmarkTypes  []string `json:"benchmark_types"`
	Model           string   `json:"model"`
	Models          []string `json:"models,omitempty"`
	ReasoningEffort string   `json:"reasoning_effort"`
	TestsPerGroup   int      `json:"tests_per_group"`
	RunMode         string   `json:"run_mode,omitempty"`
	AccountIDs      []int64  `json:"account_ids,omitempty"`
}

// IQDetectionRunBatchResult 触发分组抽检后的批量结果。
type IQDetectionRunBatchResult struct {
	RequestedGroups       int              `json:"requested_groups"`
	ExecutedGroups        int              `json:"executed_groups"`
	Async                 bool             `json:"async,omitempty"`
	SkippedInFlightGroups []int64          `json:"skipped_in_flight_groups"`
	Runs                  []IQDetectionRun `json:"runs"`
}

// IQDetectionRepository 智商检测持久化接口（由 repository 层实现，不引入 ent/redis）。
type IQDetectionRepository interface {
	IQDetectionQuarantineRepository
	GetConfig(ctx context.Context) (*IQDetectionConfig, error)
	UpdateConfig(ctx context.Context, cfg IQDetectionConfig, expectedVersion int64) (*IQDetectionConfig, error)
	// ClaimScheduledTasks 在事务 + FOR UPDATE 内计算并抢占本轮到期的 (分组, 题型)；无到期任务时返回 nil 配置。
	ClaimScheduledTasks(ctx context.Context, now time.Time) (*IQDetectionConfig, []IQScheduledTask, error)
	CreateRun(ctx context.Context, run *IQDetectionRun) error
	GetLatestRunsByGroupIDs(ctx context.Context, groupIDs []int64) (map[int64]*IQDetectionRun, error)
	GetLatestRunsByGroupAndBenchmark(ctx context.Context, groupIDs []int64) (map[int64]map[string]*IQDetectionRun, error)
	GetLatestRunsByGroupBenchmarkModel(ctx context.Context, groupIDs []int64) (map[int64]map[string]map[string]*IQDetectionRun, error)
	ListRuns(ctx context.Context, filter IQDetectionRunFilter) ([]IQDetectionRun, int64, error)
	PruneGroupRuns(ctx context.Context, groupID int64, keepLatest int) error
}

// IQDetectionProbeResult 单次上游探测原始观测值。
type IQDetectionProbeResult struct {
	Protocol        string
	InputTokens     int
	OutputTokens    int
	ReasoningTokens int
	ResponseModel   string
	AnswerText      string
}

// IQDetectionProber 抽象账号级单次推理题探测执行器，便于单元测试与真实上游解耦。
type IQDetectionProber interface {
	ProbeAccount(ctx context.Context, account *Account, model string, effort string, prompt string) (*IQDetectionProbeResult, error)
}

// DefaultIQDetectionConfig 返回默认智商检测配置。
func DefaultIQDetectionConfig() IQDetectionConfig {
	return IQDetectionConfig{
		Version:         1,
		Enabled:         false,
		IntervalMinutes: IQDetectionDefaultIntervalMinutes,
		BenchmarkType:   IQBenchmarkCandyLogic,
		BenchmarkTypes:  []string{IQBenchmarkCandyLogic},
		GroupIDs:        []int64{},
		GroupModels:     map[int64]string{},
		GroupBenchmarks: map[int64][]string{},
		Model:           IQDetectionDefaultModel,
		ReasoningEffort: IQDetectionDefaultEffort,
		TestsPerGroup:   IQDetectionDefaultTestsPerGroup,
		BuiltinPrompt:   IQDetectionCandyPrompt,
		BuiltinPrompts:  BuiltinIQDetectionPrompts(),

		QuarantineDurationMinutes:        IQDetectionDefaultQuarantineDurationMinutes,
		QuarantineMinAvailable:           IQDetectionDefaultQuarantineMinAvailable,
		GroupIntervals:                   map[int64]int{},
		GroupLastScheduledAt:             map[int64]time.Time{},
		GroupFingerprintModes:            map[int64]string{},
		GroupUserVisible:                 map[int64]bool{},
		GroupQuarantineGroups:            map[int64]int64{},
		FingerprintMatchMode:             "family",
		FingerprintConfidenceThreshold:   75,
		FingerprintFailStreak:            1,
		QuarantineRecheckIntervalMinutes: 15,
		QuarantineRecheckRequiredPasses:  2,
		GroupBenchmarkSettings:           map[int64]map[string]IQGroupBenchmarkSetting{},
		GroupBenchmarkLastScheduledAt:    map[string]time.Time{},
		BenchmarkEfforts:                 map[string]string{},
		FingerprintPassRatio:             IQDetectionDefaultFingerprintPassRatio,
	}
}

// NormalizeAndValidateIQDetectionConfig 归一化并校验配置。
func NormalizeAndValidateIQDetectionConfig(input IQDetectionConfig) (IQDetectionConfig, error) {
	cfg := input

	if cfg.IntervalMinutes == 0 {
		cfg.IntervalMinutes = IQDetectionDefaultIntervalMinutes
	}
	if !validIQInterval(cfg.IntervalMinutes) {
		return cfg, fmt.Errorf("%w: interval_minutes must be one of 5, 15, 30, 60, 360, 720, 1440", ErrIQDetectionInvalidConfig)
	}

	benchTypes, err := NormalizeAndValidateIQBenchmarkTypes(cfg.BenchmarkTypes, cfg.BenchmarkType)
	if err != nil {
		return cfg, err
	}
	cfg.BenchmarkTypes = benchTypes
	cfg.BenchmarkType = benchTypes[0]

	cfg.Model = strings.TrimSpace(cfg.Model)
	if cfg.Model == "" {
		cfg.Model = IQDetectionDefaultModel
	}
	if len(cfg.Model) > 128 {
		return cfg, fmt.Errorf("%w: model exceeds 128 characters", ErrIQDetectionInvalidConfig)
	}

	cfg.ReasoningEffort = strings.ToLower(strings.TrimSpace(cfg.ReasoningEffort))
	if cfg.ReasoningEffort == "" {
		cfg.ReasoningEffort = IQDetectionDefaultEffort
	}
	if !isValidIQDetectionEffort(cfg.ReasoningEffort) {
		return cfg, fmt.Errorf("%w: reasoning_effort must be one of low, medium, high, xhigh, max", ErrIQDetectionInvalidConfig)
	}

	if cfg.TestsPerGroup == 0 {
		cfg.TestsPerGroup = IQDetectionDefaultTestsPerGroup
	}
	if cfg.TestsPerGroup < 1 || cfg.TestsPerGroup > IQDetectionMaxTestsPerGroup {
		return cfg, fmt.Errorf("%w: tests_per_group must be between 1 and %d", ErrIQDetectionInvalidConfig, IQDetectionMaxTestsPerGroup)
	}

	cfg.GroupIDs = deduplicatePositiveInt64s(cfg.GroupIDs)
	cfg.GroupQuarantineGroups = selectedIQSettings(cfg.GroupIDs, cfg.GroupQuarantineGroups)
	if err := normalizeIQQuarantineConfig(&cfg); err != nil {
		return cfg, err
	}
	groupModels, err := NormalizeIQGroupModels(cfg.GroupModels)
	if err != nil {
		return cfg, err
	}
	cfg.GroupModels = groupModels
	groupBenchmarks, err := NormalizeIQGroupBenchmarks(cfg.GroupBenchmarks)
	if err != nil {
		return cfg, err
	}
	cfg.GroupBenchmarks = groupBenchmarks
	cfg.GroupIntervals = selectedIQSettings(cfg.GroupIDs, cfg.GroupIntervals)
	cfg.GroupFingerprintModes = selectedIQSettings(cfg.GroupIDs, cfg.GroupFingerprintModes)
	cfg.GroupUserVisible = selectedIQSettings(cfg.GroupIDs, cfg.GroupUserVisible)
	for gid, interval := range cfg.GroupIntervals {
		if interval != 0 && !validIQInterval(interval) {
			return cfg, fmt.Errorf("%w: invalid group_intervals[%d]", ErrIQDetectionInvalidConfig, gid)
		}
	}
	if cfg.GroupLastScheduledAt == nil {
		cfg.GroupLastScheduledAt = map[int64]time.Time{}
	}

	for gid, mode := range cfg.GroupFingerprintModes {
		mode = strings.ToLower(strings.TrimSpace(mode))
		if mode == "" {
			mode = iqAccountPatrol
		}
		if mode != iqGroupSample && mode != iqAccountPatrol {
			return cfg, fmt.Errorf("%w: group_fingerprint_modes[%d] must be group_sample or account_patrol", ErrIQDetectionInvalidConfig, gid)
		}
		cfg.GroupFingerprintModes[gid] = mode
	}

	efforts, err := normalizeIQBenchmarkEfforts(cfg.BenchmarkEfforts)
	if err != nil {
		return cfg, err
	}
	cfg.BenchmarkEfforts = efforts
	if cfg.GroupBenchmarkSettings != nil {
		if err := normalizeIQGroupBenchmarkSettings(&cfg); err != nil {
			return cfg, err
		}
	}

	if cfg.FingerprintMatchMode == "" && cfg.FingerprintFailStreak == 0 {
		cfg.FingerprintFailStreak = 1
		if cfg.FingerprintConfidenceThreshold == 0 {
			cfg.FingerprintConfidenceThreshold = 75
		}
		if cfg.FingerprintPassRatio == 0 {
			cfg.FingerprintPassRatio = IQDetectionDefaultFingerprintPassRatio
		}
	}
	if cfg.FingerprintPassRatio < 0 || cfg.FingerprintPassRatio > 100 {
		return cfg, fmt.Errorf("%w: fingerprint_pass_ratio must be between 0 and 100", ErrIQDetectionInvalidConfig)
	}
	if cfg.FingerprintMatchMode == "" {
		cfg.FingerprintMatchMode = "family"
	}
	cfg.FingerprintMatchMode = strings.ToLower(strings.TrimSpace(cfg.FingerprintMatchMode))
	if cfg.FingerprintMatchMode != "exact" && cfg.FingerprintMatchMode != "family" {
		return cfg, fmt.Errorf("%w: fingerprint_match_mode must be exact or family", ErrIQDetectionInvalidConfig)
	}

	if cfg.FingerprintConfidenceThreshold < 0 || cfg.FingerprintConfidenceThreshold > 100 {
		return cfg, fmt.Errorf("%w: fingerprint_confidence_threshold must be between 0 and 100", ErrIQDetectionInvalidConfig)
	}

	if cfg.FingerprintFailStreak < 1 || cfg.FingerprintFailStreak > 10 {
		return cfg, fmt.Errorf("%w: fingerprint_fail_streak must be between 1 and 10", ErrIQDetectionInvalidConfig)
	}
	if cfg.QuarantineRecheckIntervalMinutes == 0 && cfg.QuarantineRecheckRequiredPasses == 0 {
		cfg.QuarantineRecheckIntervalMinutes = 15
		cfg.QuarantineRecheckRequiredPasses = 2
	}
	if cfg.QuarantineRecheckIntervalMinutes < 5 || cfg.QuarantineRecheckIntervalMinutes > 1440 {
		return cfg, fmt.Errorf("%w: quarantine_recheck_interval_minutes must be between 5 and 1440", ErrIQDetectionInvalidConfig)
	}

	if cfg.QuarantineRecheckRequiredPasses < 1 || cfg.QuarantineRecheckRequiredPasses > 10 {
		return cfg, fmt.Errorf("%w: quarantine_recheck_required_passes must be between 1 and 10", ErrIQDetectionInvalidConfig)
	}
	cfg.BuiltinPrompt = IQDetectionPromptForBenchmark(cfg.BenchmarkType)
	cfg.BuiltinPrompts = BuiltinIQDetectionPrompts()
	return cfg, nil
}

func validIQInterval(minutes int) bool {
	switch minutes {
	case 5, 15, 30, 60, 360, 720, 1440:
		return true
	}
	return false
}

func selectedIQSettings[T any](ids []int64, settings map[int64]T) map[int64]T {
	out := make(map[int64]T, len(settings))
	for _, id := range ids {
		if value, ok := settings[id]; ok {
			out[id] = value
		}
	}
	return out
}

func isValidIQDetectionEffort(effort string) bool {
	switch effort {
	case "low", "medium", "high", "xhigh", "max":
		return true
	default:
		return false
	}
}

func deduplicatePositiveInt64s(values []int64) []int64 {
	if len(values) == 0 {
		return []int64{}
	}
	seen := make(map[int64]struct{}, len(values))
	out := make([]int64, 0, len(values))
	for _, v := range values {
		if v <= 0 {
			continue
		}
		if _, exists := seen[v]; exists {
			continue
		}
		seen[v] = struct{}{}
		out = append(out, v)
	}
	return out
}

// MatchStandaloneNumber 等价于正则 (?<!\d)<target>(?!\d)，但不依赖 RE2 不支持的前后向断言。
func MatchStandaloneNumber(text, target string) bool {
	if target == "" || text == "" {
		return false
	}
	offset := 0
	for offset < len(text) {
		idx := strings.Index(text[offset:], target)
		if idx < 0 {
			return false
		}
		absStart := offset + idx
		absEnd := absStart + len(target)

		prevIsDigit := false
		if absStart > 0 {
			r, _ := utf8.DecodeLastRuneInString(text[:absStart])
			prevIsDigit = unicode.IsDigit(r)
		}

		nextIsDigit := false
		if absEnd < len(text) {
			r, _ := utf8.DecodeRuneInString(text[absEnd:])
			nextIsDigit = unicode.IsDigit(r)
		}

		if !prevIsDigit && !nextIsDigit {
			return true
		}
		offset = absStart + 1
	}
	return false
}

// EvaluateIQDetectionVerdict 根据本轮已评分样本的正确数给出分组级结论（仅依据答案是否正确，不对 reasoning_tokens 做截断判罚）。
func EvaluateIQDetectionVerdict(gradedCount, correctCount int) string {
	if gradedCount <= 0 {
		return IQVerdictError
	}
	if correctCount == gradedCount {
		return IQVerdictNormal
	}
	if correctCount == 0 || correctCount*2 < gradedCount {
		return IQVerdictDegraded
	}
	return IQVerdictWarning
}

func computeSampleTPS(outputTokens, reasoningTokens, latencyMs int) float64 {
	if latencyMs <= 0 {
		return 0
	}
	genTokens := outputTokens
	if reasoningTokens > genTokens {
		genTokens = reasoningTokens
	}
	if genTokens <= 0 {
		return 0
	}
	raw := float64(genTokens) / (float64(latencyMs) / 1000.0)
	return math.Round(raw*10) / 10
}

func truncateRunes(s string, maxRunes int) string {
	trimmed := strings.TrimSpace(s)
	if maxRunes <= 0 || utf8.RuneCountInString(trimmed) <= maxRunes {
		return trimmed
	}
	runes := []rune(trimmed)
	return string(runes[:maxRunes]) + "…"
}

type iqInFlightKey struct {
	groupID       int64
	benchmarkType string
}

// IQDetectionService 管理端智商检测核心服务。
type IQDetectionService struct {
	repo        IQDetectionRepository
	groupRepo   GroupRepository
	accountRepo AccountRepository
	prober      IQDetectionProber
	settings    *SettingService
	pricing     accountModelPricingLookup

	detectorMu      sync.Mutex
	detector        DubiasDetector
	detectorExpires time.Time

	inFlightMu sync.Mutex
	inFlight   map[iqInFlightKey]struct{}

	bgMu            sync.Mutex
	shutdownCtx     context.Context
	shutdownCancel  context.CancelFunc
	activeBgBatches int
	bgIdleCh        chan struct{}
}

// NewIQDetectionService 创建 IQDetectionService。
func NewIQDetectionService(
	repo IQDetectionRepository,
	groupRepo GroupRepository,
	accountRepo AccountRepository,
	prober IQDetectionProber,
) *IQDetectionService {
	shutdownCtx, shutdownCancel := context.WithCancel(context.Background())
	return &IQDetectionService{
		repo:           repo,
		groupRepo:      groupRepo,
		accountRepo:    accountRepo,
		prober:         prober,
		inFlight:       make(map[iqInFlightKey]struct{}),
		shutdownCtx:    shutdownCtx,
		shutdownCancel: shutdownCancel,
	}
}

// GetConfig 获取单例配置。
func (s *IQDetectionService) GetConfig(ctx context.Context) (*IQDetectionConfig, error) {
	cfg, err := s.repo.GetConfig(ctx)
	if err != nil {
		return nil, err
	}
	if cfg.GroupIDs == nil {
		cfg.GroupIDs = []int64{}
	}
	if cfg.GroupModels == nil {
		cfg.GroupModels = map[int64]string{}
	}
	if cfg.GroupBenchmarks == nil {
		cfg.GroupBenchmarks = map[int64][]string{}
	}
	if cfg.GroupIntervals == nil {
		cfg.GroupIntervals = map[int64]int{}
	}
	if cfg.GroupLastScheduledAt == nil {
		cfg.GroupLastScheduledAt = map[int64]time.Time{}
	}
	if cfg.GroupFingerprintModes == nil {
		cfg.GroupFingerprintModes = map[int64]string{}
	}
	if cfg.GroupUserVisible == nil {
		cfg.GroupUserVisible = map[int64]bool{}
	}
	if cfg.GroupQuarantineGroups == nil {
		cfg.GroupQuarantineGroups = map[int64]int64{}
	}
	cfg.BenchmarkTypes = EffectiveIQBenchmarkTypes(cfg)
	cfg.BenchmarkType = cfg.BenchmarkTypes[0]
	cfg.BuiltinPrompt = IQDetectionPromptForBenchmark(cfg.BenchmarkType)
	cfg.BuiltinPrompts = BuiltinIQDetectionPrompts()
	applyIQConfigFullView(cfg)
	return cfg, nil
}

// applyIQConfigFullView 填充 GET 所需的完整视图：每个分组三个题型的 Setting 与三项推理强度。
func applyIQConfigFullView(cfg *IQDetectionConfig) {
	if cfg == nil {
		return
	}
	cfg.GroupBenchmarkSettings = EffectiveIQGroupBenchmarkSettings(cfg)
	cfg.BenchmarkEfforts = EffectiveIQBenchmarkEfforts(cfg)
	if cfg.GroupBenchmarkLastScheduledAt == nil {
		cfg.GroupBenchmarkLastScheduledAt = map[string]time.Time{}
	}
}

// UpdateConfig 校验并持久化配置（带乐观锁 version 校验 + 目标分组平台合法性校验与分组模型/题型归一化）。
func (s *IQDetectionService) UpdateConfig(
	ctx context.Context,
	input IQDetectionConfig,
	expectedVersion int64,
	actorUserID int64,
) (*IQDetectionConfig, error) {
	if expectedVersion <= 0 {
		return nil, fmt.Errorf("%w: version must be positive", ErrIQDetectionInvalidConfig)
	}
	normalized, err := NormalizeAndValidateIQDetectionConfig(input)
	if err != nil {
		return nil, err
	}
	if err := s.validateIQQuarantineGroups(ctx, &normalized); err != nil {
		return nil, err
	}

	// 仅保留已选分组的模型与题型映射，清理取消勾选分组的残留配置。
	prunedModels := make(map[int64]string, len(normalized.GroupIDs))
	prunedBenchmarks := make(map[int64][]string, len(normalized.GroupIDs))
	if s.groupRepo != nil && len(normalized.GroupIDs) > 0 {
		for _, gid := range normalized.GroupIDs {
			group, getErr := s.groupRepo.GetByIDLite(ctx, gid)
			if getErr != nil || group == nil {
				return nil, fmt.Errorf("%w: group %d does not exist", ErrIQDetectionInvalidConfig, gid)
			}
			if !IsIQDetectionSupportedPlatform(group.Platform) {
				return nil, fmt.Errorf("%w: group %q (%d) platform is %s, composite and typesafe groups are not supported", ErrIQDetectionInvalidConfig, group.Name, gid, group.Platform)
			}
			if group.IsPool() {
				if normalized.GroupUserVisible == nil {
					normalized.GroupUserVisible = make(map[int64]bool)
				}
				normalized.GroupUserVisible[gid] = false
			}
			prunedModels[gid] = ResolveIQDetectionGroupModel(&normalized, gid, group.Platform, "")
			prunedBenchmarks[gid] = ResolveIQDetectionGroupBenchmarks(&normalized, gid)
		}
	} else {
		for _, gid := range normalized.GroupIDs {
			if m := strings.TrimSpace(normalized.GroupModels[gid]); m != "" {
				prunedModels[gid] = m
			}
			prunedBenchmarks[gid] = ResolveIQDetectionGroupBenchmarks(&normalized, gid)
		}
	}
	normalized.GroupModels = prunedModels
	normalized.GroupBenchmarks = prunedBenchmarks
	if len(normalized.GroupIDs) > 0 {
		normalized.BenchmarkTypes = UnionIQGroupBenchmarks(&normalized)
		normalized.BenchmarkType = normalized.BenchmarkTypes[0]
		normalized.BuiltinPrompt = IQDetectionPromptForBenchmark(normalized.BenchmarkType)
	}

	if actorUserID > 0 {
		normalized.UpdatedBy = &actorUserID
	}
	updated, err := s.repo.UpdateConfig(ctx, normalized, expectedVersion)
	if err != nil {
		return nil, err
	}
	if updated.GroupIDs == nil {
		updated.GroupIDs = []int64{}
	}
	if updated.GroupModels == nil {
		updated.GroupModels = map[int64]string{}
	}
	if updated.GroupBenchmarks == nil {
		updated.GroupBenchmarks = map[int64][]string{}
	}
	if updated.GroupIntervals == nil {
		updated.GroupIntervals = map[int64]int{}
	}
	if updated.GroupFingerprintModes == nil {
		updated.GroupFingerprintModes = map[int64]string{}
	}
	updated.BenchmarkTypes = EffectiveIQBenchmarkTypes(updated)
	updated.BenchmarkType = updated.BenchmarkTypes[0]
	updated.BuiltinPrompt = IQDetectionPromptForBenchmark(updated.BenchmarkType)
	updated.BuiltinPrompts = BuiltinIQDetectionPrompts()
	applyIQConfigFullView(updated)
	return updated, nil
}

func verdictSeverityRank(verdict string) int {
	switch verdict {
	case IQVerdictError:
		return 4
	case IQVerdictDegraded:
		return 3
	case IQVerdictWarning:
		return 2
	case IQVerdictNormal:
		return 1
	default:
		return 4
	}
}

// GetOverview 返回管理端概览页所需的完整状态卡片与分组快照（包含每个分组各题型的最新记录）。
func (s *IQDetectionService) GetOverview(ctx context.Context) (*IQDetectionOverview, error) {
	cfg, err := s.GetConfig(ctx)
	if err != nil {
		return nil, err
	}

	// 先记录正在执行的任务，避免查询历史期间刚完成的任务被显示成“已完成、旧结果”。
	inFlight := make(map[int64][]string, len(cfg.GroupIDs))
	for _, gid := range cfg.GroupIDs {
		inFlight[gid] = s.groupInFlightBenchmarks(gid)
	}
	latestByBench, err := s.repo.GetLatestRunsByGroupAndBenchmark(ctx, cfg.GroupIDs)
	if err != nil {
		return nil, err
	}
	latestByModel, err := s.repo.GetLatestRunsByGroupBenchmarkModel(ctx, cfg.GroupIDs)
	if err != nil {
		return nil, err
	}

	groups := make([]IQDetectionGroupStatus, 0, len(cfg.GroupIDs))
	summary := IQDetectionOverviewSummary{
		ConfiguredCount: len(cfg.GroupIDs),
	}
	summary.QuarantinedCount, err = s.repo.CountQuarantinedAccounts(ctx)
	if err != nil {
		return nil, err
	}

	for _, gid := range cfg.GroupIDs {
		benchMap := latestByBench[gid]
		if benchMap == nil {
			benchMap = map[string]*IQDetectionRun{}
		}
		for k, r := range benchMap {
			if r != nil {
				r.BenchmarkType = NormalizeIQBenchmarkType(r.BenchmarkType)
				benchMap[k] = r
			}
		}

		groupBenchmarks := ResolveIQDetectionGroupBenchmarks(cfg, gid)

		// 选取该分组已启用题型中最近完成的一条作为 LatestRun（若启用题型均未跑过则回退该组整体最近一条）
		var primaryRun *IQDetectionRun
		for _, bt := range groupBenchmarks {
			if candidate := benchMap[bt]; candidate != nil {
				if primaryRun == nil || candidate.CompletedAt.After(primaryRun.CompletedAt) || (candidate.CompletedAt.Equal(primaryRun.CompletedAt) && candidate.ID > primaryRun.ID) {
					primaryRun = candidate
				}
			}
		}
		if primaryRun == nil {
			for _, candidate := range benchMap {
				if candidate != nil {
					if primaryRun == nil || candidate.CompletedAt.After(primaryRun.CompletedAt) || (candidate.CompletedAt.Equal(primaryRun.CompletedAt) && candidate.ID > primaryRun.ID) {
						primaryRun = candidate
					}
				}
			}
		}

		inFlightBenchmarks := inFlight[gid]
		item := IQDetectionGroupStatus{
			GroupID:               gid,
			GroupName:             fmt.Sprintf("#%d", gid),
			Platform:              "",
			ConfiguredModel:       strings.TrimSpace(cfg.GroupModels[gid]),
			ConfiguredBenchmarks:  append([]string(nil), groupBenchmarks...),
			GroupStatus:           "missing",
			InFlight:              len(inFlightBenchmarks) > 0,
			InFlightBenchmarks:    inFlightBenchmarks,
			LatestRun:             primaryRun,
			LatestRunsByBenchmark: benchMap,

			LatestRunsByBenchmarkModel: normalizeIQRunsByBenchmarkModel(latestByModel[gid], gid),
		}
		if primaryRun != nil && item.Platform == "" {
			item.Platform = primaryRun.Platform
		}

		if s.groupRepo != nil {
			if g, getErr := s.groupRepo.GetByIDLite(ctx, gid); getErr == nil && g != nil {
				item.GroupName = g.Name
				item.GroupKind = g.EffectiveKind()
				item.Platform = g.Platform
				item.GroupStatus = g.Status
				item.ConfiguredModel = ResolveIQDetectionGroupModel(cfg, gid, g.Platform, "")
				if s.accountRepo != nil && IsIQDetectionSupportedPlatform(g.Platform) {
					eligible, _ := s.listEligibleGroupAccounts(ctx, g, item.ConfiguredModel)
					item.SchedulableAccountCount = len(eligible)
				}
			}
		}

		// 按该分组当前启用的题型汇总健康状态（双题型同开时取最差结论）
		var worstVerdict string
		for _, bt := range groupBenchmarks {
			if r := benchMap[bt]; r != nil {
				if worstVerdict == "" || verdictSeverityRank(r.Verdict) > verdictSeverityRank(worstVerdict) {
					worstVerdict = r.Verdict
				}
			}
		}
		if worstVerdict == "" && primaryRun != nil {
			worstVerdict = primaryRun.Verdict
		}

		if worstVerdict == "" {
			summary.UntestedCount++
		} else {
			summary.TestedCount++
			switch worstVerdict {
			case IQVerdictNormal:
				summary.NormalCount++
			case IQVerdictWarning:
				summary.WarningCount++
			case IQVerdictDegraded:
				summary.DegradedCount++
			default:
				summary.ErrorCount++
			}
		}

		groups = append(groups, item)
	}

	return &IQDetectionOverview{
		Config:  cfg,
		Summary: summary,
		Groups:  groups,
	}, nil
}

// ListRuns 分页查询历史检测记录。
func (s *IQDetectionService) ListRuns(ctx context.Context, filter IQDetectionRunFilter) ([]IQDetectionRun, int64, error) {
	if filter.Page <= 0 {
		filter.Page = 1
	}
	if filter.PageSize <= 0 {
		filter.PageSize = 20
	}
	if filter.PageSize > 100 {
		filter.PageSize = 100
	}
	filter.Verdict = strings.ToLower(strings.TrimSpace(filter.Verdict))
	switch filter.Verdict {
	case "", IQVerdictNormal, IQVerdictWarning, IQVerdictDegraded, IQVerdictError:
	default:
		return nil, 0, fmt.Errorf("%w: invalid verdict filter %q", ErrIQDetectionInvalidConfig, filter.Verdict)
	}
	filter.BenchmarkType = strings.ToLower(strings.TrimSpace(filter.BenchmarkType))
	if filter.BenchmarkType != "" && !IsValidIQBenchmarkType(filter.BenchmarkType) {
		return nil, 0, fmt.Errorf("%w: invalid benchmark_type filter %q", ErrIQDetectionInvalidConfig, filter.BenchmarkType)
	}
	filter.Model = strings.TrimSpace(filter.Model)
	if len(filter.Model) > 128 {
		return nil, 0, fmt.Errorf("%w: model filter exceeds 128 characters", ErrIQDetectionInvalidConfig)
	}

	items, total, err := s.repo.ListRuns(ctx, filter)
	if err != nil {
		return nil, 0, err
	}
	if items == nil {
		items = []IQDetectionRun{}
	}
	for i := range items {
		items[i].BenchmarkType = NormalizeIQBenchmarkType(items[i].BenchmarkType)
	}
	return items, total, nil
}

type preparedManualIQBatch struct {
	cfg                *IQDetectionConfig
	targetGroupIDs     []int64
	overrideBenchmarks []string
	overrideModels     []string
	effort             string
	testsPerGroup      int
	runMode            string
	accountIDs         []int64
}

func (s *IQDetectionService) prepareManualRun(ctx context.Context, input IQDetectionRunNowInput) (*preparedManualIQBatch, error) {
	cfg, err := s.GetConfig(ctx)
	if err != nil {
		return nil, err
	}

	for _, id := range input.GroupIDs {
		if id <= 0 {
			return nil, fmt.Errorf("%w: group_ids must be positive", ErrIQDetectionInvalidConfig)
		}
	}
	targetGroupIDs := deduplicatePositiveInt64s(input.GroupIDs)
	if len(targetGroupIDs) == 0 {
		targetGroupIDs = cfg.GroupIDs
	}
	if len(targetGroupIDs) == 0 {
		return nil, ErrIQDetectionNoGroups
	}

	var overrideBenchmarks []string
	switch {
	case len(input.BenchmarkTypes) > 0:
		validated, valErr := NormalizeAndValidateIQBenchmarkTypes(input.BenchmarkTypes, "")
		if valErr != nil {
			return nil, valErr
		}
		overrideBenchmarks = validated
	case strings.TrimSpace(input.BenchmarkType) != "":
		single := strings.ToLower(strings.TrimSpace(input.BenchmarkType))
		if !IsValidIQBenchmarkType(single) {
			return nil, fmt.Errorf("%w: benchmark_type must be one of candy_logic, pelican_svg, dubias_fingerprint", ErrIQDetectionInvalidConfig)
		}
		overrideBenchmarks = []string{single}
	}

	overrideModels := normalizeIQDetectionModelOverrides(input.Model, input.Models)
	if len(overrideModels) > 20 {
		return nil, fmt.Errorf("%w: models cannot contain more than 20 entries", ErrIQDetectionInvalidConfig)
	}
	for _, model := range overrideModels {
		if len(model) > 128 {
			return nil, fmt.Errorf("%w: model exceeds 128 characters", ErrIQDetectionInvalidConfig)
		}
	}

	effort := strings.ToLower(strings.TrimSpace(input.ReasoningEffort))
	if effort != "" && !isValidIQDetectionEffort(effort) {
		return nil, fmt.Errorf("%w: reasoning_effort must be one of low, medium, high, xhigh, max", ErrIQDetectionInvalidConfig)
	}

	// 0 表示使用各题型 Setting.tests_per_group（缺省全局 tests_per_group）。
	testsPerGroup := input.TestsPerGroup
	if testsPerGroup != 0 && (testsPerGroup < 1 || testsPerGroup > IQDetectionMaxTestsPerGroup) {
		return nil, fmt.Errorf("%w: tests_per_group must be between 1 and %d", ErrIQDetectionInvalidConfig, IQDetectionMaxTestsPerGroup)
	}
	runMode := strings.ToLower(strings.TrimSpace(input.RunMode))
	if runMode != "" && runMode != iqGroupSample && runMode != iqAccountPatrol {
		return nil, fmt.Errorf("%w: run_mode must be group_sample or account_patrol", ErrIQDetectionInvalidConfig)
	}
	for _, id := range input.AccountIDs {
		if id <= 0 {
			return nil, fmt.Errorf("%w: account_ids must be positive", ErrIQDetectionInvalidConfig)
		}
	}
	if len(input.AccountIDs) > 0 {
		for _, gid := range targetGroupIDs {
			benchmarks := overrideBenchmarks
			if len(benchmarks) == 0 {
				benchmarks = ResolveIQDetectionGroupBenchmarks(cfg, gid)
			}
			if fingerprintRunMode(cfg, gid, runMode) != iqAccountPatrol || len(benchmarks) != 1 || benchmarks[0] != IQBenchmarkDubiasFingerprint {
				return nil, fmt.Errorf("%w: account_ids requires a Dubias account patrol", ErrIQDetectionInvalidConfig)
			}
		}
	}
	accountIDs := deduplicatePositiveInt64s(input.AccountIDs)

	return &preparedManualIQBatch{
		cfg:                cfg,
		targetGroupIDs:     targetGroupIDs,
		overrideBenchmarks: overrideBenchmarks,
		overrideModels:     overrideModels,
		effort:             effort,
		testsPerGroup:      testsPerGroup,
		runMode:            runMode,
		accountIDs:         accountIDs,
	}, nil
}

func normalizeIQDetectionModelOverrides(single string, models []string) []string {
	result := make([]string, 0, len(models)+1)
	seen := make(map[string]struct{}, len(models)+1)
	appendModel := func(model string) {
		model = strings.TrimSpace(model)
		if model == "" {
			return
		}
		if _, exists := seen[model]; exists {
			return
		}
		seen[model] = struct{}{}
		result = append(result, model)
	}

	appendModel(single)
	for _, model := range models {
		appendModel(model)
	}
	return result
}

// RunNow 同步触发指定或全部已配置分组的智商抽检并等待完成（供内部调用及确定性单元测试使用）。
func (s *IQDetectionService) RunNow(ctx context.Context, input IQDetectionRunNowInput) (*IQDetectionRunBatchResult, error) {
	prep, err := s.prepareManualRun(ctx, input)
	if err != nil {
		return nil, err
	}

	// 与前端 HTTP 连接断开解耦，防止长耗时的鹈鹕 SVG 抽检因浏览器刷新或代理超时被中途取消
	batchCtx, cancel := context.WithTimeout(context.WithoutCancel(ctx), IQDetectionBatchExecutionTimeout)
	defer cancel()

	return s.executeGroupBatch(batchCtx, prep.cfg, prep.targetGroupIDs, prep.overrideBenchmarks, prep.runOptions(IQDetectionTriggerManual))
}

func (p *preparedManualIQBatch) runOptions(triggerType string) iqRunOptions {
	return iqRunOptions{
		overrideModels: p.overrideModels,
		effort:         p.effort,
		testsPerGroup:  p.testsPerGroup,
		triggerType:    triggerType,
		runMode:        p.runMode,
		accountIDs:     p.accountIDs,
	}
}

// StartManualRun 同步完成配置校验与分组 in_flight 原子抢占后立即返回，将耗时上游探测放到后台协程执行，
// 从根源避免 Cloudflare（100s Error 524）及各类反向代理网关超时。
func (s *IQDetectionService) StartManualRun(ctx context.Context, input IQDetectionRunNowInput) (*IQDetectionRunBatchResult, error) {
	prep, err := s.prepareManualRun(ctx, input)
	if err != nil {
		return nil, err
	}

	claimedTasks, executedGroups, skippedIDs := s.claimBatchTasks(prep.cfg, prep.targetGroupIDs, prep.overrideBenchmarks)
	if len(claimedTasks) == 0 {
		return &IQDetectionRunBatchResult{
			RequestedGroups:       len(prep.targetGroupIDs),
			ExecutedGroups:        0,
			Async:                 true,
			SkippedInFlightGroups: skippedIDs,
			Runs:                  []IQDetectionRun{},
		}, nil
	}

	parentCtx, ok := s.acquireBackgroundSlot()
	if !ok {
		for _, tk := range claimedTasks {
			s.releaseInFlight(tk)
		}
		return nil, context.Canceled
	}

	go func() {
		defer s.releaseBackgroundSlot()
		batchCtx, cancel := context.WithTimeout(parentCtx, IQDetectionBatchExecutionTimeout)
		defer cancel()
		_ = s.runClaimedTasks(batchCtx, prep.cfg, claimedTasks, prep.runOptions(IQDetectionTriggerManual))
	}()

	return &IQDetectionRunBatchResult{
		RequestedGroups:       len(prep.targetGroupIDs),
		ExecutedGroups:        executedGroups,
		Async:                 true,
		SkippedInFlightGroups: skippedIDs,
		Runs:                  []IQDetectionRun{},
	}, nil
}

// WaitBackground 等待当前所有后台异步手动抽检协程执行完毕（用于优雅停机与单元测试确定性同步）。
func (s *IQDetectionService) WaitBackground(ctx context.Context) error {
	if s == nil {
		return nil
	}
	s.bgMu.Lock()
	if s.activeBgBatches == 0 || s.bgIdleCh == nil {
		s.bgMu.Unlock()
		return nil
	}
	ch := s.bgIdleCh
	s.bgMu.Unlock()

	select {
	case <-ch:
		return nil
	case <-ctx.Done():
		return ctx.Err()
	}
}

// Shutdown 取消仍在运行中的后台异步手动抽检协程并等待其在超时时间内收敛退出。
func (s *IQDetectionService) Shutdown(timeout time.Duration) {
	if s == nil {
		return
	}
	s.bgMu.Lock()
	if s.shutdownCtx == nil {
		s.shutdownCtx, s.shutdownCancel = context.WithCancel(context.Background())
	}
	cancel := s.shutdownCancel
	s.bgMu.Unlock()

	if cancel != nil {
		cancel()
	}
	if timeout <= 0 {
		timeout = 3 * time.Second
	}
	waitCtx, waitCancel := context.WithTimeout(context.Background(), timeout)
	defer waitCancel()
	if err := s.WaitBackground(waitCtx); err != nil {
		logger.LegacyPrintf("service.iq_detection", "[IQDetectionService] background manual runs shutdown timed out: %v", err)
	}
}

func (s *IQDetectionService) acquireBackgroundSlot() (context.Context, bool) {
	s.bgMu.Lock()
	defer s.bgMu.Unlock()
	if s.shutdownCtx == nil {
		s.shutdownCtx, s.shutdownCancel = context.WithCancel(context.Background())
	}
	if s.shutdownCtx.Err() != nil {
		return nil, false
	}
	if s.activeBgBatches == 0 {
		s.bgIdleCh = make(chan struct{})
	}
	s.activeBgBatches++
	return s.shutdownCtx, true
}

func (s *IQDetectionService) releaseBackgroundSlot() {
	s.bgMu.Lock()
	defer s.bgMu.Unlock()
	if s.activeBgBatches > 0 {
		s.activeBgBatches--
	}
	if s.activeBgBatches == 0 && s.bgIdleCh != nil {
		close(s.bgIdleCh)
		s.bgIdleCh = nil
	}
}

// RunScheduledPatrol 由后台定时巡检调用：在事务内抢占本轮到期的 (分组, 题型) 后并发执行，
// 每个任务按其 Setting 的模型列表 / 题型推理强度 / 轮数 / 指纹模式依次探测。
func (s *IQDetectionService) RunScheduledPatrol(ctx context.Context, now time.Time) (*IQDetectionRunBatchResult, bool, error) {
	cfg, tasks, err := s.repo.ClaimScheduledTasks(ctx, now)
	if err != nil || cfg == nil || len(tasks) == 0 {
		return nil, false, err
	}

	groupSet := make(map[int64]struct{}, len(tasks))
	claimedGroups := make(map[int64]struct{}, len(tasks))
	claimedTasks := make([]iqInFlightKey, 0, len(tasks))
	for _, task := range tasks {
		groupSet[task.GroupID] = struct{}{}
		key := iqInFlightKey{groupID: task.GroupID, benchmarkType: NormalizeIQBenchmarkType(task.BenchmarkType)}
		if s.tryAcquireInFlight(key) {
			claimedTasks = append(claimedTasks, key)
			claimedGroups[task.GroupID] = struct{}{}
		}
	}
	skipped := make([]int64, 0)
	for _, task := range tasks {
		if _, ok := claimedGroups[task.GroupID]; !ok && !containsInt64(skipped, task.GroupID) {
			skipped = append(skipped, task.GroupID)
		}
	}
	results := []IQDetectionRun{}
	if len(claimedTasks) > 0 {
		results = s.runClaimedTasks(ctx, cfg, claimedTasks, iqRunOptions{triggerType: IQDetectionTriggerScheduled})
	}
	return &IQDetectionRunBatchResult{
		RequestedGroups:       len(groupSet),
		ExecutedGroups:        len(claimedGroups),
		SkippedInFlightGroups: skipped,
		Runs:                  results,
	}, true, nil
}

func (s *IQDetectionService) claimBatchTasks(
	cfg *IQDetectionConfig,
	groupIDs []int64,
	overrideBenchmarks []string,
) (claimedTasks []iqInFlightKey, executedGroups int, skippedIDs []int64) {
	claimedTasks = make([]iqInFlightKey, 0, len(groupIDs)*2)
	executedGroupSet := make(map[int64]struct{}, len(groupIDs))
	skippedIDs = make([]int64, 0)

	for _, gid := range groupIDs {
		groupBenchmarks := overrideBenchmarks
		if len(groupBenchmarks) == 0 {
			groupBenchmarks = ResolveIQDetectionGroupBenchmarks(cfg, gid)
		}
		if len(groupBenchmarks) == 0 {
			groupBenchmarks = []string{IQBenchmarkCandyLogic}
		}

		groupClaimed := false
		for _, bt := range groupBenchmarks {
			normBT := NormalizeIQBenchmarkType(bt)
			key := iqInFlightKey{groupID: gid, benchmarkType: normBT}
			if s.tryAcquireInFlight(key) {
				claimedTasks = append(claimedTasks, key)
				groupClaimed = true
			}
		}
		if groupClaimed {
			executedGroupSet[gid] = struct{}{}
		} else {
			skippedIDs = append(skippedIDs, gid)
		}
	}

	return claimedTasks, len(executedGroupSet), skippedIDs
}

// iqRunOptions 一批任务的覆写参数；空值表示使用各 (分组, 题型) Setting 与题型推理强度。
type iqRunOptions struct {
	overrideModels []string
	effort         string
	testsPerGroup  int
	triggerType    string
	runMode        string
	accountIDs     []int64
}

func (s *IQDetectionService) runClaimedTasks(
	ctx context.Context,
	cfg *IQDetectionConfig,
	claimedTasks []iqInFlightKey,
	opts iqRunOptions,
) []IQDetectionRun {
	resultsByTask := make([][]IQDetectionRun, len(claimedTasks))
	var eg errgroup.Group
	eg.SetLimit(IQDetectionMaxConcurrentGroups)

	for idx, taskKey := range claimedTasks {
		i, tk := idx, taskKey
		eg.Go(func() error {
			defer s.releaseInFlight(tk)
			defer func() {
				if r := recover(); r != nil {
					logger.LegacyPrintf("service.iq_detection", "[IQDetectionService] panic probing group=%d benchmark=%s: %v", tk.groupID, tk.benchmarkType, r)
				}
			}()
			setting := ResolveIQGroupBenchmarkSetting(cfg, tk.groupID, tk.benchmarkType)
			models := opts.overrideModels
			if len(models) == 0 {
				models = setting.Models
			}
			if len(models) == 0 {
				models = []string{""}
			}
			effort := ResolveIQBenchmarkEffort(cfg, tk.benchmarkType, opts.effort)
			tests := opts.testsPerGroup
			if tests <= 0 {
				tests = setting.TestsPerGroup
			}
			if tests <= 0 {
				tests = iqGlobalTestsPerGroup(cfg)
			}
			runMode := opts.runMode
			if runMode == "" && tk.benchmarkType == IQBenchmarkDubiasFingerprint {
				runMode = setting.RunMode
			}
			taskResults := make([]IQDetectionRun, 0, len(models))
			for _, overrideModel := range models {
				effectiveRounds := EffectiveTestsPerGroupForBenchmark(tk.benchmarkType, tests)
				run := s.probeSingleGroup(ctx, cfg, tk.groupID, tk.benchmarkType, overrideModel, effort, effectiveRounds, opts.triggerType, runMode, opts.accountIDs)
				if run.Skipped {
					logger.LegacyPrintf("service.iq_detection", "skip run group=%d benchmark=%s model=%s: %s", tk.groupID, tk.benchmarkType, run.RequestedModel, run.ErrorMessage)
					continue
				}
				if s.repo != nil && (!s.isShuttingDown() || len(run.QuarantineLogIDs) > 0) {
					persistCtx, persistCancel := context.WithTimeout(context.WithoutCancel(ctx), 10*time.Second)
					if createErr := s.repo.CreateRun(persistCtx, &run); createErr == nil {
						_ = s.repo.PruneGroupRuns(persistCtx, tk.groupID, IQDetectionMaxRetentionPerGroup)
					} else {
						logger.LegacyPrintf("service.iq_detection", "save run group=%d benchmark=%s model=%s: %v", tk.groupID, tk.benchmarkType, run.RequestedModel, createErr)
					}
					persistCancel()
				}
				taskResults = append(taskResults, run)
			}
			resultsByTask[i] = taskResults
			return nil
		})
	}

	_ = eg.Wait()
	results := make([]IQDetectionRun, 0)
	for _, taskResults := range resultsByTask {
		results = append(results, taskResults...)
	}
	return results
}

func (s *IQDetectionService) isShuttingDown() bool {
	s.bgMu.Lock()
	defer s.bgMu.Unlock()
	return s.shutdownCtx != nil && s.shutdownCtx.Err() != nil
}

func (s *IQDetectionService) executeGroupBatch(
	ctx context.Context,
	cfg *IQDetectionConfig,
	groupIDs []int64,
	overrideBenchmarks []string,
	opts iqRunOptions,
) (*IQDetectionRunBatchResult, error) {
	claimedTasks, executedGroups, skippedIDs := s.claimBatchTasks(cfg, groupIDs, overrideBenchmarks)
	if len(claimedTasks) == 0 {
		return &IQDetectionRunBatchResult{
			RequestedGroups:       len(groupIDs),
			ExecutedGroups:        0,
			SkippedInFlightGroups: skippedIDs,
			Runs:                  []IQDetectionRun{},
		}, nil
	}

	results := s.runClaimedTasks(ctx, cfg, claimedTasks, opts)

	return &IQDetectionRunBatchResult{
		RequestedGroups:       len(groupIDs),
		ExecutedGroups:        executedGroups,
		SkippedInFlightGroups: skippedIDs,
		Runs:                  results,
	}, nil
}

func (s *IQDetectionService) probeSingleGroup(
	ctx context.Context,
	cfg *IQDetectionConfig,
	groupID int64,
	benchmarkType string,
	overrideModel string,
	effort string,
	testsPerGroup int,
	triggerType string,
	runMode string,
	accountIDs []int64,
) IQDetectionRun {
	benchmarkType = NormalizeIQBenchmarkType(benchmarkType)
	testsPerGroup = EffectiveTestsPerGroupForBenchmark(benchmarkType, testsPerGroup)
	prompt := IQDetectionPromptForBenchmark(benchmarkType)

	startedAt := time.Now()
	run := IQDetectionRun{
		GroupID:         groupID,
		GroupName:       fmt.Sprintf("#%d", groupID),
		Platform:        "",
		TriggerType:     triggerType,
		BenchmarkType:   benchmarkType,
		RequestedModel:  strings.TrimSpace(overrideModel),
		ReasoningEffort: effort,
		TestsCount:      testsPerGroup,
		Verdict:         IQVerdictError,
		Samples:         []IQDetectionSample{},
		StartedAt:       startedAt,
	}

	if benchmarkType == IQBenchmarkDubiasFingerprint {
		run.RunMode = fingerprintRunMode(cfg, groupID, runMode)
		run.TestsCount = 0
	}
	if s.groupRepo == nil {
		run.ErrorMessage = "group repository unavailable"
		run.CompletedAt = time.Now()
		run.CreatedAt = run.CompletedAt
		return run
	}

	group, err := s.groupRepo.GetByIDLite(ctx, groupID)
	if err != nil || group == nil {
		run.ErrorMessage = fmt.Sprintf("分组 #%d 不存在或已被删除", groupID)
		run.CompletedAt = time.Now()
		run.CreatedAt = run.CompletedAt
		return run
	}
	run.GroupName = group.Name
	run.Platform = group.Platform

	if !IsIQDetectionSupportedPlatform(group.Platform) {
		run.ErrorMessage = fmt.Sprintf("分组 %q 平台为 %s，暂不支持组合分组或非生成式平台智商检测", group.Name, group.Platform)
		run.CompletedAt = time.Now()
		run.CreatedAt = run.CompletedAt
		return run
	}

	model := ResolveIQDetectionGroupModel(cfg, group.ID, group.Platform, overrideModel)
	run.RequestedModel = model

	if !group.IsActive() {
		run.ErrorMessage = fmt.Sprintf("分组 %q 当前未启用（status=%s）", group.Name, group.Status)
		run.CompletedAt = time.Now()
		run.CreatedAt = run.CompletedAt
		return run
	}

	eligible, modelBlocked, err := s.listEligibleGroupAccountsDetailed(ctx, group, model)
	if err != nil {
		run.ErrorMessage = fmt.Sprintf("查询分组可调度账号失败: %v", err)
		run.CompletedAt = time.Now()
		run.CreatedAt = run.CompletedAt
		return run
	}
	if len(eligible) == 0 {
		run.ErrorMessage = fmt.Sprintf("分组 %q 下暂无支持模型 %s 的可调度账号", group.Name, model)
		// 全部候选账号都处于该模型的模型级冷却（404 / plan-gated 等）时不写 run。
		run.Skipped = modelBlocked > 0
		run.CompletedAt = time.Now()
		run.CreatedAt = run.CompletedAt
		return run
	}

	if s.prober == nil && benchmarkType != IQBenchmarkDubiasFingerprint {
		run.ErrorMessage = "iq detection prober unavailable"
		run.CompletedAt = time.Now()
		run.CreatedAt = run.CompletedAt
		return run
	}
	if benchmarkType == IQBenchmarkDubiasFingerprint {
		return s.probeDubiasGroup(ctx, cfg, group, eligible, run, accountIDs)
	}

	samples := make([]IQDetectionSample, 0, testsPerGroup)
	var (
		gradedCount        int
		correctCount       int
		totalScore         int
		totalInputTokens   int
		totalOutputTokens  int
		totalReasonTokens  int
		totalLatencyMs     int
		totalTPS           float64
		firstResponseModel string
		firstAnswerPreview string
		firstErrorMsg      string
	)

	probeTimeout := IQDetectionSingleProbeTimeout
	if benchmarkType == IQBenchmarkPelicanSVG {
		probeTimeout = IQDetectionPelicanSingleProbeTimeout
	}

	ctx = withOpenAIQuotaAutoPauseSettings(ctx, s.settings.GetOpenAIQuotaAutoPauseSettings(ctx))
	thresholds := s.settings.GetAccountSchedulingThresholds(ctx)
	next := 0
	var modelUnavailable, otherDrops int
	for len(samples) < testsPerGroup && len(eligible) > 0 {
		if ctx.Err() != nil {
			break
		}
		next %= len(eligible)
		account := eligible[next]
		if cfg.AutoQuarantineEnabled {
			// 多题型或多分组可能同时抽到同一账号。上一个样本执行期间，账号可能已被移出。
			current, err := s.accountRepo.GetByID(ctx, account.ID)
			if err != nil {
				run.ErrorMessage = fmt.Sprintf("复核抽检账号 #%d 失败: %v", account.ID, err)
				break
			}
			if current == nil || current.Platform != group.Platform || !s.accountBelongsToEffectiveIQGroup(ctx, current, groupID) ||
				!IQDetectionAccountAvailable(ctx, current, group, thresholds) {
				eligible = append(eligible[:next], eligible[next+1:]...)
				otherDrops++
				continue
			}
			account = *current
		}
		sampleStart := time.Now()
		probeCtx, cancel := context.WithTimeout(ctx, probeTimeout)
		probeRes, probeErr := s.prober.ProbeAccount(probeCtx, &account, model, effort, prompt)
		cancel()
		if isIQProbeModelUnavailable(probeErr) {
			// 模型在该账号上不可用：丢弃样本、不计分母、不触发隔离，换下一个候选账号。
			modelUnavailable++
			eligible = append(eligible[:next], eligible[next+1:]...)
			continue
		}
		latencyMs := int(time.Since(sampleStart).Milliseconds())
		if latencyMs < 1 {
			latencyMs = 1
		}

		sample := IQDetectionSample{
			RunIndex:    len(samples) + 1,
			AccountID:   account.ID,
			AccountName: account.Name,
			AccountType: account.Type,
			LatencyMs:   latencyMs,
		}

		var rawAnswer string
		if probeRes != nil {
			rawAnswer = strings.TrimSpace(strings.ReplaceAll(probeRes.AnswerText, "\x00", ""))
		}
		if probeErr == nil && rawAnswer == "" {
			probeErr = errors.New("上游未返回可评分的回答")
		}
		if probeErr != nil {
			sample.ErrorMessage = strings.ReplaceAll(probeErr.Error(), "\x00", "")
			if firstErrorMsg == "" {
				firstErrorMsg = sample.ErrorMessage
			}
		} else {
			sample.Graded = true
			sample.Protocol = probeRes.Protocol
			sample.InputTokens = probeRes.InputTokens
			sample.OutputTokens = probeRes.OutputTokens
			sample.ReasoningTokens = probeRes.ReasoningTokens
			sample.ResponseModel = strings.ReplaceAll(probeRes.ResponseModel, "\x00", "")
			sample.TPS = computeSampleTPS(sample.OutputTokens, sample.ReasoningTokens, sample.LatencyMs)

			if benchmarkType == IQBenchmarkPelicanSVG {
				eval, artifactHTML := EvaluatePelicanSVG(rawAnswer)
				sample.Score = eval.Score
				sample.PelicanEval = &eval
				sample.ArtifactHTML = artifactHTML
				sample.OK = eval.Score >= IQPelicanPassScore && eval.HasSVG && eval.HasAnimation && eval.OfflineCompliant
				if artifactHTML != "" {
					// 避免在 AnswerText 与 ArtifactHTML 中重复保存几十 KB 的 HTML 源码
					sample.AnswerText = formatPelicanAnswerSummary(eval)
				} else {
					sample.AnswerText = truncateRunes(rawAnswer, 2000)
				}
				totalScore += eval.Score
				if firstAnswerPreview == "" {
					firstAnswerPreview = formatPelicanAnswerSummary(eval)
				}
			} else {
				sample.AnswerText = rawAnswer
				sample.OK = MatchStandaloneNumber(sample.AnswerText, IQDetectionCandyExpectedAnswer)
				if sample.OK {
					sample.Score = 100
					totalScore += 100
				}
				if firstAnswerPreview == "" && sample.AnswerText != "" {
					firstAnswerPreview = truncateRunes(sample.AnswerText, IQDetectionMaxAnswerPreviewRune)
				}
			}

			gradedCount++
			if sample.OK {
				correctCount++
			}
			totalInputTokens += sample.InputTokens
			totalOutputTokens += sample.OutputTokens
			totalReasonTokens += sample.ReasoningTokens
			totalLatencyMs += sample.LatencyMs
			totalTPS += sample.TPS

			if firstResponseModel == "" && sample.ResponseModel != "" {
				firstResponseModel = sample.ResponseModel
			}
		}

		samples = append(samples, sample)
		if s.quarantineIQSample(ctx, cfg, &run, sample, probeErr) {
			// 保留下一位候选的位置，避免小池多轮抽检重复使用刚刚停调的账号。
			eligible = append(eligible[:next], eligible[next+1:]...)
		} else {
			next++
		}
	}

	run.TestsCount = len(samples)
	run.Samples = samples
	if len(samples) == 0 && modelUnavailable > 0 && otherDrops == 0 && run.ErrorMessage == "" && ctx.Err() == nil {
		run.Skipped = true
		run.ErrorMessage = fmt.Sprintf("模型 %s 在全部 %d 个候选账号上不可用", model, modelUnavailable)
		run.CompletedAt = time.Now()
		run.CreatedAt = run.CompletedAt
		return run
	}
	run.GradedCount = gradedCount
	run.CorrectCount = correctCount
	run.ResponseModel = firstResponseModel
	run.AnswerPreview = firstAnswerPreview

	if gradedCount > 0 {
		run.AvgScore = math.Round((float64(totalScore)/float64(gradedCount))*10) / 10
		run.AvgInputTokens = int(math.Round(float64(totalInputTokens) / float64(gradedCount)))
		run.AvgOutputTokens = int(math.Round(float64(totalOutputTokens) / float64(gradedCount)))
		run.AvgReasoningTokens = int(math.Round(float64(totalReasonTokens) / float64(gradedCount)))
		run.AvgLatencyMs = int(math.Round(float64(totalLatencyMs) / float64(gradedCount)))
		run.AvgTPS = math.Round((totalTPS/float64(gradedCount))*10) / 10
	} else {
		if run.ErrorMessage == "" {
			run.ErrorMessage = firstErrorMsg
		}
		if run.ErrorMessage == "" && len(samples) == 0 {
			if modelUnavailable > 0 {
				run.ErrorMessage = fmt.Sprintf("模型 %s 在 %d 个候选账号上不可用，其余候选账号已移组或暂停调度", model, modelUnavailable)
			} else {
				run.ErrorMessage = "候选账号已移组或暂停调度"
			}
		}
	}

	if benchmarkType == IQBenchmarkPelicanSVG {
		run.Verdict = EvaluatePelicanVerdict(gradedCount, correctCount, run.AvgScore)
	} else {
		run.Verdict = EvaluateIQDetectionVerdict(gradedCount, correctCount)
	}

	if run.ErrorMessage == "" && firstErrorMsg != "" && gradedCount < run.TestsCount {
		run.ErrorMessage = fmt.Sprintf("部分样本请求异常（%d/%d 失败）：%s", run.TestsCount-gradedCount, run.TestsCount, firstErrorMsg)
	}

	run.CompletedAt = time.Now()
	run.CreatedAt = run.CompletedAt
	return run
}

func formatPelicanAnswerSummary(eval IQDetectionPelicanEval) string {
	animState := "无动画"
	if eval.HasAnimation {
		animState = fmt.Sprintf("%d 组动画", eval.AnimationDriverCount)
	}
	wheelState := "未检出双轮"
	if eval.WheelPairDetected {
		wheelState = "双轮已检出"
	}
	summary := fmt.Sprintf("结构评分 %d/100 · %d 图元 · %d 曲线 · %s · %s",
		eval.Score, eval.PrimitiveCount, eval.CurveCommandCount, animState, wheelState)
	if !eval.OfflineCompliant {
		summary += " · 含外链"
	}
	return summary
}

// listEligibleGroupAccounts 筛选分组下满足平台、OAuth-only、Privacy 与模型映射约束的可调度账号，
// 同优先级内部随机打散以保证多轮抽检覆盖池内不同账号。
func (s *IQDetectionService) listEligibleGroupAccounts(ctx context.Context, group *Group, model string) ([]Account, error) {
	eligible, _, err := s.listEligibleGroupAccountsDetailed(ctx, group, model)
	return eligible, err
}

// listEligibleGroupAccountsDetailed 同 listEligibleGroupAccounts，额外返回仅因该模型的模型级冷却
// （IsSchedulableForModelWithContext，如 404 / plan-gated）而被排除的账号数。
func (s *IQDetectionService) listEligibleGroupAccountsDetailed(ctx context.Context, group *Group, model string) ([]Account, int, error) {
	if s.accountRepo == nil || group == nil {
		return nil, 0, nil
	}
	accounts, err := s.accountRepo.ListSchedulableByGroupIDAndPlatform(ctx, group.ID, group.Platform)
	if err != nil {
		return nil, 0, err
	}
	trimmedModel := strings.TrimSpace(model)
	ctx = withOpenAIQuotaAutoPauseSettings(ctx, s.settings.GetOpenAIQuotaAutoPauseSettings(ctx))
	thresholds := s.settings.GetAccountSchedulingThresholds(ctx)
	parentCache := make(map[int64]*Account)
	parentLookup := func(parentID int64) *Account {
		if cached, ok := parentCache[parentID]; ok {
			return cached
		}
		if s.accountRepo == nil {
			return nil
		}
		loaded, _ := s.accountRepo.GetByID(ctx, parentID)
		parentCache[parentID] = loaded
		return loaded
	}
	eligible := make([]Account, 0, len(accounts))
	modelBlocked := 0
	for _, acc := range accounts {
		if !IQDetectionAccountAvailable(ctx, &acc, group, thresholds) {
			continue
		}
		if !parentHealthyForShadow(&acc, parentLookup) {
			continue
		}
		if trimmedModel != "" {
			if !iqDetectionAccountSupportsModel(&acc, trimmedModel) {
				continue
			}
			if !acc.IsSchedulableForModelWithContext(ctx, trimmedModel) {
				modelBlocked++
				continue
			}
		}
		eligible = append(eligible, acc)
	}
	if len(eligible) <= 1 {
		return eligible, modelBlocked, nil
	}

	// 先整体洗牌，再按 Priority 稳定升序排列：高优先级优先，同优先级均匀随机抽样。
	rand.Shuffle(len(eligible), func(i, j int) {
		eligible[i], eligible[j] = eligible[j], eligible[i]
	})
	sort.SliceStable(eligible, func(i, j int) bool {
		return eligible[i].Priority < eligible[j].Priority
	})
	return eligible, modelBlocked, nil
}

func iqDetectionAccountSupportsModel(account *Account, model string) bool {
	if account == nil || !account.IsModelSupported(model) {
		return false
	}
	if account.IsBedrock() {
		if _, ok := ResolveBedrockModelID(account, model); !ok {
			return false
		}
	}
	if account.IsOpenCodeGo() && IsOpenCodeUnsupportedModel(account.GetMappedModel(model)) {
		return false
	}
	return true
}

// ListGroupAvailableModels returns the deterministic model catalog that the admin manual-run picker can use.
func (s *IQDetectionService) ListGroupAvailableModels(ctx context.Context, groupID int64) (string, []string, error) {
	if s.groupRepo == nil {
		return "", []string{}, ErrIQDetectionNoGroups
	}
	group, err := s.groupRepo.GetByIDLite(ctx, groupID)
	if err != nil {
		return "", []string{}, err
	}
	if group == nil {
		return "", []string{}, fmt.Errorf("%w: group %d does not exist", ErrIQDetectionInvalidConfig, groupID)
	}

	cfg, err := s.GetConfig(ctx)
	if err != nil {
		return "", []string{}, err
	}
	defaultModel := ResolveIQDetectionGroupModel(cfg, groupID, group.Platform, "")
	if !group.IsActive() || !IsIQDetectionSupportedPlatform(group.Platform) {
		return defaultModel, []string{}, nil
	}

	accounts, err := s.listEligibleGroupAccounts(ctx, group, "")
	if err != nil {
		return "", []string{}, err
	}
	if len(accounts) == 0 && s.accountRepo != nil {
		accounts, err = s.accountRepo.ListSchedulableByGroupIDAndPlatform(ctx, group.ID, group.Platform)
		if err != nil {
			return "", []string{}, err
		}
	}

	explicitDefault := false
	if cfg != nil {
		if strings.TrimSpace(cfg.GroupModels[groupID]) != "" {
			explicitDefault = true
		} else if strings.EqualFold(strings.TrimSpace(group.Platform), PlatformOpenAI) && strings.TrimSpace(cfg.Model) != "" {
			explicitDefault = true
		}
	}

	candidates := make([]string, 0)
	seen := make(map[string]struct{})
	appendCandidate := func(model string) {
		model = strings.TrimSpace(model)
		if model == "" {
			return
		}
		if _, exists := seen[model]; exists {
			return
		}
		seen[model] = struct{}{}
		candidates = append(candidates, model)
	}
	for _, model := range iqDetectionModelCatalog(group.Platform) {
		appendCandidate(model)
	}

	mappedModels := make([]string, 0)
	ollamaModels := make([]string, 0)
	for _, account := range accounts {
		mapping := account.GetModelMapping()
		for model := range mapping {
			mappedModels = append(mappedModels, model)
		}
		if account.IsOllamaCloud() && len(mapping) == 0 {
			ollamaModels = append(ollamaModels, ollamaCloudOutboundModelNames(&account)...)
		}
	}
	sort.Strings(mappedModels)
	for _, model := range mappedModels {
		appendCandidate(model)
	}
	sort.Strings(ollamaModels)
	for _, model := range ollamaModels {
		appendCandidate(model)
	}
	if group.ModelAllowlistEnabled() {
		for _, model := range group.ModelAllowlist.Models {
			if !strings.Contains(model, "*") {
				appendCandidate(model)
			}
		}
	}
	appendCandidate(defaultModel)

	filtered := make([]string, 0, len(candidates))
	for _, model := range candidates {
		keepConfiguredDefault := explicitDefault && strings.EqualFold(model, defaultModel)
		if !keepConfiguredDefault && (strings.Contains(model, "*") || isCodexDedicatedMediaModel(model) || strings.HasPrefix(strings.ToLower(model), "codex-auto-")) {
			continue
		}
		filtered = append(filtered, model)
	}
	if group.ModelAllowlistEnabled() {
		filtered = group.ModelAllowlist.FilterForListing(filtered)
		allowed := filtered[:0]
		for _, model := range filtered {
			if group.ModelAllowlist.Allows(model) {
				allowed = append(allowed, model)
			}
		}
		filtered = allowed
	}
	if len(accounts) > 0 {
		filtered = filterIQDetectionModelsByAccountSupport(accounts, filtered)
		if strings.EqualFold(strings.TrimSpace(group.Platform), PlatformOpenAI) {
			filtered = filterRetiredOpenAIModelIDs(accounts, filtered)
		}
	}

	result := make([]string, 0, len(filtered))
	seenResult := make(map[string]struct{}, len(filtered))
	for _, model := range filtered {
		if _, exists := seenResult[model]; exists {
			continue
		}
		seenResult[model] = struct{}{}
		result = append(result, model)
	}
	for i, model := range result {
		if model != defaultModel {
			continue
		}
		if i > 0 {
			copy(result[1:i+1], result[0:i])
			result[0] = model
		}
		break
	}
	if result == nil {
		result = []string{}
	}
	return defaultModel, result, nil
}

func filterIQDetectionModelsByAccountSupport(accounts []Account, models []string) []string {
	filtered := make([]string, 0, len(models))
	for _, model := range models {
		for i := range accounts {
			if iqDetectionAccountSupportsModel(&accounts[i], model) {
				filtered = append(filtered, model)
				break
			}
		}
	}
	return filtered
}

// ListEligibleGroupAccounts exposes the same filtered pool used by Scheme C.
func (s *IQDetectionService) ListEligibleGroupAccounts(ctx context.Context, groupID int64) ([]Account, error) {
	if s.groupRepo == nil {
		return nil, ErrIQDetectionNoGroups
	}
	group, err := s.groupRepo.GetByIDLite(ctx, groupID)
	if err != nil {
		return nil, err
	}
	if group == nil {
		return nil, fmt.Errorf("%w: group %d does not exist", ErrIQDetectionInvalidConfig, groupID)
	}
	if !group.IsActive() || !IsIQDetectionSupportedPlatform(group.Platform) {
		return []Account{}, nil
	}
	cfg, err := s.GetConfig(ctx)
	if err != nil {
		return nil, err
	}
	return s.listEligibleGroupAccounts(ctx, group, ResolveIQDetectionGroupModel(cfg, groupID, group.Platform, ""))
}

func (s *IQDetectionService) accountBelongsToEffectiveIQGroup(ctx context.Context, account *Account, groupID int64) bool {
	if account == nil || groupID <= 0 {
		return false
	}
	if containsInt64(account.GroupIDs, groupID) {
		return true
	}
	if s != nil && s.groupRepo != nil {
		if poolRepo, ok := s.groupRepo.(GroupPoolRefRepository); ok {
			belongs, err := poolRepo.AccountBelongsToEffectiveGroup(ctx, account.ID, groupID)
			if err == nil {
				return belongs
			}
		}
	}
	return false
}

func (s *IQDetectionService) tryAcquireInFlight(key iqInFlightKey) bool {
	s.inFlightMu.Lock()
	defer s.inFlightMu.Unlock()
	if _, exists := s.inFlight[key]; exists {
		return false
	}
	s.inFlight[key] = struct{}{}
	return true
}

func (s *IQDetectionService) releaseInFlight(key iqInFlightKey) {
	s.inFlightMu.Lock()
	defer s.inFlightMu.Unlock()
	delete(s.inFlight, key)
}

func (s *IQDetectionService) groupInFlightBenchmarks(groupID int64) []string {
	s.inFlightMu.Lock()
	defer s.inFlightMu.Unlock()
	var hasCandy, hasPelican bool
	var extras []string
	for key := range s.inFlight {
		if key.groupID != groupID {
			continue
		}
		switch key.benchmarkType {
		case IQBenchmarkCandyLogic:
			hasCandy = true
		case IQBenchmarkPelicanSVG:
			hasPelican = true
		default:
			extras = append(extras, key.benchmarkType)
		}
	}
	if !hasCandy && !hasPelican && len(extras) == 0 {
		return nil
	}
	out := make([]string, 0, 2+len(extras))
	if hasCandy {
		out = append(out, IQBenchmarkCandyLogic)
	}
	if hasPelican {
		out = append(out, IQBenchmarkPelicanSVG)
	}
	sort.Strings(extras)
	out = append(out, extras...)
	return out
}
