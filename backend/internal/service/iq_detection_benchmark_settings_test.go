package service

import (
	"context"
	"errors"
	"strings"
	"sync"
	"testing"
	"time"

	lmfpd "github.com/Ikaleio/dubias/sdk/go"
	"github.com/stretchr/testify/require"
)

func iqSettingsTestFloat(v float64) *float64 { return &v }

func TestIQGroupBenchmarkSettings_LegacyDerivationFullView(t *testing.T) {
	repo := newIQDetectionRepoMemoryStub()
	repo.cfg.GroupIDs = []int64{10, 20}
	repo.cfg.GroupBenchmarks = map[int64][]string{10: {IQBenchmarkDubiasFingerprint, IQBenchmarkCandyLogic}}
	repo.cfg.GroupModels = map[int64]string{10: "gpt-x"}
	repo.cfg.GroupIntervals = map[int64]int{10: 30}
	repo.cfg.GroupFingerprintModes = map[int64]string{10: iqGroupSample}
	repo.cfg.TestsPerGroup = 3
	repo.cfg.IntervalMinutes = 60
	repo.cfg.ReasoningEffort = "high"
	repo.cfg.BenchmarkEfforts = map[string]string{IQBenchmarkDubiasFingerprint: "low"}
	svc := NewIQDetectionService(repo, nil, nil, nil)

	cfg, err := svc.GetConfig(context.Background())
	require.NoError(t, err)
	require.Equal(t, map[int64]map[string]IQGroupBenchmarkSetting{
		10: {
			IQBenchmarkCandyLogic:        {Enabled: true, Models: []string{"gpt-x"}, IntervalMinutes: 30, TestsPerGroup: 3},
			IQBenchmarkPelicanSVG:        {Enabled: false, Models: []string{"gpt-x"}, IntervalMinutes: 30},
			IQBenchmarkDubiasFingerprint: {Enabled: true, Models: []string{"gpt-x"}, IntervalMinutes: 30, RunMode: iqGroupSample},
		},
		// 无分组级覆写：回退全局题型（candy）与全局 interval。
		20: {
			IQBenchmarkCandyLogic:        {Enabled: true, Models: []string{}, IntervalMinutes: 60, TestsPerGroup: 3},
			IQBenchmarkPelicanSVG:        {Enabled: false, Models: []string{}, IntervalMinutes: 60},
			IQBenchmarkDubiasFingerprint: {Enabled: false, Models: []string{}, IntervalMinutes: 60, RunMode: iqAccountPatrol},
		},
	}, cfg.GroupBenchmarkSettings)
	require.Equal(t, map[string]string{
		IQBenchmarkCandyLogic:        "high",
		IQBenchmarkPelicanSVG:        "high",
		IQBenchmarkDubiasFingerprint: "low",
	}, cfg.BenchmarkEfforts)
	require.Equal(t, IQDetectionDefaultFingerprintPassRatio, cfg.FingerprintPassRatio)
	require.NotNil(t, cfg.GroupBenchmarkLastScheduledAt)
}

