package service

import (
	"context"
	"encoding/json"
	"errors"
	"sync/atomic"
	"testing"
	"time"

	lmfpd "github.com/Ikaleio/dubias/sdk/go"
	"github.com/stretchr/testify/require"
)

type iqTestDetector struct{}

func (iqTestDetector) BuiltAt() string { return "test-build" }
func (iqTestDetector) Analyze(outputs []lmfpd.Output, strict bool) (*lmfpd.Analysis, error) {
	if strict || len(outputs) == 0 {
		return nil, errors.New("unexpected detector input")
	}
	p := 0.9
	return &lmfpd.Analysis{Decision: "scored", Prediction: outputs[0].Text, Probability: &p, UsedOutputs: len(outputs),
		ModelVersion: lmfpd.ModelVersion{BaseSHA256: "test-digest"}, Sequence: &lmfpd.Sequence{ModelLike: true},
		Results: []lmfpd.AnalysisResult{{Model: "gpt-5.4"}, {Model: "claude"}, {Model: "qwen"}, {Model: "gemini"}, {Model: "grok"}}}, nil
}

func TestDubiasModelMatching(t *testing.T) {
	for _, tc := range []struct {
		request, prediction string
		exact, family       bool
	}{
		{"anthropic/claude-sonnet-4-5-20250929:thinking", "Claude Sonnet 4.5", true, true},
		{"claude-haiku-4.5", "claude-haiku-4-5-20251001", true, true},
		{"openai/gpt-5-4:free", "gpt-5.4", true, true},
		{"gpt-5.4-2026-03-05", "gpt-5.4", true, true},
		{"gpt-5.4-pro", "gpt-5.4", false, true},
		{"o3-pro", "o3", false, true},
		{"gpt-4o-mini", "gpt-4o", false, true},
		{"gpt-5.40", "gpt-5.4", false, true}, {"o3-mini", "gpt-5.4", false, true},
		{"chatglm-4", "zhipu", false, true}, {"moonshot-v1", "kimi", false, true},
		{"claude-sonnet-4-5", "gpt-5.4", false, false}, {"unknown", "gemini", false, false},
	} {
		a := &lmfpd.Analysis{Prediction: tc.prediction}
		require.Equal(t, tc.exact, MatchDubiasFingerprint(tc.request, "exact", a), tc.request)
		require.Equal(t, tc.family, MatchDubiasFingerprint(tc.request, "family", a), tc.request)
	}
}

func TestDubiasGrading(t *testing.T) {
	high, low := 0.9, 0.5
	for _, tc := range []struct {
		model, prediction, decision string
		probability                 *float64
		verdict                     string
		score                       int
		ok                          bool
		runVerdict                  string
	}{
		{"gpt-5", "gpt-4", "scored", &high, IQVerdictNormal, 90, true, IQVerdictNormal},
		// 匹配但置信度不足的样本仍计入匹配率：单样本 100% ≥ 80% 且无 degraded → run normal。
		{"gpt-5", "gpt-5", "partial", nil, IQVerdictWarning, 60, true, IQVerdictNormal},
		{"gpt-5", "gpt-5", "scored", &low, IQVerdictWarning, 50, true, IQVerdictNormal},
		{"gpt-5", "claude", "partial", nil, IQVerdictWarning, 0, false, IQVerdictWarning},
		{"gpt-5", "claude", "scored", &low, IQVerdictWarning, 0, false, IQVerdictWarning},
		{"gpt-5", "claude", "scored", &high, IQVerdictDegraded, 10, false, IQVerdictDegraded},
		{"unknown", "claude", "scored", &high, IQVerdictWarning, 0, false, IQVerdictWarning},
		{"unknown", "", "not_model", nil, IQVerdictDegraded, 0, false, IQVerdictDegraded},
		{"gpt-5", "", "unscorable", nil, IQVerdictError, 0, false, IQVerdictError},
	} {
		sample := IQDetectionSample{FingerprintEval: &IQDetectionFingerprintEval{ExpectedModel: tc.model, MatchMode: "family", ConfidenceThreshold: 75}}
		gradeFingerprint(&sample, &lmfpd.Analysis{Decision: tc.decision, Probability: tc.probability, Prediction: tc.prediction})
		require.Equal(t, tc.ok, sample.OK)
		require.Equal(t, tc.score, sample.Score)
		require.Equal(t, tc.verdict, sample.Verdict)
		run := IQDetectionRun{Samples: []IQDetectionSample{sample}}
		finishFingerprintRun(&run, IQDetectionDefaultFingerprintPassRatio)
		require.Equal(t, tc.runVerdict, run.Verdict)
	}

	sample := IQDetectionSample{FingerprintEval: &IQDetectionFingerprintEval{
		ExpectedModel: "gpt-5.4-pro", MatchMode: "exact", ConfidenceThreshold: 75,
	}}
	gradeFingerprint(&sample, &lmfpd.Analysis{Decision: "scored", Probability: &high, Prediction: "gpt-5.4"})
	require.False(t, sample.OK)
	require.Equal(t, IQVerdictDegraded, sample.Verdict)
}

