package service

import (
	"context"
	"errors"
	"math"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"

	lmfpd "github.com/Ikaleio/dubias/sdk/go"
	"github.com/Wei-Shaw/sub2api/internal/pkg/logger"
	"golang.org/x/sync/errgroup"
)

// DubiasDetector is the small injectable surface used by IQ detection. The SDK's
// Detector satisfies it directly, which keeps offline tests independent of the data download.
type DubiasDetector interface {
	Analyze(outputs []lmfpd.Output, strict bool) (*lmfpd.Analysis, error)
}

type IQFingerprintSequence struct {
	Autocorrelation float64 `json:"autocorrelation"`
	SmallStepShare  float64 `json:"small_step_share"`
	ModelLike       bool    `json:"model_like"`
}

type IQFingerprintCandidate struct {
	Model       string   `json:"model"`
	DisplayName string   `json:"display_name"`
	Family      string   `json:"family"`
	FamilyName  string   `json:"family_name"`
	Score       float64  `json:"score"`
	Probability *float64 `json:"probability,omitempty"`
}

type IQFingerprintChallengeStat struct {
	Index            int     `json:"index"`
	ChallengeID      string  `json:"challenge_id"`
	ExpectedCount    int     `json:"expected_count"`
	ParsedNumbers    int     `json:"parsed_numbers"`
	Accepted         bool    `json:"accepted"`
	MinNumberAnomaly bool    `json:"min_number_anomaly"`
	LatencyMs        int     `json:"latency_ms"`
	TPS              float64 `json:"tps"`
	ErrorMessage     string  `json:"error_message,omitempty"`
}

type IQDetectionFingerprintEval struct {
	Quarantined          bool     `json:"quarantined,omitempty"`
	Decision             string   `json:"decision"`
	Prediction           string   `json:"prediction,omitempty"`
	PredictionName       string   `json:"prediction_name,omitempty"`
	FamilyPrediction     string   `json:"family_prediction,omitempty"`
	FamilyPredictionName string   `json:"family_prediction_name,omitempty"`
	Probability          *float64 `json:"probability,omitempty"`
	// MatchProbability family 模式为与请求模型同家族候选概率之和（上限 1）；exact 模式为 Top-1 概率。
	MatchProbability    *float64                     `json:"match_probability,omitempty"`
	RankingScore        *float64                     `json:"ranking_score,omitempty"`
	ExpectedModel       string                       `json:"expected_model,omitempty"`
	MatchMode           string                       `json:"match_mode"`
	ConfidenceThreshold int                          `json:"confidence_threshold"`
	Matched             bool                         `json:"matched"`
	UsedOutputs         int                          `json:"used_outputs"`
	DetectorBuiltAt     string                       `json:"detector_built_at,omitempty"`
	DetectorSHA256      string                       `json:"detector_sha256,omitempty"`
	Sequence            *IQFingerprintSequence       `json:"sequence,omitempty"`
	Candidates          []IQFingerprintCandidate     `json:"candidates,omitempty"`
	Challenges          []IQFingerprintChallengeStat `json:"challenges,omitempty"`
}

const (
	iqGroupSample   = "group_sample"
	iqAccountPatrol = "account_patrol"
)

func fingerprintRunMode(cfg *IQDetectionConfig, gid int64, override string) string {
	if override != "" {
		return override
	}
	return ResolveIQGroupBenchmarkSetting(cfg, gid, IQBenchmarkDubiasFingerprint).RunMode
}

func (s *IQDetectionService) SetDubiasDetector(d DubiasDetector) {
	s.detectorMu.Lock()
	defer s.detectorMu.Unlock()
	s.detector = d
	s.detectorExpires = time.Time{}
}

func (s *IQDetectionService) dubiasDetector(ctx context.Context, account *Account, model string) (DubiasDetector, error) {
	s.detectorMu.Lock()
	defer s.detectorMu.Unlock()
	if s.detector != nil && s.detectorExpires.IsZero() {
		return s.detector, nil
	}
	if account.IsSyntheticUITest() {
		return syntheticFingerprint(model), nil
	}
	if s.detector != nil && time.Now().Before(s.detectorExpires) {
		return s.detector, nil
	}
	opts := lmfpd.LoadOptions{TTL: 24 * time.Hour}
	if source := strings.TrimSpace(os.Getenv("DUBIAS_DATA_SOURCE")); source != "" {
		if strings.HasPrefix(source, "https://") || strings.HasPrefix(source, "http://") {
			source = strings.TrimRight(source, "/") + "/"
		}
		opts.Sources = []string{source}
	}
	if root, err := os.UserCacheDir(); err == nil {
		opts.Cache = filepath.Join(root, "sub2api", "lmfpd-data.bin")
	}
	d, err := lmfpd.Load(ctx, opts)
	if err != nil {
		return nil, err
	}
	s.detector = d
	s.detectorExpires = time.Now().Add(opts.TTL)
	return d, nil
}

