package service

import (
	"fmt"
	"slices"
	"strconv"
	"strings"
	"time"
)

const (
	// IQDetectionMaxModelsPerBenchmark 单个分组单个题型最多可配置的探测模型数。
	IQDetectionMaxModelsPerBenchmark = 20
	// IQDetectionDefaultFingerprintPassRatio 指纹多账号判定 normal 所需的默认匹配率（百分比）。
	IQDetectionDefaultFingerprintPassRatio = 80
)

// iqCanonicalBenchmarks 题型规范顺序（candy → pelican → dubias）。
var iqCanonicalBenchmarks = []string{IQBenchmarkCandyLogic, IQBenchmarkPelicanSVG, IQBenchmarkDubiasFingerprint}

// IQGroupBenchmarkSetting 单个分组 × 单个题型的独立检测设置。
type IQGroupBenchmarkSetting struct {
	Enabled         bool     `json:"enabled"`
	Models          []string `json:"models"`
	IntervalMinutes int      `json:"interval_minutes"`
	// TestsPerGroup 仅 candy_logic 生效（1..5），其他题型恒为 0（不输出）。
	TestsPerGroup int `json:"tests_per_group,omitempty"`
	// RunMode 仅 dubias_fingerprint 生效（account_patrol | group_sample），其他题型为空。
	RunMode string `json:"run_mode,omitempty"`
}

// IQScheduledTask 定时巡检本轮到期的 (分组, 题型) 任务。
type IQScheduledTask struct {
	GroupID       int64
	BenchmarkType string
}

// IQBenchmarkScheduleKey 返回 group_benchmark_last_scheduled_at 的 key："<gid>:<benchmark>"。
func IQBenchmarkScheduleKey(groupID int64, benchmarkType string) string {
	return strconv.FormatInt(groupID, 10) + ":" + NormalizeIQBenchmarkType(benchmarkType)
}

func parseIQBenchmarkScheduleKey(key string) (int64, string, bool) {
	rawGID, bt, ok := strings.Cut(key, ":")
	if !ok {
		return 0, "", false
	}
	gid, err := strconv.ParseInt(rawGID, 10, 64)
	if err != nil || gid <= 0 || !IsValidIQBenchmarkType(bt) {
		return 0, "", false
	}
	return gid, bt, true
}

func iqGlobalTestsPerGroup(cfg *IQDetectionConfig) int {
	if cfg == nil || cfg.TestsPerGroup < 1 {
		return IQDetectionDefaultTestsPerGroup
	}
	return min(cfg.TestsPerGroup, IQDetectionMaxTestsPerGroup)
}

// normalizeIQSettingModels trim + 去重，返回非 nil 切片。
func normalizeIQSettingModels(models []string) []string {
	out := make([]string, 0, len(models))
	seen := make(map[string]struct{}, len(models))
	for _, model := range models {
		model = strings.TrimSpace(model)
		if model == "" {
			continue
		}
		if _, ok := seen[model]; ok {
			continue
		}
		seen[model] = struct{}{}
		out = append(out, model)
	}
	return out
}

// finalizeIQGroupBenchmarkSetting 按题型补齐专属字段并清理无关字段（不做错误校验）。
func finalizeIQGroupBenchmarkSetting(cfg *IQDetectionConfig, benchmarkType string, s IQGroupBenchmarkSetting) IQGroupBenchmarkSetting {
	s.Models = normalizeIQSettingModels(s.Models)
	switch NormalizeIQBenchmarkType(benchmarkType) {
	case IQBenchmarkCandyLogic:
		if s.TestsPerGroup < 1 {
			s.TestsPerGroup = iqGlobalTestsPerGroup(cfg)
		}
		s.TestsPerGroup = min(s.TestsPerGroup, IQDetectionMaxTestsPerGroup)
		s.RunMode = ""
	case IQBenchmarkDubiasFingerprint:
		s.TestsPerGroup = 0
		if strings.ToLower(strings.TrimSpace(s.RunMode)) == iqGroupSample {
			s.RunMode = iqGroupSample
		} else {
			s.RunMode = iqAccountPatrol
		}
	default:
		s.TestsPerGroup = 0
		s.RunMode = ""
	}
	return s
}