func TestIQGroupBenchmarkSettings_UpdateValidatesAndSyncsLegacyFields(t *testing.T) {
	ctx := context.Background()
	repo := newIQDetectionRepoMemoryStub()
	groupRepo := &iqDetectionGroupRepoStub{groups: map[int64]*Group{
		10: {ID: 10, Name: "g10", Platform: PlatformOpenAI, Status: StatusActive},
		20: {ID: 20, Name: "g20", Platform: PlatformAnthropic, Status: StatusActive},
	}}
	svc := NewIQDetectionService(repo, groupRepo, nil, nil)
	base := func() IQDetectionConfig {
		return IQDetectionConfig{
			Enabled:         true,
			IntervalMinutes: 60,
			GroupIDs:        []int64{10, 20},
			TestsPerGroup:   2,
			GroupBenchmarkSettings: map[int64]map[string]IQGroupBenchmarkSetting{
				10: {
					IQBenchmarkCandyLogic:        {Enabled: true, Models: []string{" m1 ", "m2", "m1"}, IntervalMinutes: 30, TestsPerGroup: 4},
					IQBenchmarkPelicanSVG:        {Enabled: false, Models: []string{}, IntervalMinutes: 0, TestsPerGroup: 3},
					IQBenchmarkDubiasFingerprint: {Enabled: true, Models: []string{"m3"}, IntervalMinutes: 15, RunMode: iqGroupSample},
				},
				20: {
					IQBenchmarkCandyLogic:        {Enabled: false},
					IQBenchmarkPelicanSVG:        {Enabled: true, IntervalMinutes: 0},
					IQBenchmarkDubiasFingerprint: {Enabled: false},
				},
				99: {IQBenchmarkCandyLogic: {Enabled: true}},
			},
			BenchmarkEfforts:     map[string]string{IQBenchmarkCandyLogic: "HIGH", IQBenchmarkPelicanSVG: ""},
			FingerprintPassRatio: 90,
		}
	}

	updated, err := svc.UpdateConfig(ctx, base(), 1, 1)
	require.NoError(t, err)
	require.Equal(t, map[int64][]string{10: {IQBenchmarkCandyLogic, IQBenchmarkDubiasFingerprint}, 20: {IQBenchmarkPelicanSVG}}, updated.GroupBenchmarks)
	require.Equal(t, "m1", updated.GroupModels[10])
	require.Equal(t, DefaultIQDetectionModelForPlatform(PlatformAnthropic), updated.GroupModels[20])
	require.Equal(t, map[int64]int{10: 15, 20: 0}, updated.GroupIntervals)
	require.Equal(t, iqGroupSample, updated.GroupFingerprintModes[10])
	require.Equal(t, []string{IQBenchmarkCandyLogic, IQBenchmarkPelicanSVG, IQBenchmarkDubiasFingerprint}, updated.BenchmarkTypes)
	require.Equal(t, 90, updated.FingerprintPassRatio)
	require.NotContains(t, updated.GroupBenchmarkSettings, int64(99))
	candy := updated.GroupBenchmarkSettings[10][IQBenchmarkCandyLogic]
	require.Equal(t, []string{"m1", "m2"}, candy.Models)
	require.Equal(t, 4, candy.TestsPerGroup)
	require.Zero(t, updated.GroupBenchmarkSettings[10][IQBenchmarkPelicanSVG].TestsPerGroup)
	require.Equal(t, "high", updated.BenchmarkEfforts[IQBenchmarkCandyLogic])
	// 缺省题型强度回退全局 reasoning_effort。
	require.Equal(t, IQDetectionDefaultEffort, updated.BenchmarkEfforts[IQBenchmarkPelicanSVG])
	require.Equal(t, map[string]string{IQBenchmarkCandyLogic: "high"}, repo.cfg.BenchmarkEfforts)

	for name, mutate := range map[string]func(*IQDetectionConfig){
		"all disabled": func(c *IQDetectionConfig) {
			c.GroupBenchmarkSettings[20] = map[string]IQGroupBenchmarkSetting{IQBenchmarkPelicanSVG: {Enabled: false}, IQBenchmarkCandyLogic: {}, IQBenchmarkDubiasFingerprint: {}}
		},
		"bad interval": func(c *IQDetectionConfig) {
			s := c.GroupBenchmarkSettings[10][IQBenchmarkCandyLogic]
			s.IntervalMinutes = 7
			c.GroupBenchmarkSettings[10][IQBenchmarkCandyLogic] = s
		},
		"bad tests": func(c *IQDetectionConfig) {
			s := c.GroupBenchmarkSettings[10][IQBenchmarkCandyLogic]
			s.TestsPerGroup = 6
			c.GroupBenchmarkSettings[10][IQBenchmarkCandyLogic] = s
		},
		"bad run mode": func(c *IQDetectionConfig) {
			s := c.GroupBenchmarkSettings[10][IQBenchmarkDubiasFingerprint]
			s.RunMode = "bogus"
			c.GroupBenchmarkSettings[10][IQBenchmarkDubiasFingerprint] = s
		},
		"too many models": func(c *IQDetectionConfig) {
			s := c.GroupBenchmarkSettings[10][IQBenchmarkCandyLogic]
			s.Models = nil
			for i := 0; i < IQDetectionMaxModelsPerBenchmark+1; i++ {
				s.Models = append(s.Models, "m"+strings.Repeat("x", i+1))
			}
			c.GroupBenchmarkSettings[10][IQBenchmarkCandyLogic] = s
		},
		"long model": func(c *IQDetectionConfig) {
			s := c.GroupBenchmarkSettings[10][IQBenchmarkCandyLogic]
			s.Models = []string{strings.Repeat("m", 129)}
			c.GroupBenchmarkSettings[10][IQBenchmarkCandyLogic] = s
		},
		"bad benchmark key": func(c *IQDetectionConfig) {
			c.GroupBenchmarkSettings[10]["bogus"] = IQGroupBenchmarkSetting{Enabled: true}
		},
		"bad effort":     func(c *IQDetectionConfig) { c.BenchmarkEfforts = map[string]string{IQBenchmarkCandyLogic: "ultra"} },
		"bad effort key": func(c *IQDetectionConfig) { c.BenchmarkEfforts = map[string]string{"bogus": "low"} },
		"pass ratio":     func(c *IQDetectionConfig) { c.FingerprintPassRatio = 101 },
	} {
		t.Run(name, func(t *testing.T) {
			input := base()
			mutate(&input)
			_, err := svc.UpdateConfig(ctx, input, updated.Version, 1)
			require.ErrorIs(t, err, ErrIQDetectionInvalidConfig)
		})
	}
}