func TestDubiasPatrolStreaksAndPublicScope(t *testing.T) {
	ctx := context.Background()
	repo := &iqQuarantineRepoStub{iqDetectionRepoMemoryStub: newIQDetectionRepoMemoryStub()}
	repo.cfg.GroupIDs = []int64{10}
	repo.cfg.GroupQuarantineGroups = map[int64]int64{10: 20}
	repo.cfg.AutoQuarantineEnabled = true
	repo.cfg.FingerprintFailStreak = 2
	repo.cfg.Model = "gpt-5.4"
	repo.cfg.BenchmarkTypes = []string{IQBenchmarkDubiasFingerprint}
	group := Group{ID: 10, Platform: PlatformOpenAI, Status: StatusActive}
	accounts := &iqDetectionAccountRepoStub{byGroup: map[int64][]Account{}}
	for i := 1; i <= 21; i++ {
		accounts.byGroup[10] = append(accounts.byGroup[10], Account{ID: int64(i), Priority: i, Platform: PlatformOpenAI, Type: AccountTypeOAuth, Status: StatusActive, Schedulable: true})
	}
	var calls atomic.Int64
	prober := &iqDetectionProberStub{fn: func(_ context.Context, a *Account, model, effort, prompt string) (*IQDetectionProbeResult, error) {
		calls.Add(1)
		if a.ID < 3 {
			model = "claude"
		}
		return &IQDetectionProbeResult{AnswerText: model, OutputTokens: 250}, nil
	}}
	svc := NewIQDetectionService(repo, &iqDetectionGroupRepoStub{groups: map[int64]*Group{10: &group}}, accounts, prober)
	svc.SetDubiasDetector(iqTestDetector{})
	res, err := svc.RunNow(ctx, IQDetectionRunNowInput{})
	require.NoError(t, err)
	run := res.Runs[0]
	require.Equal(t, iqAccountPatrol, run.RunMode)
	require.Len(t, run.Samples, 21)
	require.EqualValues(t, 63, calls.Load())
	require.Equal(t, IQVerdictWarning, run.Verdict)
	require.Empty(t, repo.actions)
	e := run.Samples[0].FingerprintEval
	require.Len(t, e.Challenges, 3)
	require.Len(t, e.Candidates, 4)
	require.Equal(t, "test-build", e.DetectorBuiltAt)
	require.Equal(t, "test-digest", e.DetectorSHA256)
	res, err = svc.RunNow(ctx, IQDetectionRunNowInput{RunMode: iqAccountPatrol, AccountIDs: []int64{2, 2, 99}})
	require.NoError(t, err)
	require.Len(t, res.Runs[0].Samples, 1)
	require.Len(t, repo.actions, 1)
	require.EqualValues(t, 2, repo.actions[0].AccountID)
	require.Equal(t, IQQuarantineFingerprint, repo.actions[0].TriggerReason)
	res, err = svc.RunNow(ctx, IQDetectionRunNowInput{RunMode: iqGroupSample})
	require.NoError(t, err)
	require.Equal(t, 1, res.Runs[0].TestsCount)
	require.EqualValues(t, 1, res.Runs[0].Samples[0].AccountID)
	_, err = svc.RunNow(ctx, IQDetectionRunNowInput{RunMode: iqGroupSample, AccountIDs: []int64{1}})
	require.ErrorIs(t, err, ErrIQDetectionInvalidConfig)
	repo.cfg.UserVisible = true
	repo.cfg.GroupIDs = []int64{10, 20}
	repo.cfg.GroupUserVisible = map[int64]bool{20: false}
	repo.cfg.GroupIntervals = map[int64]int{10: 5}
	allowed := []Group{group, {ID: 20}}
	overview, err := svc.GetPublicOverview(ctx, allowed)
	require.NoError(t, err)
	require.Len(t, overview.Groups, 1)
	require.Equal(t, 5, overview.Groups[0].IntervalMinutes)
	require.Equal(t, iqAccountPatrol, overview.Groups[0].FingerprintMode)
	requireIQDetectionNoHiddenFields(t, overview)
	public := ToIQDetectionPublicRun(&run)
	// warning 的 run 不视为匹配；预测取已评分样本多数，置信度为平均值，通过率 = 19/21。
	require.False(t, *public.FingerprintMatched)
	require.Equal(t, "gpt-5.4", public.FingerprintPrediction)
	require.InDelta(t, 0.9, *public.FingerprintProbability, 1e-9)
	require.InDelta(t, 19.0/21.0, *public.FingerprintPassRate, 1e-9)
	require.Equal(t, "scored", public.FingerprintDecision)
	data, err := json.Marshal(public)
	require.NoError(t, err)
	require.NotContains(t, string(data), "quarantine")
	require.NotContains(t, string(data), "challenges")
	_, _, err = svc.ListPublicRuns(ctx, allowed, IQDetectionRunFilter{GroupID: 20})
	require.ErrorIs(t, err, ErrIQDetectionGroupNotVisible)
}

func TestDubiasConcurrentChallengesAndErrors(t *testing.T) {
	for _, failure := range []error{nil, context.DeadlineExceeded, formatIQProbeHTTPError("test", 503, nil)} {
		var calls atomic.Int32
		ready := make(chan struct{})
		ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
		svc := NewIQDetectionService(nil, nil, nil, &iqDetectionProberStub{fn: func(ctx context.Context, _ *Account, _, _, _ string) (*IQDetectionProbeResult, error) {
			if calls.Add(1) == 3 {
				close(ready)
			}
			select {
			case <-ctx.Done():
				return nil, ctx.Err()
			case <-ready:
				return &IQDetectionProbeResult{AnswerText: "gpt-5.4"}, failure
			}
		}})
		svc.SetDubiasDetector(iqTestDetector{})
		sample, err := svc.probeDubiasAccount(ctx, &Account{ID: 3}, "gpt-5.4", "medium", 75, "family")
		cancel()
		require.EqualValues(t, 3, calls.Load())
		require.Equal(t, failure == nil, sample.Graded)
		require.Equal(t, isIQProbeOverload(failure), isIQProbeOverload(err))
		require.Len(t, sample.FingerprintEval.Challenges, 3)
		if failure != nil {
			require.ErrorIs(t, err, failure)
			require.Equal(t, IQVerdictError, sample.Verdict)
		} else {
			require.NoError(t, err)
			require.Equal(t, IQVerdictNormal, sample.Verdict)
		}
	}
}