// legacyIQGroupBenchmarks 旧字段语义的分组题型列表：group_benchmarks[gid] 否则全局题型。
func legacyIQGroupBenchmarks(cfg *IQDetectionConfig, groupID int64) []string {
	if cfg != nil && len(cfg.GroupBenchmarks) > 0 {
		if raw, ok := cfg.GroupBenchmarks[groupID]; ok && len(raw) > 0 {
			if norm, err := NormalizeAndValidateIQBenchmarkTypes(raw, ""); err == nil && len(norm) > 0 {
				return norm
			}
		}
	}
	return EffectiveIQBenchmarkTypes(cfg)
}

// legacyIQGroupBenchmarkSetting 仅依据旧字段推导 Setting（不读取 group_benchmark_settings）。
func legacyIQGroupBenchmarkSetting(cfg *IQDetectionConfig, groupID int64, benchmarkType string) IQGroupBenchmarkSetting {
	bt := NormalizeIQBenchmarkType(benchmarkType)
	s := IQGroupBenchmarkSetting{
		Enabled: slices.Contains(legacyIQGroupBenchmarks(cfg, groupID), bt),
		Models:  []string{},
	}
	if cfg != nil {
		if m := strings.TrimSpace(cfg.GroupModels[groupID]); m != "" {
			s.Models = []string{m}
		}
		if interval, ok := cfg.GroupIntervals[groupID]; ok {
			s.IntervalMinutes = interval
		} else {
			s.IntervalMinutes = cfg.IntervalMinutes
		}
		if bt == IQBenchmarkDubiasFingerprint {
			s.RunMode = cfg.GroupFingerprintModes[groupID]
		}
	}
	return finalizeIQGroupBenchmarkSetting(cfg, bt, s)
}

// ResolveIQGroupBenchmarkSetting 返回 (分组, 题型) 的生效设置：存储值优先，缺省时由旧字段推导。
// 若该分组在 group_benchmark_settings 中已有显式配置，则组内未列出的题型视为未启用（不回退旧默认题型）。
func ResolveIQGroupBenchmarkSetting(cfg *IQDetectionConfig, groupID int64, benchmarkType string) IQGroupBenchmarkSetting {
	bt := NormalizeIQBenchmarkType(benchmarkType)
	if cfg != nil {
		if groupSettings, ok := cfg.GroupBenchmarkSettings[groupID]; ok && len(groupSettings) > 0 {
			if stored, exists := groupSettings[bt]; exists {
				stored.Models = append([]string(nil), stored.Models...)
				return finalizeIQGroupBenchmarkSetting(cfg, bt, stored)
			}
			return finalizeIQGroupBenchmarkSetting(cfg, bt, IQGroupBenchmarkSetting{Enabled: false, Models: []string{}})
		}
	}
	return legacyIQGroupBenchmarkSetting(cfg, groupID, bt)
}

// EffectiveIQGroupBenchmarkSettings 返回 group_ids 中每个分组三个题型的完整设置视图。
func EffectiveIQGroupBenchmarkSettings(cfg *IQDetectionConfig) map[int64]map[string]IQGroupBenchmarkSetting {
	out := map[int64]map[string]IQGroupBenchmarkSetting{}
	if cfg == nil {
		return out
	}
	for _, gid := range deduplicatePositiveInt64s(cfg.GroupIDs) {
		group := make(map[string]IQGroupBenchmarkSetting, len(iqCanonicalBenchmarks))
		for _, bt := range iqCanonicalBenchmarks {
			group[bt] = ResolveIQGroupBenchmarkSetting(cfg, gid, bt)
		}
		out[gid] = group
	}
	return out
}

