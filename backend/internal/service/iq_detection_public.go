package service

import (
	"context"
	"fmt"
	"slices"
	"strings"
	"time"

	infraerrors "github.com/Wei-Shaw/sub2api/internal/pkg/errors"
)

// 用户侧只读智商检测视图（/iq-detection）。
//
// 安全边界：
//   - 仅当管理员打开 IQDetectionConfig.UserVisible 时可访问，否则返回 ErrIQDetectionNotPublic（403）。
//   - 仅展示「已配置检测分组 ∩ 用户可用分组（APIKeyService.GetAvailableGroups）」。
//   - 所有返回结构均为显式白名单 DTO，绝不嵌入管理端 IQDetectionRun / IQDetectionSample，
//     隐藏账号 ID/名称、error_message、token 统计、answer_preview / 原始样本、response_model、trigger_type、updated_by。
//   - 用户侧永远不能触发检测或修改配置。

var (
	// ErrIQDetectionNotPublic 管理员未开启「对用户可见」时用户侧接口统一拒绝。
	ErrIQDetectionNotPublic = infraerrors.Forbidden("IQ_DETECTION_NOT_PUBLIC", "iq detection is not visible to users")
	// ErrIQDetectionGroupNotVisible 用户请求了不在其可见范围内的分组。
	ErrIQDetectionGroupNotVisible = infraerrors.Forbidden("IQ_DETECTION_GROUP_NOT_VISIBLE", "group is not visible for iq detection")
)

// IQDetectionPublicVisibility GET /api/v1/iq-detection/visibility 返回结构。
type IQDetectionPublicVisibility struct {
	Enabled bool `json:"enabled"`
}

// IQDetectionPublicArtifact 用户侧可见的鹈鹕 SVG 工件（仅 pelican_svg）。
type IQDetectionPublicArtifact struct {
	HTML             string  `json:"html"`
	Score            float64 `json:"score"`
	OfflineCompliant bool    `json:"offline_compliant"`
}

// IQDetectionPublicRun 用户侧只读检测记录（显式白名单字段）。
type IQDetectionPublicRun struct {
	ID                     int64                       `json:"id"`
	GroupID                int64                       `json:"group_id"`
	GroupName              string                      `json:"group_name"`
	BenchmarkType          string                      `json:"benchmark_type"`
	RequestedModel         string                      `json:"requested_model"`
	ReasoningEffort        string                      `json:"reasoning_effort"`
	TestsCount             int                         `json:"tests_count"`
	GradedCount            int                         `json:"graded_count"`
	CorrectCount           int                         `json:"correct_count"`
	AvgScore               float64                     `json:"avg_score"`
	Verdict                string                      `json:"verdict"`
	AvgLatencyMs           int                         `json:"avg_latency_ms"`
	AvgTPS                 float64                     `json:"avg_tps"`
	StartedAt              time.Time                   `json:"started_at"`
	CompletedAt            time.Time                   `json:"completed_at"`
	Artifacts              []IQDetectionPublicArtifact `json:"artifacts"`
	FingerprintDecision    string                      `json:"fingerprint_decision,omitempty"`
	FingerprintMatched     *bool                       `json:"fingerprint_matched,omitempty"`
	FingerprintPrediction  string                      `json:"fingerprint_prediction,omitempty"`
	FingerprintFamily      string                      `json:"fingerprint_family,omitempty"`
	FingerprintProbability *float64                    `json:"fingerprint_probability,omitempty"`
	// FingerprintPassRate 已评分样本中匹配请求模型的比例（0..1，仅 dubias_fingerprint）。
	FingerprintPassRate *float64 `json:"fingerprint_pass_rate,omitempty"`
}