// Synthetic UI accounts exercise the full round offline, including the challenge parser.
type syntheticFingerprint string

func (m syntheticFingerprint) Analyze(outputs []lmfpd.Output, _ bool) (*lmfpd.Analysis, error) {
	probability := 1.0
	analysis := &lmfpd.Analysis{Decision: "scored", Prediction: string(m), PredictionName: string(m), FamilyPrediction: fingerprintFamily(string(m)), Probability: &probability, UsedOutputs: len(outputs), Sequence: &lmfpd.Sequence{ModelLike: true}}
	for i, output := range outputs {
		n := len(lmfpd.ParseNumbers(output.Text))
		analysis.Diagnostics = append(analysis.Diagnostics, lmfpd.Diagnostic{Index: i, ParsedNumbers: n, Accepted: n == output.ExpectedCount})
	}
	return analysis, nil
}

func fingerprintSequenceText(expected, index int) string {
	parts := make([]string, expected)
	for i := range parts {
		parts[i] = strconv.Itoa(1 + (i*173+index*31)%355)
	}
	return strings.Join(parts, " ")
}

var fingerprintDateSuffix = regexp.MustCompile(`-(?:[0-9]{8}|[0-9]{4}-[0-9]{2}-[0-9]{2})$`)
var fingerprintVersion = regexp.MustCompile(`([0-9]+)-([0-9]+)`)

func normalizeFingerprintModel(raw string) string {
	name := strings.ToLower(strings.TrimSpace(raw))
	name = strings.TrimPrefix(strings.TrimPrefix(name, "openai/"), "anthropic/")
	name = strings.TrimSuffix(strings.TrimSuffix(name, ":free"), ":thinking")
	name = strings.ReplaceAll(strings.Join(strings.Fields(name), "-"), "_", "-")
	name = fingerprintDateSuffix.ReplaceAllString(name, "")
	return fingerprintVersion.ReplaceAllString(name, "${1}.${2}")
}

func fingerprintFamily(raw string) string {
	name := normalizeFingerprintModel(raw)
	prefix, _, _ := strings.Cut(name, "-")
	switch prefix {
	case "openai", "gpt", "o1", "o3", "o4", "codex":
		return "openai"
	case "claude", "gemini", "grok", "deepseek", "qwen", "minimax":
		return prefix
	case "glm", "chatglm", "zhipu":
		return "glm"
	case "moonshot", "kimi":
		return "kimi"
	}
	for _, family := range []string{"qwen", "glm", "chatglm", "gpt", "gemini", "claude"} {
		if suffix, ok := strings.CutPrefix(prefix, family); ok && len(suffix) > 0 && suffix[0] >= '0' && suffix[0] <= '9' {
			return fingerprintFamily(family)
		}
	}
	return ""
}

func MatchDubiasFingerprint(requestedModel, matchMode string, analysis *lmfpd.Analysis) bool {
	if analysis == nil || analysis.Decision == "not_model" || analysis.Decision == "unscorable" {
		return false
	}
	requested := normalizeFingerprintModel(requestedModel)
	exact := strings.EqualFold(matchMode, "exact")
	for _, candidate := range []string{analysis.Prediction, analysis.PredictionName} {
		name := normalizeFingerprintModel(candidate)
		if name != "" && (name == requested || (!exact && strings.HasPrefix(requested, name+"-"))) {
			return true
		}
	}
	family := fingerprintFamily(requested)
	return !exact && family != "" && (family == fingerprintFamily(analysis.FamilyPrediction) || family == fingerprintFamily(analysis.Prediction))
}