// ResolveIQBenchmarkEffort 推理强度优先级：手动覆写 > benchmark_efforts[bt] > reasoning_effort > 默认。
func ResolveIQBenchmarkEffort(cfg *IQDetectionConfig, benchmarkType, override string) string {
	if e := strings.ToLower(strings.TrimSpace(override)); e != "" {
		return e
	}
	if cfg != nil {
		if e := strings.ToLower(strings.TrimSpace(cfg.BenchmarkEfforts[NormalizeIQBenchmarkType(benchmarkType)])); isValidIQDetectionEffort(e) {
			return e
		}
		if e := strings.ToLower(strings.TrimSpace(cfg.ReasoningEffort)); isValidIQDetectionEffort(e) {
			return e
		}
	}
	return IQDetectionDefaultEffort
}

// EffectiveIQBenchmarkEfforts 返回三个题型齐全的推理强度视图。
func EffectiveIQBenchmarkEfforts(cfg *IQDetectionConfig) map[string]string {
	out := make(map[string]string, len(iqCanonicalBenchmarks))
	for _, bt := range iqCanonicalBenchmarks {
		out[bt] = ResolveIQBenchmarkEffort(cfg, bt, "")
	}
	return out
}

// ResolveIQGroupBenchmarkModels 返回 (分组, 题型) 实际要探测的模型列表；Setting.models 为空时回退分组默认模型。
func ResolveIQGroupBenchmarkModels(cfg *IQDetectionConfig, groupID int64, platform, benchmarkType string) []string {
	if models := ResolveIQGroupBenchmarkSetting(cfg, groupID, benchmarkType).Models; len(models) > 0 {
		return models
	}
	return []string{ResolveIQDetectionGroupModel(cfg, groupID, platform, "")}
}

func iqGroupBenchmarkSettingsEqual(a, b IQGroupBenchmarkSetting) bool {
	return a.Enabled == b.Enabled && a.IntervalMinutes == b.IntervalMinutes && a.TestsPerGroup == b.TestsPerGroup &&
		a.RunMode == b.RunMode && slices.Equal(a.Models, b.Models)
}

// MergeLegacyIQGroupBenchmarkSettings 处理旧客户端省略 group_benchmark_settings 的 PUT：
// 某 (分组, 题型) 由旧字段推导的结果与保存前一致时保留现有设置（含多模型等新能力），否则按新旧字段重新推导。
func MergeLegacyIQGroupBenchmarkSettings(cur, input *IQDetectionConfig) map[int64]map[string]IQGroupBenchmarkSetting {
	out := map[int64]map[string]IQGroupBenchmarkSetting{}
	if input == nil {
		return out
	}
	for _, gid := range deduplicatePositiveInt64s(input.GroupIDs) {
		group := make(map[string]IQGroupBenchmarkSetting, len(iqCanonicalBenchmarks))
		for _, bt := range iqCanonicalBenchmarks {
			next := legacyIQGroupBenchmarkSetting(input, gid, bt)
			if cur != nil && containsInt64(cur.GroupIDs, gid) && iqGroupBenchmarkSettingsEqual(legacyIQGroupBenchmarkSetting(cur, gid, bt), next) {
				next = ResolveIQGroupBenchmarkSetting(cur, gid, bt)
			}
			group[bt] = next
		}
		out[gid] = group
	}
	return out
}