// IQDetectionPublicGroup 用户侧概览中的单个分组。
type IQDetectionPublicGroup struct {
	GroupID         int64    `json:"group_id"`
	GroupName       string   `json:"group_name"`
	Platform        string   `json:"platform"`
	ConfiguredModel string   `json:"configured_model,omitempty"`
	BenchmarkTypes  []string `json:"benchmark_types,omitempty"`
	IntervalMinutes int      `json:"interval_minutes,omitempty"`
	FingerprintMode string   `json:"fingerprint_mode,omitempty"`
	Health          *string  `json:"health"`
	// LatestRunsByBenchmark 每个有记录的题型对应的最新一条记录（恒为非 nil 对象）。
	LatestRunsByBenchmark map[string]*IQDetectionPublicRun `json:"latest_runs_by_benchmark"`
	// LatestRunsByBenchmarkModel 启用题型 × 已配置模型的最新一条记录（恒为非 nil 对象）。
	LatestRunsByBenchmarkModel map[string]map[string]*IQDetectionPublicRun `json:"latest_runs_by_benchmark_model"`
	// BenchmarkModels 启用题型的已解析探测模型列表（Setting.models 为空时为分组默认模型）。
	BenchmarkModels map[string][]string `json:"benchmark_models"`
	// BenchmarkIntervals 启用题型的定时检测间隔（分钟，0 = 仅手动）。
	BenchmarkIntervals map[string]int `json:"benchmark_intervals"`
}

// IQDetectionPublicOverview GET /api/v1/iq-detection/overview 返回结构。
type IQDetectionPublicOverview struct {
	BenchmarkTypes  []string                 `json:"benchmark_types"`
	IntervalMinutes int                      `json:"interval_minutes"`
	Model           string                   `json:"model"`
	ReasoningEffort string                   `json:"reasoning_effort"`
	LastScheduledAt *time.Time               `json:"last_scheduled_at"`
	Groups          []IQDetectionPublicGroup `json:"groups"`
}

// ToIQDetectionPublicRun 将管理端记录映射为用户侧白名单 DTO。
func ToIQDetectionPublicRun(run *IQDetectionRun) *IQDetectionPublicRun {
	if run == nil {
		return nil
	}
	benchmarkType := NormalizeIQBenchmarkType(run.BenchmarkType)
	out := &IQDetectionPublicRun{
		ID:              run.ID,
		GroupID:         run.GroupID,
		GroupName:       run.GroupName,
		BenchmarkType:   benchmarkType,
		RequestedModel:  run.RequestedModel,
		ReasoningEffort: run.ReasoningEffort,
		TestsCount:      run.TestsCount,
		GradedCount:     run.GradedCount,
		CorrectCount:    run.CorrectCount,
		AvgScore:        run.AvgScore,
		Verdict:         run.Verdict,
		AvgLatencyMs:    run.AvgLatencyMs,
		AvgTPS:          run.AvgTPS,
		StartedAt:       run.StartedAt,
		CompletedAt:     run.CompletedAt,
		Artifacts:       []IQDetectionPublicArtifact{},
	}
	if benchmarkType == IQBenchmarkPelicanSVG {
		for i := range run.Samples {
			sample := &run.Samples[i]
			if strings.TrimSpace(sample.ArtifactHTML) == "" {
				continue
			}
			artifact := IQDetectionPublicArtifact{
				HTML:  sample.ArtifactHTML,
				Score: float64(sample.Score),
			}
			if sample.PelicanEval != nil {
				artifact.Score = float64(sample.PelicanEval.Score)
				artifact.OfflineCompliant = sample.PelicanEval.OfflineCompliant
			}
			out.Artifacts = append(out.Artifacts, artifact)
		}
	}
	if benchmarkType == IQBenchmarkDubiasFingerprint {
		applyIQPublicFingerprintSummary(out, run)
	}
	return out
}

