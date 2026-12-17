package service

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/stretchr/testify/require"
)

type iqQuarantineRepoStub struct {
	*iqDetectionRepoMemoryStub
	actions    []IQDetectionQuarantineInput
	recoveries []int64
}

func (r *iqQuarantineRepoStub) QuarantineIQAccount(_ context.Context, input IQDetectionQuarantineInput) (int64, bool, error) {
	r.actions = append(r.actions, input)
	return int64(len(r.actions)), true, nil
}

func (r *iqQuarantineRepoStub) CountQuarantinedAccounts(context.Context) (int64, error) {
	return int64(len(r.actions)), nil
}

func (r *iqQuarantineRepoStub) ListIQRecoveryCandidates(context.Context) ([]int64, error) {
	return []int64{1, 2}, nil
}

func (r *iqQuarantineRepoStub) RecoverIQAccount(_ context.Context, id int64, _ func(*Account) error) (bool, error) {
	r.recoveries = append(r.recoveries, id)
	if id == 1 {
		return false, errors.New("temporary failure")
	}
	return true, nil
}

func TestIQDetectionQuarantineTriggers(t *testing.T) {
	for _, tc := range []struct {
		name      string
		benchmark string
		answer    string
		err       error
		want      string
	}{
		{"candy failed", IQBenchmarkCandyLogic, "21\x000", nil, IQQuarantineCandyFailed},
		{"empty response", IQBenchmarkCandyLogic, " ", nil, ""},
		{"candy success", IQBenchmarkCandyLogic, "答案是 21", nil, ""},
		{"pelican failed", IQBenchmarkPelicanSVG, "20", nil, ""},
		{"overload any benchmark", IQBenchmarkPelicanSVG, "", formatIQProbeHTTPError("api", 503, nil), IQQuarantineOverload},
		{"ordinary rate limit", IQBenchmarkCandyLogic, "", formatIQProbeHTTPError("api", 429, []byte("try later")), ""},
		{"ungraded timeout", IQBenchmarkCandyLogic, "", context.DeadlineExceeded, ""},
	} {
		t.Run(tc.name, func(t *testing.T) {
			repo := &iqQuarantineRepoStub{iqDetectionRepoMemoryStub: newIQDetectionRepoMemoryStub()}
			repo.cfg.GroupIDs = []int64{10}
			repo.cfg.QuarantineGroupID = int64Ptr(20)
			repo.cfg.TestsPerGroup = 3
			groupRepo := &iqDetectionGroupRepoStub{groups: map[int64]*Group{
				10: {ID: 10, Platform: PlatformOpenAI, Status: StatusActive},
			}}
			accountRepo := &iqDetectionAccountRepoStub{byGroup: map[int64][]Account{
				10: {{ID: 101, Platform: PlatformOpenAI, Type: AccountTypeOAuth, Status: StatusActive, Schedulable: true}},
			}}
			prober := &iqDetectionProberStub{fn: func(context.Context, *Account, string, string, string) (*IQDetectionProbeResult, error) {
				return &IQDetectionProbeResult{AnswerText: tc.answer}, tc.err
			}}
			svc := NewIQDetectionService(repo, groupRepo, accountRepo, prober)
			ctx := context.Background()
			input := IQDetectionRunNowInput{BenchmarkType: tc.benchmark}
			_, err := svc.RunNow(ctx, input)
			require.NoError(t, err)
			require.Empty(t, repo.actions)

			repo.cfg.AutoQuarantineEnabled = true
			_, err = svc.StartManualRun(ctx, input)
			require.NoError(t, err)
			require.NoError(t, svc.WaitBackground(ctx))
			if tc.want == "" {
				require.Empty(t, repo.actions)
				return
			}
			require.Len(t, repo.actions, 1)
			action := repo.actions[0]
			require.Equal(t, tc.want, action.TriggerReason)
			require.NotContains(t, action.ReasonDetail, "\x00")
			require.EqualValues(t, 101, action.AccountID)
			require.EqualValues(t, 10, action.GroupID)
			require.Equal(t, 1, repo.runs[0].TestsCount)
			require.Equal(t, []int64{1}, repo.runs[0].QuarantineLogIDs)
			overview, err := svc.GetOverview(ctx)
			require.NoError(t, err)
			require.EqualValues(t, 1, overview.Summary.QuarantinedCount)

			repo.cfg.Enabled = true
			repo.cfg.GroupBenchmarks = map[int64][]string{10: {tc.benchmark}}
			_, claimed, err := svc.RunScheduledPatrol(ctx, time.Now())
			require.NoError(t, err)
			require.True(t, claimed)
			require.Len(t, repo.actions, 2)
			require.Equal(t, tc.want, repo.actions[1].TriggerReason)
		})
	}
}

func TestIQDetectionQuarantineRunnerRecoversWhilePatrolOff(t *testing.T) {
	repo := &iqQuarantineRepoStub{iqDetectionRepoMemoryStub: newIQDetectionRepoMemoryStub()}
	runner := NewIQDetectionRunner(NewIQDetectionService(repo, nil, nil, nil))
	runner.Tick(context.Background())
	require.Equal(t, []int64{1, 2}, repo.recoveries)
	require.False(t, repo.claimed)
	require.Empty(t, repo.runs)
}

func TestIQDetectionManualInvalidGroupIDs(t *testing.T) {
	repo := newIQDetectionRepoMemoryStub()
	repo.cfg.GroupIDs = []int64{10}
	svc := NewIQDetectionService(repo, nil, nil, nil)
	for _, ids := range [][]int64{{0}, {-1}, {10, 0}} {
		_, err := svc.StartManualRun(context.Background(), IQDetectionRunNowInput{GroupIDs: ids})
		require.ErrorIs(t, err, ErrIQDetectionInvalidConfig)
	}
	require.Empty(t, repo.runs)
}