// normalizeIQGroupBenchmarkSettings 校验 group_benchmark_settings、裁剪未选分组、补齐缺省题型，
// 并把结果同步写回旧字段（group_benchmarks / group_models / group_intervals / group_fingerprint_modes）。
// 要求 cfg.GroupIDs 与旧字段 map 已归一化（非 nil）。
func normalizeIQGroupBenchmarkSettings(cfg *IQDetectionConfig) error {
	raw := cfg.GroupBenchmarkSettings
	out := make(map[int64]map[string]IQGroupBenchmarkSetting, len(cfg.GroupIDs))
	for _, gid := range cfg.GroupIDs {
		rawGroup, groupProvided := raw[gid]
		stored := make(map[string]IQGroupBenchmarkSetting, len(rawGroup))
		for key, value := range rawGroup {
			bt := strings.ToLower(strings.TrimSpace(key))
			if !IsValidIQBenchmarkType(bt) {
				return fmt.Errorf("%w: group_benchmark_settings[%d] has invalid benchmark %q", ErrIQDetectionInvalidConfig, gid, key)
			}
			stored[bt] = value
		}

		group := make(map[string]IQGroupBenchmarkSetting, len(iqCanonicalBenchmarks))
		enabled := make([]string, 0, len(iqCanonicalBenchmarks))
		for _, bt := range iqCanonicalBenchmarks {
			s, ok := stored[bt]
			if !ok {
				if groupProvided {
					s = finalizeIQGroupBenchmarkSetting(cfg, bt, IQGroupBenchmarkSetting{Enabled: false, Models: []string{}})
				} else {
					s = legacyIQGroupBenchmarkSetting(cfg, gid, bt)
				}
			} else {
				if err := validateIQGroupBenchmarkSetting(gid, bt, &s); err != nil {
					return err
				}
				s = finalizeIQGroupBenchmarkSetting(cfg, bt, s)
			}
			group[bt] = s
			if s.Enabled {
				enabled = append(enabled, bt)
			}
		}
		if len(enabled) == 0 {
			return fmt.Errorf("%w: group %d must enable at least one benchmark", ErrIQDetectionInvalidConfig, gid)
		}
		out[gid] = group

		// 同步写回旧字段，兼容旧节点与旧代码路径。
		cfg.GroupBenchmarks[gid] = enabled
		firstModel := ""
		minInterval := 0
		for _, bt := range enabled {
			s := group[bt]
			if firstModel == "" && len(s.Models) > 0 {
				firstModel = s.Models[0]
			}
			if s.IntervalMinutes > 0 && (minInterval == 0 || s.IntervalMinutes < minInterval) {
				minInterval = s.IntervalMinutes
			}
		}
		if firstModel != "" {
			cfg.GroupModels[gid] = firstModel
		} else {
			delete(cfg.GroupModels, gid)
		}
		cfg.GroupIntervals[gid] = minInterval
		cfg.GroupFingerprintModes[gid] = group[IQBenchmarkDubiasFingerprint].RunMode
	}
	cfg.GroupBenchmarkSettings = out
	return nil
}

func validateIQGroupBenchmarkSetting(gid int64, bt string, s *IQGroupBenchmarkSetting) error {
	s.Models = normalizeIQSettingModels(s.Models)
	if len(s.Models) > IQDetectionMaxModelsPerBenchmark {
		return fmt.Errorf("%w: group_benchmark_settings[%d][%s].models cannot contain more than %d entries", ErrIQDetectionInvalidConfig, gid, bt, IQDetectionMaxModelsPerBenchmark)
	}
	for _, model := range s.Models {
		if len(model) > 128 {
			return fmt.Errorf("%w: group_benchmark_settings[%d][%s] model exceeds 128 characters", ErrIQDetectionInvalidConfig, gid, bt)
		}
	}
	if s.IntervalMinutes != 0 && !validIQInterval(s.IntervalMinutes) {
		return fmt.Errorf("%w: group_benchmark_settings[%d][%s].interval_minutes must be 0 or one of 5, 15, 30, 60, 360, 720, 1440", ErrIQDetectionInvalidConfig, gid, bt)
	}
	switch bt {
	case IQBenchmarkCandyLogic:
		if s.TestsPerGroup != 0 && (s.TestsPerGroup < 1 || s.TestsPerGroup > IQDetectionMaxTestsPerGroup) {
			return fmt.Errorf("%w: group_benchmark_settings[%d][%s].tests_per_group must be between 1 and %d", ErrIQDetectionInvalidConfig, gid, bt, IQDetectionMaxTestsPerGroup)
		}
	case IQBenchmarkDubiasFingerprint:
		mode := strings.ToLower(strings.TrimSpace(s.RunMode))
		if mode != "" && mode != iqGroupSample && mode != iqAccountPatrol {
			return fmt.Errorf("%w: group_benchmark_settings[%d][%s].run_mode must be group_sample or account_patrol", ErrIQDetectionInvalidConfig, gid, bt)
		}
		s.RunMode = mode
	}
	return nil
}