// applyIQPublicFingerprintSummary 基于全部已评分样本汇总指纹结果：平均置信度、通过率与多数预测。
func applyIQPublicFingerprintSummary(out *IQDetectionPublicRun, run *IQDetectionRun) {
	var (
		hasEval              bool
		graded, correct      int
		probSum              float64
		probCount            int
		predictions          = newIQMajorityCounter()
		families             = newIQMajorityCounter()
		decisions            = newIQMajorityCounter()
		ungradedDecisionVote = newIQMajorityCounter()
	)
	for i := range run.Samples {
		sample := &run.Samples[i]
		e := sample.FingerprintEval
		if e == nil {
			continue
		}
		hasEval = true
		if !sample.Graded {
			ungradedDecisionVote.add(e.Decision)
			continue
		}
		graded++
		if sample.OK {
			correct++
		}
		p := e.MatchProbability
		if p == nil {
			p = e.Probability
		}
		if p != nil {
			probSum += *p
			probCount++
		}
		predictions.add(e.Prediction)
		families.add(e.FamilyPrediction)
		decisions.add(e.Decision)
	}
	if !hasEval {
		return
	}
	matched := run.Verdict == IQVerdictNormal
	out.FingerprintMatched = &matched
	out.FingerprintPrediction = predictions.top()
	out.FingerprintFamily = families.top()
	out.FingerprintDecision = decisions.top()
	if out.FingerprintDecision == "" {
		out.FingerprintDecision = ungradedDecisionVote.top()
	}
	if probCount > 0 {
		avg := probSum / float64(probCount)
		out.FingerprintProbability = &avg
	}
	if graded > 0 {
		rate := float64(correct) / float64(graded)
		out.FingerprintPassRate = &rate
	}
}

// iqMajorityCounter 统计出现次数最多的非空值（并列时取最先出现者）。
type iqMajorityCounter struct {
	counts map[string]int
	order  []string
}

func newIQMajorityCounter() *iqMajorityCounter {
	return &iqMajorityCounter{counts: map[string]int{}}
}

func (c *iqMajorityCounter) add(value string) {
	if value == "" {
		return
	}
	if _, ok := c.counts[value]; !ok {
		c.order = append(c.order, value)
	}
	c.counts[value]++
}

func (c *iqMajorityCounter) top() string {
	best, bestCount := "", 0
	for _, value := range c.order {
		if c.counts[value] > bestCount {
			best, bestCount = value, c.counts[value]
		}
	}
	return best
}

// GetUserVisibility 返回用户侧入口是否开放（GET /iq-detection/visibility）。
func (s *IQDetectionService) GetUserVisibility(ctx context.Context) (*IQDetectionPublicVisibility, error) {
	cfg, err := s.GetConfig(ctx)
	if err != nil {
		return nil, err
	}
	return &IQDetectionPublicVisibility{Enabled: cfg.UserVisible}, nil
}

// getPublicConfig 读取配置并执行「对用户可见」守卫。
func (s *IQDetectionService) getPublicConfig(ctx context.Context) (*IQDetectionConfig, error) {
	cfg, err := s.GetConfig(ctx)
	if err != nil {
		return nil, err
	}
	if !cfg.UserVisible {
		return nil, ErrIQDetectionNotPublic
	}
	return cfg, nil
}

// visiblePublicGroups 计算「已配置检测分组 ∩ 用户可用分组」，保持配置中的分组顺序。
func visiblePublicGroups(cfg *IQDetectionConfig, allowedGroups []Group) ([]int64, map[int64]*Group) {
	allowed := make(map[int64]*Group, len(allowedGroups))
	for i := range allowedGroups {
		g := &allowedGroups[i]
		if g.ID > 0 && !g.IsPool() {
			allowed[g.ID] = g
		}
	}
	ids := make([]int64, 0, len(cfg.GroupIDs))
	visible := make(map[int64]*Group, len(cfg.GroupIDs))
	for _, gid := range cfg.GroupIDs {
		g, ok := allowed[gid]
		if !ok {
			continue
		}
		if val, exists := cfg.GroupUserVisible[gid]; exists && !val {
			continue
		}
		if _, dup := visible[gid]; dup {
			continue
		}
		ids = append(ids, gid)
		visible[gid] = g
	}
	return ids, visible
}