// The SDK returns the complete closed-set ranking. An absent family cannot be ruled out.
func fingerprintFamilyListed(model string, a *lmfpd.Analysis) bool {
	family := fingerprintFamily(model)
	if family == "" {
		return false
	}
	if len(a.Results) == 0 {
		return true
	}
	for _, item := range a.Results {
		if fingerprintFamily(item.Family) == family || fingerprintFamily(item.Model) == family {
			return true
		}
	}
	return false
}

// fingerprintMatchProbability family 模式：Results 中与请求模型同家族候选的概率之和（上限 1）；
// exact 模式或无法识别家族 / Results 无概率时回退 Top-1 概率。
func fingerprintMatchProbability(expected, matchMode string, a *lmfpd.Analysis) *float64 {
	if a == nil {
		return nil
	}
	top1 := func() *float64 {
		if a.Probability == nil {
			return nil
		}
		p := *a.Probability
		return &p
	}
	family := fingerprintFamily(expected)
	if strings.EqualFold(matchMode, "exact") || family == "" {
		return top1()
	}
	sum, anyProbability := 0.0, false
	for _, item := range a.Results {
		if item.Probability == nil {
			continue
		}
		anyProbability = true
		if fingerprintFamily(item.Family) == family || fingerprintFamily(item.Model) == family {
			sum += *item.Probability
		}
	}
	if !anyProbability {
		return top1()
	}
	sum = math.Min(1, math.Max(0, sum))
	return &sum
}

func gradeFingerprint(sample *IQDetectionSample, a *lmfpd.Analysis) {
	e := sample.FingerprintEval
	e.Decision = a.Decision
	e.Prediction, e.PredictionName = a.Prediction, a.PredictionName
	e.FamilyPrediction, e.FamilyPredictionName = a.FamilyPrediction, a.FamilyPredictionName
	e.Probability, e.RankingScore, e.UsedOutputs = a.Probability, a.RankingScore, a.UsedOutputs
	e.DetectorSHA256 = a.ModelVersion.BaseSHA256
	if a.Sequence != nil {
		seq := IQFingerprintSequence(*a.Sequence)
		e.Sequence = &seq
	}
	for _, item := range a.Results[:min(4, len(a.Results))] {
		e.Candidates = append(e.Candidates, IQFingerprintCandidate(item))
	}
	switch a.Decision {
	case "not_model":
		sample.Graded = true
		sample.Verdict = IQVerdictDegraded
		return
	case "partial", "scored":
		sample.Graded = true
	default:
		sample.Verdict = IQVerdictError
		sample.ErrorMessage = "Dubias: insufficient valid outputs"
		return
	}
	e.Matched = MatchDubiasFingerprint(e.ExpectedModel, e.MatchMode, a)
	e.MatchProbability = fingerprintMatchProbability(e.ExpectedModel, e.MatchMode, a)
	sample.OK = e.Matched
	sample.Verdict = IQVerdictWarning
	if e.Matched {
		sample.Score = 60
		if e.MatchProbability != nil {
			sample.Score = int(math.Round(*e.MatchProbability * 100))
		}
		if a.Decision == "scored" && e.MatchProbability != nil && *e.MatchProbability*100 >= float64(e.ConfidenceThreshold) {
			sample.Verdict = IQVerdictNormal
		}
	} else if !fingerprintFamilyListed(e.ExpectedModel, a) {
		sample.AnswerText = "参考库未覆盖请求模型系列"
		return
	} else if a.Decision == "scored" && e.Probability != nil && *e.Probability*100 >= float64(e.ConfidenceThreshold) {
		sample.Score = int(math.Round((1 - *e.Probability) * 100))
		sample.Verdict = IQVerdictDegraded
	}
	if sample.Verdict == IQVerdictWarning {
		sample.AnswerText = "置信度不足"
	}
}

type fingerprintReply struct {
	stat   IQFingerprintChallengeStat
	result *IQDetectionProbeResult
	err    error
}