func TestIQGroupBenchmarkSettings_MergeLegacyClientUpdate(t *testing.T) {
	cur := DefaultIQDetectionConfig()
	cur.GroupIDs = []int64{10}
	cur.GroupBenchmarks = map[int64][]string{10: {IQBenchmarkCandyLogic}}
	cur.GroupModels = map[int64]string{10: "m1"}
	cur.GroupIntervals = map[int64]int{10: 30}
	cur.GroupBenchmarkSettings = map[int64]map[string]IQGroupBenchmarkSetting{10: {
		IQBenchmarkCandyLogic: {Enabled: true, Models: []string{"m1", "m2"}, IntervalMinutes: 30, TestsPerGroup: 1},
	}}

	// 旧客户端原样回传旧字段 -> 保留多模型设置。
	input := cur
	merged := MergeLegacyIQGroupBenchmarkSettings(&cur, &input)
	require.Equal(t, []string{"m1", "m2"}, merged[10][IQBenchmarkCandyLogic].Models)

	// 旧客户端修改分组 interval -> 该题型按旧字段重新推导。
	input.GroupIntervals = map[int64]int{10: 60}
	merged = MergeLegacyIQGroupBenchmarkSettings(&cur, &input)
	require.Equal(t, []string{"m1"}, merged[10][IQBenchmarkCandyLogic].Models)
	require.Equal(t, 60, merged[10][IQBenchmarkCandyLogic].IntervalMinutes)
}