// normalizeIQBenchmarkEfforts 校验 benchmark_efforts：key 为合法题型、值为合法推理强度；空值丢弃（回退全局）。
func normalizeIQBenchmarkEfforts(raw map[string]string) (map[string]string, error) {
	out := make(map[string]string, len(raw))
	for key, value := range raw {
		bt := strings.ToLower(strings.TrimSpace(key))
		if !IsValidIQBenchmarkType(bt) {
			return nil, fmt.Errorf("%w: benchmark_efforts has invalid benchmark %q", ErrIQDetectionInvalidConfig, key)
		}
		effort := strings.ToLower(strings.TrimSpace(value))
		if effort == "" {
			continue
		}
		if !isValidIQDetectionEffort(effort) {
			return nil, fmt.Errorf("%w: benchmark_efforts[%s] must be one of low, medium, high, xhigh, max", ErrIQDetectionInvalidConfig, bt)
		}
		out[bt] = effort
	}
	return out, nil
}

// ComputeDueIQScheduledTasks 计算本轮到期的 (分组, 题型)，返回到期任务、更新后的 last 映射以及映射是否变化。
// 无记录的 key 回退 group_last_scheduled_at[gid]，再回退 last_scheduled_at，都没有则立即到期；
// 回退值会被冻结写入映射，避免 last_scheduled_at 被其他任务推进后导致慢频任务永远不到期。
func ComputeDueIQScheduledTasks(cfg *IQDetectionConfig, now time.Time) ([]IQScheduledTask, map[string]time.Time, bool) {
	last := map[string]time.Time{}
	if cfg == nil {
		return nil, last, false
	}
	groupIDs := deduplicatePositiveInt64s(cfg.GroupIDs)
	changed := false
	for key, value := range cfg.GroupBenchmarkLastScheduledAt {
		gid, _, ok := parseIQBenchmarkScheduleKey(key)
		if !ok || !containsInt64(groupIDs, gid) {
			changed = true
			continue
		}
		last[key] = value
	}
	if !cfg.Enabled {
		return nil, last, false
	}

	var tasks []IQScheduledTask
	for _, gid := range groupIDs {
		for _, bt := range iqCanonicalBenchmarks {
			s := ResolveIQGroupBenchmarkSetting(cfg, gid, bt)
			if !s.Enabled || s.IntervalMinutes <= 0 {
				continue
			}
			key := IQBenchmarkScheduleKey(gid, bt)
			prev, ok := last[key]
			if !ok {
				if groupLast, exists := cfg.GroupLastScheduledAt[gid]; exists && !groupLast.IsZero() {
					prev = groupLast
				} else if cfg.LastScheduledAt != nil {
					prev = *cfg.LastScheduledAt
				}
				if !prev.IsZero() {
					last[key] = prev
					changed = true
				}
			}
			if prev.IsZero() || !prev.Add(time.Duration(s.IntervalMinutes)*time.Minute).After(now) {
				tasks = append(tasks, IQScheduledTask{GroupID: gid, BenchmarkType: bt})
				last[key] = now
				changed = true
			}
		}
	}
	return tasks, last, changed
}

// normalizeIQRunsByBenchmarkModel 归一化题型 key 并剔除不属于该分组的记录，返回非 nil 映射。
func normalizeIQRunsByBenchmarkModel(raw map[string]map[string]*IQDetectionRun, groupID int64) map[string]map[string]*IQDetectionRun {
	out := make(map[string]map[string]*IQDetectionRun, len(raw))
	for bt, byModel := range raw {
		normBT := NormalizeIQBenchmarkType(bt)
		for model, run := range byModel {
			if run == nil || run.GroupID != groupID {
				continue
			}
			run.BenchmarkType = normBT
			if out[normBT] == nil {
				out[normBT] = map[string]*IQDetectionRun{}
			}
			out[normBT][model] = run
		}
	}
	return out
}