func (s *IQDetectionService) probeChallenge(ctx context.Context, account Account, model, effort string, i int, c lmfpd.Challenge) (reply fingerprintReply) {
	started := time.Now()
	reply.stat = IQFingerprintChallengeStat{Index: i, ChallengeID: c.ID, ExpectedCount: c.ExpectedCount}
	defer func() {
		if recovered := recover(); recovered != nil {
			reply.err = errors.New("dubias challenge probe failed")
		}
		reply.stat.LatencyMs = max(1, int(time.Since(started).Milliseconds()))
		if reply.err != nil {
			reply.stat.ErrorMessage = iqProbeSafeText(reply.err.Error())
		}
	}()
	switch {
	case account.IsSyntheticUITest():
		reply.result = &IQDetectionProbeResult{Protocol: "synthetic", ResponseModel: model, AnswerText: fingerprintSequenceText(c.ExpectedCount, i), OutputTokens: c.ExpectedCount}
	case s.prober == nil:
		reply.err = errors.New("iq detection prober unavailable")
	default:
		reply.result, reply.err = s.prober.ProbeAccount(ctx, &account, model, effort, c.Prompt)
	}
	if reply.err == nil && (reply.result == nil || strings.TrimSpace(reply.result.AnswerText) == "") {
		reply.err = errors.New("empty Dubias reply")
	}
	return reply
}

func (s *IQDetectionService) probeDubiasAccount(ctx context.Context, account *Account, model, effort string, threshold int, matchMode string) (IQDetectionSample, error) {
	ctx, cancel := context.WithTimeout(ctx, IQDetectionDubiasProbeTimeout)
	defer cancel()
	started := time.Now()
	e := &IQDetectionFingerprintEval{Decision: "unscorable", ExpectedModel: model, ConfidenceThreshold: threshold, MatchMode: matchMode}
	sample := IQDetectionSample{AccountID: account.ID, AccountName: account.Name, AccountType: account.Type, RunIndex: 1, Verdict: IQVerdictError, FingerprintEval: e}
	challenges, err := lmfpd.GenerateChallenges(3)
	if err != nil {
		sample.ErrorMessage = err.Error()
		return sample, err
	}
	replies := make([]fingerprintReply, len(challenges))
	var eg errgroup.Group
	eg.SetLimit(3)
	for i, c := range challenges {
		eg.Go(func() error {
			replies[i] = s.probeChallenge(ctx, *account, model, effort, i, c)
			return nil
		})
	}
	_ = eg.Wait()
	sample.LatencyMs = max(1, int(time.Since(started).Milliseconds()))
	var outputs []lmfpd.Output
	var indexes []int
	var probeErr error
	for i, r := range replies {
		stat := r.stat
		if r.err != nil {
			// 过载优先（触发隔离），其次是模型不可用（跳过账号），最后是第一个普通错误。
			if probeErr == nil || isIQProbeOverload(r.err) || (!isIQProbeOverload(probeErr) && !isIQProbeModelUnavailable(probeErr) && isIQProbeModelUnavailable(r.err)) {
				probeErr = r.err
			}
		} else {
			res := r.result
			text := strings.TrimSpace(strings.ReplaceAll(res.AnswerText, "\x00", ""))
			nums := lmfpd.ParseNumbers(text)
			stat.ParsedNumbers = len(nums)
			stat.MinNumberAnomaly = len(nums) > 0 && slices.Min(nums) >= 200
			stat.Accepted = len(nums) >= max(80, int(math.Ceil(float64(stat.ExpectedCount)*0.55)))
			stat.TPS = computeSampleTPS(res.OutputTokens, res.ReasoningTokens, stat.LatencyMs)
			if text != "" {
				outputs = append(outputs, lmfpd.Output{Text: text, ExpectedCount: stat.ExpectedCount})
				indexes = append(indexes, i)
			}
			sample.InputTokens += res.InputTokens
			sample.OutputTokens += res.OutputTokens
			sample.ReasoningTokens += res.ReasoningTokens
			sample.Protocol = res.Protocol
			sample.ResponseModel = strings.ReplaceAll(res.ResponseModel, "\x00", "")
		}
		e.Challenges = append(e.Challenges, stat)
	}
	sample.TPS = computeSampleTPS(sample.OutputTokens, sample.ReasoningTokens, sample.LatencyMs)
	if len(outputs) == 0 {
		if probeErr == nil {
			probeErr = errors.New("no usable Dubias replies")
		}
		sample.ErrorMessage = iqProbeSafeText(probeErr.Error())
		return sample, probeErr
	}
	detector, err := s.dubiasDetector(ctx, account, model)
	if err != nil {
		sample.ErrorMessage = err.Error()
		return sample, err
	}
	if version, ok := detector.(interface{ BuiltAt() string }); ok {
		e.DetectorBuiltAt = version.BuiltAt()
	}
	analysis, err := detector.Analyze(outputs, false)
	if err == nil && analysis == nil {
		err = errors.New("missing Dubias analysis")
	}
	if err != nil {
		sample.ErrorMessage = err.Error()
		return sample, err
	}
	for _, diag := range analysis.Diagnostics {
		if diag.Index >= 0 && diag.Index < len(indexes) {
			e.Challenges[indexes[diag.Index]].Accepted = diag.Accepted
		}
	}
	gradeFingerprint(&sample, analysis)
	return sample, nil
}