func TestIQGroupBenchmarkSettings_ComputeDueTasks(t *testing.T) {
	start := time.Date(2026, 12, 28, 1, 0, 0, 0, time.UTC)
	cfg := DefaultIQDetectionConfig()
	cfg.Enabled = true
	cfg.GroupIDs = []int64{10, 20, 30}
	cfg.LastScheduledAt = &start
	cfg.GroupBenchmarkSettings = map[int64]map[string]IQGroupBenchmarkSetting{
		10: {
			IQBenchmarkCandyLogic:        {Enabled: true, IntervalMinutes: 5},
			IQBenchmarkPelicanSVG:        {Enabled: false, IntervalMinutes: 5},
			IQBenchmarkDubiasFingerprint: {Enabled: true, IntervalMinutes: 60},
		},
		20: {IQBenchmarkCandyLogic: {Enabled: true, IntervalMinutes: 0}},
		30: {IQBenchmarkCandyLogic: {Enabled: true, IntervalMinutes: 15}},
	}
	cfg.GroupLastScheduledAt = map[int64]time.Time{30: start.Add(-10 * time.Minute)}
	cfg.GroupBenchmarkLastScheduledAt = map[string]time.Time{"99:candy_logic": start, "garbage": start}

	tick := func(minutes int) []IQScheduledTask {
		tasks, last, _ := ComputeDueIQScheduledTasks(&cfg, start.Add(time.Duration(minutes)*time.Minute))
		cfg.GroupBenchmarkLastScheduledAt = last
		if len(tasks) > 0 {
			now := start.Add(time.Duration(minutes) * time.Minute)
			cfg.LastScheduledAt = &now
		}
		return tasks
	}
	key := func(gid int64, bt string) IQScheduledTask { return IQScheduledTask{GroupID: gid, BenchmarkType: bt} }

	require.Empty(t, tick(4))
	// 冻结回退值，并清理已移除分组 / 非法 key。
	require.Equal(t, start, cfg.GroupBenchmarkLastScheduledAt["10:candy_logic"])
	require.Equal(t, start, cfg.GroupBenchmarkLastScheduledAt["10:dubias_fingerprint"])
	require.Equal(t, start.Add(-10*time.Minute), cfg.GroupBenchmarkLastScheduledAt["30:candy_logic"])
	require.NotContains(t, cfg.GroupBenchmarkLastScheduledAt, "99:candy_logic")
	require.NotContains(t, cfg.GroupBenchmarkLastScheduledAt, "20:candy_logic")

	require.Equal(t, []IQScheduledTask{key(10, IQBenchmarkCandyLogic), key(30, IQBenchmarkCandyLogic)}, tick(5))
	require.Empty(t, tick(6))
	require.Equal(t, []IQScheduledTask{key(10, IQBenchmarkCandyLogic)}, tick(10))
	// last_scheduled_at 被推进后，慢频的 dubias 仍按冻结的 start 计时。
	require.Equal(t, []IQScheduledTask{key(10, IQBenchmarkCandyLogic), key(10, IQBenchmarkDubiasFingerprint), key(30, IQBenchmarkCandyLogic)}, tick(60))

	// 无任何历史记录时立即到期；全局开关关闭时不产生任务。
	fresh := DefaultIQDetectionConfig()
	fresh.Enabled = true
	fresh.GroupIDs = []int64{10}
	tasks, _, changed := ComputeDueIQScheduledTasks(&fresh, start)
	require.True(t, changed)
	require.Equal(t, []IQScheduledTask{key(10, IQBenchmarkCandyLogic)}, tasks)
	fresh.Enabled = false
	tasks, _, _ = ComputeDueIQScheduledTasks(&fresh, start)
	require.Empty(t, tasks)
}

func TestIQGroupBenchmarkSettings_ScheduledPatrolUsesPerTaskSettings(t *testing.T) {
	ctx := context.Background()
	repo := newIQDetectionRepoMemoryStub()
	repo.cfg.Enabled = true
	repo.cfg.GroupIDs = []int64{10}
	repo.cfg.ReasoningEffort = "medium"
	repo.cfg.BenchmarkEfforts = map[string]string{IQBenchmarkCandyLogic: "xhigh"}
	repo.cfg.GroupBenchmarkSettings = map[int64]map[string]IQGroupBenchmarkSetting{10: {
		IQBenchmarkCandyLogic:        {Enabled: true, Models: []string{"m1", "m2"}, IntervalMinutes: 5, TestsPerGroup: 2},
		IQBenchmarkPelicanSVG:        {Enabled: true, IntervalMinutes: 0},
		IQBenchmarkDubiasFingerprint: {Enabled: false, IntervalMinutes: 5},
	}}
	groupRepo := &iqDetectionGroupRepoStub{groups: map[int64]*Group{10: {ID: 10, Name: "g", Platform: PlatformOpenAI, Status: StatusActive}}}
	accountRepo := &iqDetectionAccountRepoStub{byGroup: map[int64][]Account{10: {
		{ID: 1, Platform: PlatformOpenAI, Type: AccountTypeOAuth, Status: StatusActive, Schedulable: true},
	}}}
	var mu sync.Mutex
	calls := map[string]string{}
	prober := &iqDetectionProberStub{fn: func(_ context.Context, _ *Account, model, effort, prompt string) (*IQDetectionProbeResult, error) {
		mu.Lock()
		calls[model] = effort
		mu.Unlock()
		return &IQDetectionProbeResult{AnswerText: "21", ResponseModel: model}, nil
	}}
	svc := NewIQDetectionService(repo, groupRepo, accountRepo, prober)

	res, claimed, err := svc.RunScheduledPatrol(ctx, time.Now())
	require.NoError(t, err)
	require.True(t, claimed)
	require.Len(t, res.Runs, 2)
	models := []string{res.Runs[0].RequestedModel, res.Runs[1].RequestedModel}
	require.ElementsMatch(t, []string{"m1", "m2"}, models)
	for _, run := range res.Runs {
		require.Equal(t, IQBenchmarkCandyLogic, run.BenchmarkType)
		require.Equal(t, "xhigh", run.ReasoningEffort)
		require.Equal(t, 2, run.TestsCount)
	}
	require.Equal(t, map[string]string{"m1": "xhigh", "m2": "xhigh"}, calls)
	// interval=0 的 pelican 不被定时触发；同一分钟再次巡检不重复执行。
	_, claimed, err = svc.RunScheduledPatrol(ctx, time.Now())
	require.NoError(t, err)
	require.False(t, claimed)

	// 手动 run 不指定题型：只跑 enabled 题型（candy 两模型 + pelican 默认模型）。
	manual, err := svc.RunNow(ctx, IQDetectionRunNowInput{})
	require.NoError(t, err)
	require.Len(t, manual.Runs, 3)
	for _, run := range manual.Runs {
		require.NotEqual(t, IQBenchmarkDubiasFingerprint, run.BenchmarkType)
		if run.BenchmarkType == IQBenchmarkPelicanSVG {
			require.Equal(t, "medium", run.ReasoningEffort)
		}
	}
}