// GetPublicOverview 返回用户侧只读概览：仅包含用户可用且已配置检测的分组。
// allowedGroups 必须来自 APIKeyService.GetAvailableGroups（与站内其他「可用分组」口径一致）。
func (s *IQDetectionService) GetPublicOverview(ctx context.Context, allowedGroups []Group) (*IQDetectionPublicOverview, error) {
	cfg, err := s.getPublicConfig(ctx)
	if err != nil {
		return nil, err
	}

	groupIDs, visible := visiblePublicGroups(cfg, allowedGroups)
	out := &IQDetectionPublicOverview{
		BenchmarkTypes:  UnionIQGroupBenchmarks(cfg),
		IntervalMinutes: cfg.IntervalMinutes,
		Model:           cfg.Model,
		ReasoningEffort: cfg.ReasoningEffort,
		LastScheduledAt: cfg.LastScheduledAt,
		Groups:          make([]IQDetectionPublicGroup, 0, len(groupIDs)),
	}
	if len(groupIDs) == 0 {
		return out, nil
	}

	latestByBench, err := s.repo.GetLatestRunsByGroupAndBenchmark(ctx, groupIDs)
	if err != nil {
		return nil, err
	}
	latestByModel, err := s.repo.GetLatestRunsByGroupBenchmarkModel(ctx, groupIDs)
	if err != nil {
		return nil, err
	}

	visibleBenchmarkSet := make(map[string]struct{}, 2)
	for _, gid := range groupIDs {
		g := visible[gid]
		groupBenchmarks := ResolveIQDetectionGroupBenchmarks(cfg, gid)
		for _, bt := range groupBenchmarks {
			visibleBenchmarkSet[bt] = struct{}{}
		}
		item := IQDetectionPublicGroup{
			GroupID:                    gid,
			GroupName:                  g.Name,
			Platform:                   g.Platform,
			ConfiguredModel:            ResolveIQDetectionGroupModel(cfg, gid, g.Platform, ""),
			BenchmarkTypes:             append([]string(nil), groupBenchmarks...),
			LatestRunsByBenchmark:      map[string]*IQDetectionPublicRun{},
			LatestRunsByBenchmarkModel: map[string]map[string]*IQDetectionPublicRun{},
			BenchmarkModels:            map[string][]string{},
			BenchmarkIntervals:         map[string]int{},
		}
		if interval, exists := cfg.GroupIntervals[gid]; exists {
			item.IntervalMinutes = interval
		} else {
			item.IntervalMinutes = cfg.IntervalMinutes
		}
		if slices.Contains(groupBenchmarks, IQBenchmarkDubiasFingerprint) {
			fingerprint := ResolveIQGroupBenchmarkSetting(cfg, gid, IQBenchmarkDubiasFingerprint)
			item.FingerprintMode = fingerprint.RunMode
			item.IntervalMinutes = fingerprint.IntervalMinutes
			if len(fingerprint.Models) > 0 {
				item.ConfiguredModel = fingerprint.Models[0]
			}
		}
		for _, bt := range groupBenchmarks {
			item.BenchmarkModels[bt] = ResolveIQGroupBenchmarkModels(cfg, gid, g.Platform, bt)
			item.BenchmarkIntervals[bt] = ResolveIQGroupBenchmarkSetting(cfg, gid, bt).IntervalMinutes
		}
		if item.GroupName == "" {
			item.GroupName = fmt.Sprintf("#%d", gid)
		}

		benchMap := latestByBench[gid]
		var primaryRun *IQDetectionRun
		for _, r := range benchMap {
			if r == nil || r.GroupID != gid || r.TriggerType == IQDetectionTriggerQuarantineRecheck {
				continue
			}
			bt := NormalizeIQBenchmarkType(r.BenchmarkType)
			item.LatestRunsByBenchmark[bt] = ToIQDetectionPublicRun(r)
			if primaryRun == nil || r.CompletedAt.After(primaryRun.CompletedAt) || (r.CompletedAt.Equal(primaryRun.CompletedAt) && r.ID > primaryRun.ID) {
				primaryRun = r
			}
		}
		for bt, models := range item.BenchmarkModels {
			byModel := latestByModel[gid][bt]
			for _, model := range models {
				r := byModel[model]
				if r == nil || r.GroupID != gid || r.TriggerType == IQDetectionTriggerQuarantineRecheck {
					continue
				}
				if item.LatestRunsByBenchmarkModel[bt] == nil {
					item.LatestRunsByBenchmarkModel[bt] = map[string]*IQDetectionPublicRun{}
				}
				item.LatestRunsByBenchmarkModel[bt][model] = ToIQDetectionPublicRun(r)
			}
		}

		// 与管理端概览一致：按该分组当前启用题型取最差结论；启用题型均无记录时回退该组最近一条。
		var worst string
		for _, bt := range groupBenchmarks {
			if r := item.LatestRunsByBenchmark[bt]; r != nil {
				if worst == "" || verdictSeverityRank(r.Verdict) > verdictSeverityRank(worst) {
					worst = r.Verdict
				}
			}
		}
		if worst == "" && primaryRun != nil {
			worst = primaryRun.Verdict
		}
		if worst != "" {
			health := worst
			item.Health = &health
		}

		out.Groups = append(out.Groups, item)
	}
	if len(visibleBenchmarkSet) > 0 {
		visibleOrdered := make([]string, 0, 2)
		for _, canonical := range []string{IQBenchmarkCandyLogic, IQBenchmarkPelicanSVG, IQBenchmarkDubiasFingerprint} {
			if _, ok := visibleBenchmarkSet[canonical]; ok {
				visibleOrdered = append(visibleOrdered, canonical)
			}
		}
		if len(visibleOrdered) > 0 {
			out.BenchmarkTypes = visibleOrdered
		}
	}
	// 当所有用户可见分组均使用同一个探测模型时，同步更新顶层 model 摘要以保持一致。
	if len(out.Groups) > 0 {
		uniform := strings.TrimSpace(out.Groups[0].ConfiguredModel)
		allSame := uniform != ""
		for i := 1; i < len(out.Groups) && allSame; i++ {
			if strings.TrimSpace(out.Groups[i].ConfiguredModel) != uniform {
				allSame = false
			}
		}
		if allSame {
			out.Model = uniform
		}
	}
	return out, nil
}