// finishFingerprintRun 汇总指纹样本：n=0→error；无匹配且有 degraded→degraded；
// 无 degraded 且匹配率 ≥ passRatio%→normal；否则 warning。
func finishFingerprintRun(run *IQDetectionRun, passRatio int) {
	run.TestsCount = len(run.Samples)
	var failed int
	for _, sample := range run.Samples {
		if !sample.Graded {
			if run.ErrorMessage == "" {
				run.ErrorMessage = sample.ErrorMessage
			}
			continue
		}
		run.GradedCount++
		if sample.OK {
			run.CorrectCount++
		}
		switch sample.Verdict {
		case IQVerdictDegraded:
			failed++
		}
		run.AvgScore += float64(sample.Score)
		run.AvgLatencyMs += sample.LatencyMs
		run.AvgTPS += sample.TPS
		run.AvgInputTokens += sample.InputTokens
		run.AvgOutputTokens += sample.OutputTokens
		run.AvgReasoningTokens += sample.ReasoningTokens
		if run.ResponseModel == "" {
			run.ResponseModel = sample.ResponseModel
		}
		if run.AnswerPreview == "" {
			run.AnswerPreview = sample.AnswerText
		}
	}
	n := run.GradedCount
	switch {
	case n == 0:
		run.Verdict = IQVerdictError
	case run.CorrectCount == 0 && failed > 0:
		run.Verdict = IQVerdictDegraded
	case failed == 0 && run.CorrectCount*100 >= passRatio*n:
		run.Verdict = IQVerdictNormal
	default:
		run.Verdict = IQVerdictWarning
	}
	if n > 0 {
		run.AvgScore = math.Round(run.AvgScore/float64(n)*10) / 10
		run.AvgLatencyMs /= n
		run.AvgTPS = math.Round(run.AvgTPS/float64(n)*10) / 10
		run.AvgInputTokens /= n
		run.AvgOutputTokens /= n
		run.AvgReasoningTokens /= n
	}
	run.CompletedAt = time.Now()
	run.CreatedAt = run.CompletedAt
}

// Read newest first. A patrol omitting an account does not change that account's streak.
func (s *IQDetectionService) fingerprintStreaks(ctx context.Context, run *IQDetectionRun, cfg *IQDetectionConfig) map[int64]int {
	if !cfg.AutoQuarantineEnabled || cfg.FingerprintFailStreak <= 1 {
		return nil
	}
	history, _, err := s.repo.ListRuns(ctx, IQDetectionRunFilter{GroupID: run.GroupID, BenchmarkType: run.BenchmarkType, Model: run.RequestedModel, Page: 1, PageSize: IQDetectionMaxRetentionPerGroup})
	if err != nil {
		logger.LegacyPrintf("service.iq_detection", "read fingerprint history: %v", err)
		return nil
	}
	counts := map[int64]int{}
	done := map[int64]bool{}
	for _, previous := range history {
		if previous.TriggerType == IQDetectionTriggerQuarantineRecheck {
			continue
		}
		for _, sample := range previous.Samples {
			if done[sample.AccountID] {
				continue
			}
			e := sample.FingerprintEval
			if previous.RequestedModel != run.RequestedModel || sample.Verdict != IQVerdictDegraded || e == nil || e.Quarantined || e.MatchMode != cfg.FingerprintMatchMode || e.ConfidenceThreshold != cfg.FingerprintConfidenceThreshold {
				done[sample.AccountID] = true
				continue
			}
			counts[sample.AccountID]++
		}
	}
	return counts
}

// iqDubiasAccountResult 单个账号的指纹探测结果：attempted=false 表示复核后被排除（未发起探测）。
type iqDubiasAccountResult struct {
	sample           IQDetectionSample
	err              error
	attempted        bool
	modelUnavailable bool
}