func TestIQProbeModelUnavailableClassification(t *testing.T) {
	for _, tc := range []struct {
		name string
		err  error
		want bool
	}{
		{"http 404", formatIQProbeHTTPError("api", 404, []byte(`{"error":{"message":"not here"}}`)), true},
		{"400 model_not_found", formatIQProbeHTTPError("api", 400, []byte(`{"error":{"code":"model_not_found","message":"x"}}`)), true},
		{"400 unsupported_model type", formatIQProbeHTTPError("api", 400, []byte(`{"error":{"type":"unsupported_model","message":"x"}}`)), true},
		{"400 codex plan gated", formatIQProbeHTTPError("api", 400, []byte(`{"detail":"The 'gpt-5.6-sol' model is not supported when using Codex with a ChatGPT account."}`)), true},
		{"400 other", formatIQProbeHTTPError("api", 400, []byte(`{"error":{"code":"invalid_request","message":"bad"}}`)), false},
		{"429 model_not_found code", formatIQProbeHTTPError("api", 429, []byte(`{"error":{"code":"model_not_found"}}`)), false},
		{"503", formatIQProbeHTTPError("api", 503, nil), false},
		{"plain", errors.New("HTTP 404 model not found"), false},
		{"nil", nil, false},
	} {
		require.Equal(t, tc.want, isIQProbeModelUnavailable(tc.err), tc.name)
	}
}