// ListPublicRuns 分页返回用户可见分组的检测历史（白名单 DTO）。
// filter.GroupID 不在可见范围内时返回 ErrIQDetectionGroupNotVisible；verdict 过滤在用户侧不开放。
func (s *IQDetectionService) ListPublicRuns(ctx context.Context, allowedGroups []Group, filter IQDetectionRunFilter) ([]IQDetectionPublicRun, int64, error) {
	cfg, err := s.getPublicConfig(ctx)
	if err != nil {
		return nil, 0, err
	}

	groupIDs, visible := visiblePublicGroups(cfg, allowedGroups)
	if filter.GroupID < 0 {
		return nil, 0, fmt.Errorf("%w: invalid group_id", ErrIQDetectionInvalidConfig)
	}
	if filter.GroupID > 0 {
		if _, ok := visible[filter.GroupID]; !ok {
			return nil, 0, ErrIQDetectionGroupNotVisible
		}
		groupIDs = []int64{filter.GroupID}
	}
	filter.Verdict = ""
	filter.GroupIDs = groupIDs
	if filter.GroupIDs == nil {
		filter.GroupIDs = []int64{}
	}

	if len(filter.GroupIDs) == 0 {
		// 仍需校验 benchmark_type，保持与有分组时一致的 400 语义
		bt := strings.ToLower(strings.TrimSpace(filter.BenchmarkType))
		if bt != "" && !IsValidIQBenchmarkType(bt) {
			return nil, 0, fmt.Errorf("%w: invalid benchmark_type filter %q", ErrIQDetectionInvalidConfig, filter.BenchmarkType)
		}
		return []IQDetectionPublicRun{}, 0, nil
	}

	items, total, err := s.ListRuns(ctx, filter)
	if err != nil {
		return nil, 0, err
	}
	out := make([]IQDetectionPublicRun, 0, len(items))
	for i := range items {
		// 纵深防御：即使仓储层未正确过滤，也绝不返回可见范围外的分组数据。
		if _, ok := visible[items[i].GroupID]; !ok || items[i].TriggerType == IQDetectionTriggerQuarantineRecheck {
			continue
		}
		if filter.GroupID > 0 && items[i].GroupID != filter.GroupID {
			continue
		}
		out = append(out, *ToIQDetectionPublicRun(&items[i]))
	}
	return out, total, nil
}