func (s *IQDetectionService) probeDubiasGroup(ctx context.Context, cfg *IQDetectionConfig, group *Group, eligible []Account, run IQDetectionRun, accountIDs []int64) IQDetectionRun {
	if run.RunMode != iqGroupSample && len(accountIDs) > 0 {
		selected := make(map[int64]bool, len(accountIDs))
		for _, id := range accountIDs {
			selected[id] = true
		}
		eligible = slices.DeleteFunc(eligible, func(a Account) bool { return !selected[a.ID] })
	}
	if len(eligible) == 0 {
		run.ErrorMessage = "no eligible accounts selected"
	}
	streaks := s.fingerprintStreaks(ctx, &run, cfg)
	ctx = withOpenAIQuotaAutoPauseSettings(ctx, s.settings.GetOpenAIQuotaAutoPauseSettings(ctx))
	thresholds := s.settings.GetAccountSchedulingThresholds(ctx)
	var moves sync.Mutex

	probe := func(index int, account Account) iqDubiasAccountResult {
		if cfg.AutoQuarantineEnabled {
			current, err := s.accountRepo.GetByID(ctx, account.ID)
			if err != nil {
				return iqDubiasAccountResult{attempted: true, err: err,
					sample: IQDetectionSample{RunIndex: index + 1, AccountID: account.ID, Verdict: IQVerdictError, ErrorMessage: err.Error()}}
			}
			if current == nil || current.Platform != group.Platform || !s.accountBelongsToEffectiveIQGroup(ctx, current, group.ID) ||
				!IQDetectionAccountAvailable(ctx, current, group, thresholds) || !current.IsModelSupported(run.RequestedModel) {
				return iqDubiasAccountResult{}
			}
			account = *current
		}
		sample, err := s.probeDubiasAccount(ctx, &account, run.RequestedModel, run.ReasoningEffort, cfg.FingerprintConfidenceThreshold, cfg.FingerprintMatchMode)
		if isIQProbeModelUnavailable(err) {
			// 模型在该账号上不可用：丢弃样本，不计分母，不触发隔离。
			return iqDubiasAccountResult{attempted: true, modelUnavailable: true}
		}
		if isIQProbeOverload(err) || (sample.Verdict == IQVerdictDegraded && streaks[account.ID]+1 >= cfg.FingerprintFailStreak) {
			moves.Lock()
			sample.FingerprintEval.Quarantined = s.quarantineIQSample(ctx, cfg, &run, sample, err)
			moves.Unlock()
		}
		return iqDubiasAccountResult{sample: sample, err: err, attempted: true}
	}

	results := make([]iqDubiasAccountResult, len(eligible))
	if run.RunMode == iqGroupSample {
		// 整组抽样：依次尝试候选账号，直到拿到一个有效样本（模型不可用 / 已被移出的账号跳过）。
		for i, account := range eligible {
			if ctx.Err() != nil {
				break
			}
			results[i] = probe(i, account)
			if results[i].attempted && !results[i].modelUnavailable {
				break
			}
		}
	} else {
		var eg errgroup.Group
		eg.SetLimit(3)
		for i, account := range eligible {
			if ctx.Err() != nil {
				break
			}
			eg.Go(func() error {
				if ctx.Err() != nil {
					return nil
				}
				results[i] = probe(i, account)
				return nil
			})
		}
		_ = eg.Wait()
	}

	var modelUnavailable, otherDrops int
	for i, result := range results {
		switch {
		case result.modelUnavailable:
			modelUnavailable++
		case result.attempted && result.sample.RunIndex > 0:
			sample := result.sample
			sample.RunIndex = len(run.Samples) + 1
			run.Samples = append(run.Samples, sample)
		case i < len(eligible) && !result.attempted && (run.RunMode != iqGroupSample || len(run.Samples) == 0):
			otherDrops++
		}
	}
	if len(run.Samples) == 0 {
		if modelUnavailable > 0 && otherDrops == 0 && run.ErrorMessage == "" && ctx.Err() == nil {
			run.Skipped = true
			run.ErrorMessage = "模型 " + run.RequestedModel + " 在全部候选账号上不可用"
		} else if run.ErrorMessage == "" {
			if modelUnavailable > 0 {
				run.ErrorMessage = "模型 " + run.RequestedModel + " 在部分候选账号上不可用，其余候选账号已移组或暂停调度"
			} else {
				run.ErrorMessage = "候选账号已移组或暂停调度"
			}
		}
	}
	finishFingerprintRun(&run, cfg.FingerprintPassRatio)
	return run
}