func TestIQDetection_ModelUnavailableAccountsAreSkipped(t *testing.T) {
	ctx := context.Background()
	notFound := formatIQProbeHTTPError("api", 404, []byte(`{"error":{"message":"model not found"}}`))
	newSvc := func(bad map[int64]bool, accounts []Account) (*IQDetectionService, *iqDetectionRepoMemoryStub) {
		repo := newIQDetectionRepoMemoryStub()
		repo.cfg.GroupIDs = []int64{10}
		repo.cfg.Model = "gpt-5.4"
		groupRepo := &iqDetectionGroupRepoStub{groups: map[int64]*Group{10: {ID: 10, Name: "g", Platform: PlatformOpenAI, Status: StatusActive}}}
		prober := &iqDetectionProberStub{fn: func(_ context.Context, a *Account, model, _, prompt string) (*IQDetectionProbeResult, error) {
			if bad[a.ID] {
				return nil, notFound
			}
			if prompt == IQDetectionCandyPrompt {
				return &IQDetectionProbeResult{AnswerText: "21"}, nil
			}
			return &IQDetectionProbeResult{AnswerText: model, OutputTokens: 250}, nil
		}}
		svc := NewIQDetectionService(repo, groupRepo, &iqDetectionAccountRepoStub{byGroup: map[int64][]Account{10: accounts}}, prober)
		svc.SetDubiasDetector(iqTestDetector{})
		return svc, repo
	}
	accounts := func(n int) []Account {
		out := make([]Account, 0, n)
		for i := 1; i <= n; i++ {
			out = append(out, Account{ID: int64(i), Priority: i, Platform: PlatformOpenAI, Type: AccountTypeOAuth, Status: StatusActive, Schedulable: true})
		}
		return out
	}

	t.Run("candy skips 404 account", func(t *testing.T) {
		svc, repo := newSvc(map[int64]bool{1: true}, accounts(2))
		res, err := svc.RunNow(ctx, IQDetectionRunNowInput{BenchmarkType: IQBenchmarkCandyLogic, TestsPerGroup: 2})
		require.NoError(t, err)
		require.Len(t, res.Runs, 1)
		run := res.Runs[0]
		require.Equal(t, 2, run.TestsCount)
		for _, sample := range run.Samples {
			require.EqualValues(t, 2, sample.AccountID)
		}
		require.Equal(t, IQVerdictNormal, run.Verdict)
		require.Len(t, repo.runs, 1)
	})

	t.Run("candy all 404 writes no run", func(t *testing.T) {
		svc, repo := newSvc(map[int64]bool{1: true, 2: true}, accounts(2))
		res, err := svc.RunNow(ctx, IQDetectionRunNowInput{BenchmarkType: IQBenchmarkCandyLogic})
		require.NoError(t, err)
		require.Empty(t, res.Runs)
		require.Empty(t, repo.runs)
	})

	t.Run("fingerprint patrol drops 404 samples", func(t *testing.T) {
		svc, repo := newSvc(map[int64]bool{2: true}, accounts(3))
		res, err := svc.RunNow(ctx, IQDetectionRunNowInput{BenchmarkType: IQBenchmarkDubiasFingerprint, RunMode: iqAccountPatrol})
		require.NoError(t, err)
		require.Len(t, res.Runs, 1)
		run := res.Runs[0]
		require.Len(t, run.Samples, 2)
		require.Equal(t, 2, run.GradedCount)
		require.Equal(t, IQVerdictNormal, run.Verdict)
		for _, sample := range run.Samples {
			require.NotEqualValues(t, 2, sample.AccountID)
		}
		require.Len(t, repo.runs, 1)
	})

	t.Run("fingerprint group sample tries next candidate", func(t *testing.T) {
		svc, _ := newSvc(map[int64]bool{1: true}, accounts(3))
		res, err := svc.RunNow(ctx, IQDetectionRunNowInput{BenchmarkType: IQBenchmarkDubiasFingerprint, RunMode: iqGroupSample})
		require.NoError(t, err)
		require.Len(t, res.Runs, 1)
		require.Len(t, res.Runs[0].Samples, 1)
		require.EqualValues(t, 2, res.Runs[0].Samples[0].AccountID)
	})

	t.Run("fingerprint all 404 writes no run", func(t *testing.T) {
		for _, mode := range []string{iqAccountPatrol, iqGroupSample} {
			svc, repo := newSvc(map[int64]bool{1: true, 2: true}, accounts(2))
			res, err := svc.RunNow(ctx, IQDetectionRunNowInput{BenchmarkType: IQBenchmarkDubiasFingerprint, RunMode: mode})
			require.NoError(t, err)
			require.Empty(t, res.Runs, mode)
			require.Empty(t, repo.runs, mode)
		}
	})

	t.Run("model cooled accounts are not eligible", func(t *testing.T) {
		cooled := accounts(2)
		cooled[0].Extra = map[string]any{modelRateLimitsKey: map[string]any{
			"gpt-5.4": map[string]any{"rate_limited_at": "2026-01-01T00:00:00Z", "rate_limit_reset_at": "2099-01-01T00:00:00Z"},
		}}
		svc, _ := newSvc(nil, cooled)
		eligible, err := svc.ListEligibleGroupAccounts(ctx, 10)
		require.NoError(t, err)
		require.Len(t, eligible, 1)
		require.EqualValues(t, 2, eligible[0].ID)

		cooled[1].Extra = cooled[0].Extra
		svc, repo := newSvc(nil, cooled)
		res, err := svc.RunNow(ctx, IQDetectionRunNowInput{BenchmarkType: IQBenchmarkCandyLogic})
		require.NoError(t, err)
		require.Empty(t, res.Runs)
		require.Empty(t, repo.runs)
	})
}

func TestDubiasFamilySumMatchProbabilityAndPassRatio(t *testing.T) {
	analysis := &lmfpd.Analysis{
		Decision: "scored", Prediction: "gpt-5.4", Probability: iqSettingsTestFloat(0.775),
		Results: []lmfpd.AnalysisResult{
			{Model: "gpt-5.4", Family: "openai", Probability: iqSettingsTestFloat(0.775)},
			{Model: "gpt-5.2", Family: "openai", Probability: iqSettingsTestFloat(0.162)},
			{Model: "o3", Family: "openai", Probability: iqSettingsTestFloat(0.062)},
			{Model: "claude-sonnet-4-5", Family: "anthropic", Probability: iqSettingsTestFloat(0.001)},
		},
	}
	family := IQDetectionSample{FingerprintEval: &IQDetectionFingerprintEval{ExpectedModel: "gpt-5.4", MatchMode: "family", ConfidenceThreshold: 80}}
	gradeFingerprint(&family, analysis)
	require.True(t, family.OK)
	require.InDelta(t, 0.999, *family.FingerprintEval.MatchProbability, 1e-9)
	require.Equal(t, IQVerdictNormal, family.Verdict)
	require.Equal(t, 100, family.Score)

	exact := IQDetectionSample{FingerprintEval: &IQDetectionFingerprintEval{ExpectedModel: "gpt-5.4", MatchMode: "exact", ConfidenceThreshold: 80}}
	gradeFingerprint(&exact, analysis)
	require.True(t, exact.OK)
	require.InDelta(t, 0.775, *exact.FingerprintEval.MatchProbability, 1e-9)
	require.Equal(t, IQVerdictWarning, exact.Verdict)

	build := func(normal, warning, degraded int) IQDetectionRun {
		run := IQDetectionRun{}
		add := func(n int, verdict string, ok bool) {
			for i := 0; i < n; i++ {
				run.Samples = append(run.Samples, IQDetectionSample{Graded: true, OK: ok, Verdict: verdict, FingerprintEval: &IQDetectionFingerprintEval{}})
			}
		}
		add(normal, IQVerdictNormal, true)
		add(warning, IQVerdictWarning, false)
		add(degraded, IQVerdictDegraded, false)
		return run
	}
	for _, tc := range []struct {
		normal, warning, degraded, ratio int
		want                             string
	}{
		{95, 5, 0, 80, IQVerdictNormal},
		{95, 5, 0, 96, IQVerdictWarning},
		{95, 4, 1, 80, IQVerdictWarning},
		{0, 3, 1, 80, IQVerdictDegraded},
		{0, 3, 0, 0, IQVerdictNormal},
		{0, 0, 0, 80, IQVerdictError},
	} {
		run := build(tc.normal, tc.warning, tc.degraded)
		finishFingerprintRun(&run, tc.ratio)
		require.Equal(t, tc.want, run.Verdict, "%+v", tc)
	}
}

func TestIQDetectionPublic_FingerprintAggregatesGradedSamples(t *testing.T) {
	sample := func(graded, ok bool, prediction string, match, top *float64) IQDetectionSample {
		return IQDetectionSample{Graded: graded, OK: ok, FingerprintEval: &IQDetectionFingerprintEval{
			Decision: "scored", Prediction: prediction, FamilyPrediction: "openai", MatchProbability: match, Probability: top,
		}}
	}
	run := &IQDetectionRun{BenchmarkType: IQBenchmarkDubiasFingerprint, Verdict: IQVerdictNormal, Samples: []IQDetectionSample{
		sample(true, true, "gpt-5.4", iqSettingsTestFloat(0.9), iqSettingsTestFloat(0.6)),
		sample(true, true, "gpt-5.4", nil, iqSettingsTestFloat(0.7)),
		sample(true, false, "gpt-5.2", iqSettingsTestFloat(0.5), nil),
		{Graded: false, ErrorMessage: "timeout", FingerprintEval: &IQDetectionFingerprintEval{Decision: "unscorable"}},
	}}
	public := ToIQDetectionPublicRun(run)
	require.True(t, *public.FingerprintMatched)
	require.Equal(t, "gpt-5.4", public.FingerprintPrediction)
	require.Equal(t, "openai", public.FingerprintFamily)
	require.Equal(t, "scored", public.FingerprintDecision)
	require.InDelta(t, (0.9+0.7+0.5)/3, *public.FingerprintProbability, 1e-9)
	require.InDelta(t, 2.0/3.0, *public.FingerprintPassRate, 1e-9)
	requireIQDetectionNoHiddenFields(t, public)

	run.Verdict = IQVerdictWarning
	require.False(t, *ToIQDetectionPublicRun(run).FingerprintMatched)
}

func TestIQDetection_MultiModelOverviewAndRunsFilter(t *testing.T) {
	ctx := context.Background()
	repo := newIQDetectionRepoMemoryStub()
	repo.cfg.GroupIDs = []int64{10}
	repo.cfg.UserVisible = true
	repo.cfg.GroupBenchmarkSettings = map[int64]map[string]IQGroupBenchmarkSetting{10: {
		IQBenchmarkCandyLogic:        {Enabled: true, Models: []string{}, IntervalMinutes: 30},
		IQBenchmarkDubiasFingerprint: {Enabled: true, Models: []string{"m1", "m2"}, IntervalMinutes: 15, RunMode: iqGroupSample},
	}}
	repo.cfg.GroupModels = map[int64]string{10: "m1"}
	base := time.Date(2026, 12, 28, 1, 0, 0, 0, time.UTC)
	for i, model := range []string{"m1", "m2", "m1", "old-model"} {
		repo.runs = append([]IQDetectionRun{{
			ID: int64(i + 1), GroupID: 10, BenchmarkType: IQBenchmarkDubiasFingerprint, RequestedModel: model,
			Verdict: IQVerdictNormal, CompletedAt: base.Add(time.Duration(i) * time.Minute),
		}}, repo.runs...)
	}
	svc := NewIQDetectionService(repo, &iqDetectionGroupRepoStub{groups: map[int64]*Group{10: {ID: 10, Name: "g", Platform: PlatformOpenAI, Status: StatusActive}}}, nil, nil)

	overview, err := svc.GetOverview(ctx)
	require.NoError(t, err)
	byModel := overview.Groups[0].LatestRunsByBenchmarkModel[IQBenchmarkDubiasFingerprint]
	require.Len(t, byModel, 3)
	require.EqualValues(t, 3, byModel["m1"].ID)
	require.EqualValues(t, 2, byModel["m2"].ID)

	public, err := svc.GetPublicOverview(ctx, []Group{{ID: 10, Name: "g", Platform: PlatformOpenAI}})
	require.NoError(t, err)
	group := public.Groups[0]
	require.Equal(t, map[string][]string{
		IQBenchmarkCandyLogic:        {"m1"},
		IQBenchmarkDubiasFingerprint: {"m1", "m2"},
	}, group.BenchmarkModels)
	require.Equal(t, map[string]int{IQBenchmarkCandyLogic: 30, IQBenchmarkDubiasFingerprint: 15}, group.BenchmarkIntervals)
	require.Equal(t, 15, group.IntervalMinutes)
	require.Equal(t, iqGroupSample, group.FingerprintMode)
	require.Equal(t, "m1", group.ConfiguredModel)
	publicByModel := group.LatestRunsByBenchmarkModel[IQBenchmarkDubiasFingerprint]
	require.Len(t, publicByModel, 2)
	require.EqualValues(t, 3, publicByModel["m1"].ID)
	require.NotContains(t, publicByModel, "old-model")
	requireIQDetectionNoHiddenFields(t, public)

	items, total, err := svc.ListRuns(ctx, IQDetectionRunFilter{Model: " m1 "})
	require.NoError(t, err)
	require.EqualValues(t, 2, total)
	for _, item := range items {
		require.Equal(t, "m1", item.RequestedModel)
	}
	publicItems, _, err := svc.ListPublicRuns(ctx, []Group{{ID: 10}}, IQDetectionRunFilter{GroupID: 10, Model: "m2"})
	require.NoError(t, err)
	require.Len(t, publicItems, 1)
	require.Equal(t, "m2", publicItems[0].RequestedModel)
}
