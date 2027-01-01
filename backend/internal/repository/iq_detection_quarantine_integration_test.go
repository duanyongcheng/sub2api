//go:build integration

package repository

import (
	"context"
	"database/sql"
	"fmt"
	"sync"
	"testing"
	"time"

	"entgo.io/ent/dialect"
	entsql "entgo.io/ent/dialect/sql"
	dbent "github.com/Wei-Shaw/sub2api/ent"
	"github.com/Wei-Shaw/sub2api/internal/service"
	"github.com/Wei-Shaw/sub2api/migrations"
	"github.com/lib/pq"
	"github.com/stretchr/testify/require"
)

// 每个用例独占配置单例，允许仓储通过多条连接提交独立事务。
func iqQuarantineTestDB(t *testing.T) *sql.DB {
	t.Helper()
	schema := fmt.Sprintf("iq_quarantine_%d", time.Now().UnixNano())
	_, err := integrationDB.Exec("CREATE SCHEMA " + pq.QuoteIdentifier(schema))
	require.NoError(t, err)
	t.Cleanup(func() {
		_, err := integrationDB.Exec("DROP SCHEMA " + pq.QuoteIdentifier(schema) + " CASCADE")
		require.NoError(t, err)
	})
	db := openGroupUsageRollupSchemaDB(t, schema, "UTC")
	for _, table := range []string{"groups", "accounts", "account_groups", "scheduler_outbox", "iq_detection_config", "iq_detection_runs"} {
		_, err = db.Exec("CREATE TABLE " + table + " (LIKE public." + table + " INCLUDING ALL)")
		require.NoError(t, err)
	}
	_, err = db.Exec(`
		ALTER TABLE account_groups ADD FOREIGN KEY (account_id) REFERENCES accounts(id);
		ALTER TABLE account_groups ADD FOREIGN KEY (group_id) REFERENCES groups(id);
		ALTER TABLE accounts DROP COLUMN schedulable_disabled_at;
		INSERT INTO iq_detection_config (id) VALUES (1);
		INSERT INTO groups(id, name, platform) VALUES
			(1, 'main','openai'), (2, 'second','openai'), (3, 'quarantine','openai'), (4, 'fallback','openai');
		INSERT INTO accounts(id,name,platform,type)
			SELECT n, 'test-' || n, 'openai', 'oauth' FROM generate_series(1,12) n;
		INSERT INTO account_groups(account_id, group_id, priority) SELECT id, 1, 50+id FROM accounts;
		UPDATE accounts SET schedulable = FALSE, updated_at = NOW() - INTERVAL '4 hours' WHERE id = 12;
	`)
	require.NoError(t, err)
	migration, err := migrations.FS.ReadFile("258_iq_detection_quarantine.sql")
	require.NoError(t, err)
	for range 2 {
		_, err = db.Exec(string(migration))
		require.NoError(t, err)
	}
	migration, err = migrations.FS.ReadFile("259_dubias_fingerprint_detection.sql")
	require.NoError(t, err)
	for range 2 {
		_, err = db.Exec(string(migration))
		require.NoError(t, err)
	}
	migration, err = migrations.FS.ReadFile("260_iq_detection_group_benchmark_settings.sql")
	require.NoError(t, err)
	for range 2 {
		_, err = db.Exec(string(migration))
		require.NoError(t, err)
	}
	migration, err = migrations.FS.ReadFile("261_account_pool_groups.sql")
	require.NoError(t, err)
	for range 2 {
		_, err = db.Exec(string(migration))
		require.NoError(t, err)
	}
	_, err = db.Exec(`UPDATE iq_detection_config SET auto_quarantine_enabled = true,
		quarantine_group_id = 3, recovery_group_id = 4, group_ids = '{1}'`)
	require.NoError(t, err)
	return db
}

func iqQuarantineTestInput(id int64) service.IQDetectionQuarantineInput {
	return service.IQDetectionQuarantineInput{
		AccountID: id, GroupID: 1, Platform: "openai", ConfigVersion: 1,
		BenchmarkType: service.IQBenchmarkCandyLogic, TriggerReason: service.IQQuarantineCandyFailed, ReasonDetail: "20",
	}
}

func TestDubiasIndependentSchedule(t *testing.T) {
	ctx := context.Background()
	db := iqQuarantineTestDB(t)
	repo := NewIQDetectionRepository(db)
	cfg, err := repo.GetConfig(ctx)
	require.NoError(t, err)
	cfg.Enabled = true
	cfg.IntervalMinutes = 15
	cfg.GroupIDs = []int64{1, 2, 3, 4}
	cfg.GroupIntervals = map[int64]int{1: 5, 2: 60, 3: 0}
	cfg.GroupFingerprintModes = map[int64]string{2: "group_sample"}
	cfg.GroupUserVisible = map[int64]bool{3: false}
	cfg.BenchmarkTypes = []string{service.IQBenchmarkDubiasFingerprint}
	cfg.FingerprintConfidenceThreshold = 0
	saved, err := repo.UpdateConfig(ctx, *cfg, cfg.Version)
	require.NoError(t, err)
	require.Equal(t, cfg.GroupIntervals, saved.GroupIntervals)
	require.Zero(t, saved.FingerprintConfidenceThreshold)
	require.Equal(t, cfg.GroupFingerprintModes, saved.GroupFingerprintModes)
	require.Equal(t, cfg.GroupUserVisible, saved.GroupUserVisible)
	start := time.Date(2026, 12, 25, 1, 0, 0, 0, time.UTC)
	_, err = db.Exec("UPDATE iq_detection_config SET last_scheduled_at=$1", start)
	require.NoError(t, err)
	for _, tc := range []struct {
		minutes int
		ids     []int64
	}{{4, nil}, {5, []int64{1}}, {5, nil}, {15, []int64{1, 4}}, {60, []int64{1, 2, 4}}} {
		window, tasks, err := repo.ClaimScheduledTasks(ctx, start.Add(time.Duration(tc.minutes)*time.Minute))
		require.NoError(t, err)
		require.Equal(t, len(tc.ids) > 0, window != nil)
		ids := make([]int64, 0, len(tasks))
		for _, task := range tasks {
			require.Equal(t, service.IQBenchmarkDubiasFingerprint, task.BenchmarkType)
			ids = append(ids, task.GroupID)
		}
		if len(tc.ids) > 0 {
			require.Equal(t, tc.ids, ids)
			require.NotContains(t, window.GroupBenchmarkLastScheduledAt, "3:dubias_fingerprint")
		}
	}
	// 修改配置不重置 (分组, 题型) 计时。
	saved, err = repo.UpdateConfig(ctx, *saved, saved.Version)
	require.NoError(t, err)
	require.Equal(t, start.Add(time.Hour), saved.GroupBenchmarkLastScheduledAt["2:dubias_fingerprint"])
	require.Equal(t, cfg.GroupIDs, saved.GroupIDs)
}

func TestDubiasQuarantineRecheckRecovery(t *testing.T) {
	for _, keep := range []bool{false, true} {
		t.Run(fmt.Sprintf("schedulable=%t", keep), func(t *testing.T) {
			ctx := context.Background()
			db := iqQuarantineTestDB(t)
			client := dbent.NewClient(dbent.Driver(entsql.OpenDB(dialect.Postgres, db)))
			repo := NewIQDetectionRepository(db)
			svc := service.NewIQDetectionService(repo, NewGroupRepository(client, db), NewAccountRepository(client, db, &schedulerCacheRecorder{}), nil)
			_, err := db.Exec(`UPDATE accounts SET extra='{"synthetic_ui_test":true}' WHERE id=1;
				INSERT INTO account_groups(account_id, group_id, priority) VALUES (1, 2, 72)`)
			require.NoError(t, err)
			cfg, err := svc.GetConfig(ctx)
			require.NoError(t, err)
			cfg.GroupQuarantineGroups = map[int64]int64{1: 4}
			cfg.RecoveryGroupID = nil
			cfg.QuarantineMinAvailable = 0
			cfg.QuarantineKeepSchedulable = keep
			cfg.QuarantineRecheckEnabled = true
			saved, err := svc.UpdateConfig(ctx, *cfg, cfg.Version, 1)
			require.NoError(t, err)
			input := iqQuarantineTestInput(1)
			input.ConfigVersion = saved.Version
			input.TriggerReason = service.IQQuarantineFingerprint
			input.BenchmarkType = service.IQBenchmarkDubiasFingerprint
			input.RequestedModel = "gpt-5.4"
			id, moved, err := repo.QuarantineIQAccount(ctx, input)
			require.NoError(t, err)
			require.True(t, moved)
			actions := repo.(service.IQDetectionQuarantineActionRepository)
			initial, err := actions.GetQuarantineLog(ctx, id)
			require.NoError(t, err)
			require.EqualValues(t, 4, initial.QuarantineGroupID)
			require.Equal(t, keep, initial.KeepSchedulable)
			require.Nil(t, initial.RecoverAfter)
			var schedulable bool
			require.NoError(t, db.QueryRow("SELECT schedulable FROM accounts WHERE id=1").Scan(&schedulable))
			require.Equal(t, keep, schedulable)
			_, err = db.Exec("UPDATE iq_detection_quarantine_logs SET recover_after=NOW()-INTERVAL '1 hour'")
			require.NoError(t, err)
			moved, err = repo.RecoverIQAccount(ctx, 1, nil)
			require.NoError(t, err)
			require.False(t, moved)
			runner := service.NewIQDetectionRunner(svc)
			runner.Tick(ctx)
			runner.Tick(ctx)
			first, err := actions.GetQuarantineLog(ctx, id)
			require.NoError(t, err)
			require.Equal(t, 1, first.RecheckPassCount)
			require.NotNil(t, first.LastRecheckedAt)
			require.Equal(t, service.IQQuarantined, first.Status)
			_, err = actions.ApplyIQQuarantineAction(ctx, initial, saved.Version, &service.IQDetectionRun{Verdict: service.IQVerdictNormal}, nil)
			require.ErrorIs(t, err, service.ErrIQLogChanged)
			// Ungraded transport errors preserve progress. A graded mismatch breaks the streak.
			for _, tc := range []struct {
				verdict        string
				graded, passes int
			}{{service.IQVerdictError, 0, 1}, {service.IQVerdictDegraded, 1, 0}} {
				run := &service.IQDetectionRun{GroupID: 4, TriggerType: service.IQDetectionTriggerQuarantineRecheck, BenchmarkType: service.IQBenchmarkDubiasFingerprint,
					Verdict: tc.verdict, GradedCount: tc.graded, StartedAt: time.Now(), CompletedAt: time.Now()}
				moved, err = actions.ApplyIQQuarantineAction(ctx, first, saved.Version, run, nil)
				require.NoError(t, err)
				require.False(t, moved)
				first, err = actions.GetQuarantineLog(ctx, id)
				require.NoError(t, err)
				require.Equal(t, tc.passes, first.RecheckPassCount)
			}
			_, err = db.Exec("UPDATE iq_detection_quarantine_logs SET last_rechecked_at=NOW()-INTERVAL '16 minutes'")
			require.NoError(t, err)
			runner.Tick(ctx)
			final, recovered, err := svc.RecheckQuarantineLog(ctx, id)
			require.NoError(t, err)
			require.True(t, recovered)
			require.Equal(t, service.IQRecovered, final.Status)
			require.Equal(t, []int64{1, 2}, final.RestoredGroupIDs)
			require.Equal(t, 2, final.RecheckPassCount)
			var priorities []int64
			require.NoError(t, db.QueryRow("SELECT array_agg(priority ORDER BY group_id) FROM account_groups WHERE account_id=1").Scan(pq.Array(&priorities)))
			require.Equal(t, []int64{51, 72}, priorities)
			runs, total, err := svc.ListRuns(ctx, service.IQDetectionRunFilter{GroupID: 4})
			require.NoError(t, err)
			require.EqualValues(t, 5, total)
			require.Equal(t, "account_patrol", runs[0].RunMode)
			require.Equal(t, input.RequestedModel, runs[0].RequestedModel)
			require.Equal(t, service.IQDetectionTriggerQuarantineRecheck, runs[0].TriggerType)
			require.Len(t, runs[0].Samples[0].FingerprintEval.Challenges, 3)
			_, _, err = svc.ForceRecoverQuarantineLog(ctx, id)
			require.ErrorIs(t, err, service.ErrIQLogChanged)
			id, moved, err = repo.QuarantineIQAccount(ctx, input)
			require.NoError(t, err)
			require.True(t, moved)
			final, recovered, err = svc.ForceRecoverQuarantineLog(ctx, id)
			require.NoError(t, err)
			require.True(t, recovered)
			require.Equal(t, service.IQRecovered, final.Status)
		})
	}
}

func TestIQDetectionQuarantineConcurrentFloorAndRecovery(t *testing.T) {
	ctx := context.Background()
	db := iqQuarantineTestDB(t)
	repo := NewIQDetectionRepository(db)
	_, err := db.Exec(`INSERT INTO account_groups(account_id, group_id, priority) SELECT id, 2, 70+id FROM accounts`)
	require.NoError(t, err)
	var wg sync.WaitGroup
	logIDs := make([]int64, 2)
	errs := make([]error, 2)
	for i := range 2 {
		wg.Go(func() {
			logIDs[i], _, errs[i] = repo.QuarantineIQAccount(ctx, iqQuarantineTestInput(int64(i+1)))
		})
	}
	wg.Wait()
	for i, err := range errs {
		require.NoError(t, err)
		require.Positive(t, logIDs[i])
	}

	run := &service.IQDetectionRun{GroupID: 1, StartedAt: time.Now(), CompletedAt: time.Now(), QuarantineLogIDs: logIDs}
	require.NoError(t, repo.CreateRun(ctx, run))
	list := func(status string) service.IQDetectionQuarantineLog {
		t.Helper()
		items, total, err := repo.ListQuarantineLogs(ctx, service.IQDetectionQuarantineFilter{
			Page: 1, PageSize: 20, Status: status, TriggerReason: service.IQQuarantineCandyFailed,
		})
		require.NoError(t, err)
		require.EqualValues(t, 1, total)
		require.Len(t, items, 1)
		require.Equal(t, &run.ID, items[0].RunID)
		return items[0]
	}
	require.Contains(t, list(service.IQSkippedLowCapacity).ReasonDetail, "可用 10")
	log := list(service.IQQuarantined)
	require.Equal(t, []int64{1, 2}, log.OriginalGroupIDs)
	require.Equal(t, 3*time.Hour, log.RecoverAfter.Sub(log.QuarantinedAt))
	var enabled, active bool
	var groups, priorities []int64
	check := func(wantEnabled bool, wantGroups, wantPriorities []int64) {
		t.Helper()
		require.NoError(t, db.QueryRow(`SELECT a.schedulable, a.status = 'active',
			array_agg(ag.group_id ORDER BY ag.group_id), array_agg(ag.priority ORDER BY ag.group_id)
			FROM accounts a JOIN account_groups ag ON ag.account_id = a.id WHERE a.id = $1 GROUP BY a.id`,
			log.AccountID).Scan(&enabled, &active, pq.Array(&groups), pq.Array(&priorities)))
		require.True(t, active)
		require.Equal(t, wantEnabled, enabled)
		require.Equal(t, wantGroups, groups)
		require.Equal(t, wantPriorities, priorities)
	}
	check(false, []int64{3}, []int64{1})
	moved, err := repo.RecoverIQAccount(ctx, log.AccountID, nil)
	require.NoError(t, err)
	require.False(t, moved)
	_, err = db.Exec(`
		UPDATE iq_detection_config SET auto_quarantine_enabled = false;
		UPDATE iq_detection_quarantine_logs SET recover_after = NOW() WHERE status = 'quarantined';`)
	require.NoError(t, err)
	ids, err := repo.ListIQRecoveryCandidates(ctx)
	require.NoError(t, err)
	require.Equal(t, []int64{log.AccountID}, ids)
	for range 2 {
		service.NewIQDetectionRunner(service.NewIQDetectionService(repo, nil, nil, nil)).Tick(ctx)
	}
	check(true, []int64{1, 2}, []int64{50 + log.AccountID, 70 + log.AccountID})
	require.Equal(t, []string{"main", "second"}, list(service.IQRecovered).RestoredGroupNames)
	var count int
	require.NoError(t, db.QueryRow(`SELECT count(*) FROM scheduler_outbox WHERE event_type = 'account_groups_changed'
		AND payload->'group_ids' @> '[1,2,3]'::jsonb`).Scan(&count))
	require.Equal(t, 2, count)
}

func TestIQDetectionQuarantineMultiGroupAndAtomicity(t *testing.T) {
	ctx := context.Background()
	db := iqQuarantineTestDB(t)
	repo := NewIQDetectionRepository(db)
	_, err := db.Exec(`
		INSERT INTO account_groups(account_id,group_id) SELECT id,2 FROM accounts;
		UPDATE groups SET require_privacy_set = TRUE, require_oauth_only = TRUE WHERE id = 2;
		UPDATE accounts SET extra = '{"privacy_mode":"training_off"}' WHERE id <> 11;
		UPDATE accounts SET type = 'apikey' WHERE id = 10;`)
	require.NoError(t, err)
	input := iqQuarantineTestInput(1)
	_, moved, err := repo.QuarantineIQAccount(ctx, input)
	require.NoError(t, err)
	require.False(t, moved)
	var detail string
	require.NoError(t, db.QueryRow(`SELECT reason_detail FROM iq_detection_quarantine_logs`).Scan(&detail))
	require.Contains(t, detail, "second (#2) 可用 9")
	_, err = db.Exec(`
		UPDATE iq_detection_config SET quarantine_min_available = 0, version = version + 1;
		ALTER TABLE scheduler_outbox ADD CHECK (event_type <> 'account_groups_changed');`)
	require.NoError(t, err)
	// 已变更的配置让旧探针作废。
	id, moved, err := repo.QuarantineIQAccount(ctx, input)
	require.NoError(t, err)
	require.False(t, moved)
	require.Zero(t, id)
	input.ConfigVersion++
	_, _, err = repo.QuarantineIQAccount(ctx, input)
	require.Error(t, err)
	var enabled bool
	var memberships, logs int
	require.NoError(t, db.QueryRow(`SELECT schedulable,
		(SELECT COUNT(*) FROM account_groups WHERE account_id=1 AND group_id IN (1,2)),
		(SELECT COUNT(*) FROM iq_detection_quarantine_logs) FROM accounts WHERE id = 1`).Scan(&enabled, &memberships, &logs))
	require.True(t, enabled)
	require.Equal(t, 2, memberships)
	require.Equal(t, 1, logs)
}

func TestIQDetectionQuarantineFallbackAndManualIntervention(t *testing.T) {
	ctx := context.Background()
	db := iqQuarantineTestDB(t)
	repo := NewIQDetectionRepository(db)
	_, err := db.Exec(`UPDATE iq_detection_config SET quarantine_min_available = 0`)
	require.NoError(t, err)
	for id := int64(1); id <= 5; id++ {
		_, moved, err := repo.QuarantineIQAccount(ctx, iqQuarantineTestInput(id))
		require.NoError(t, err)
		require.True(t, moved)
	}
	_, err = db.Exec(`
		UPDATE iq_detection_quarantine_logs SET recover_after = NOW();
		UPDATE groups SET deleted_at = NOW() WHERE id = 1;
		UPDATE accounts SET schedulable = TRUE WHERE id = 2;
		UPDATE accounts SET status = 'error' WHERE id = 3;
		UPDATE account_groups SET group_id = 2 WHERE account_id = 4;
		UPDATE accounts SET deleted_at = NOW() WHERE id = 5;
		UPDATE account_groups SET group_id = 3, created_at = NOW() - INTERVAL '4 hours' WHERE account_id = 12;
		UPDATE accounts SET updated_at = NOW() WHERE id = 12;
		UPDATE accounts SET schedulable = FALSE WHERE id IN (6,7);
		UPDATE account_groups SET group_id = 3 WHERE account_id IN (6,7);
		UPDATE accounts SET schedulable_disabled_at = NOW() - INTERVAL '4 hours' WHERE id = 6;
		UPDATE account_groups SET created_at = NOW() - INTERVAL '4 hours' WHERE account_id = 7;`)
	require.NoError(t, err)
	for range 2 {
		service.NewIQDetectionRunner(service.NewIQDetectionService(repo, nil, nil, nil)).Tick(ctx)
	}
	items, total, err := repo.ListQuarantineLogs(ctx, service.IQDetectionQuarantineFilter{Page: 1, PageSize: 20})
	require.NoError(t, err)
	require.EqualValues(t, 6, total)
	for _, log := range items {
		switch log.AccountID {
		case 1, 12:
			require.Equal(t, service.IQRecovered, log.Status)
			require.Equal(t, []int64{4}, log.RestoredGroupIDs)
			require.NotNil(t, log.RecoveredAt)
			if log.AccountID == 12 {
				require.Equal(t, service.IQQuarantineManual, log.TriggerReason)
				require.Nil(t, log.RunID)
			}
		default:
			require.Equal(t, service.IQQuarantineCancelled, log.Status)
			require.Nil(t, log.RecoveredAt)
		}
	}
	var enabled []int64
	require.NoError(t, db.QueryRow(`SELECT array_agg(a.id ORDER BY a.id) FROM accounts a JOIN account_groups ag ON ag.account_id = a.id
		WHERE a.schedulable AND ag.group_id = 4`).Scan(pq.Array(&enabled)))
	require.Equal(t, []int64{1, 12}, enabled)
}

func TestIQDetectionQuarantineBindingEdits(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	db := iqQuarantineTestDB(t)
	repo := NewIQDetectionRepository(db)
	client := dbent.NewClient(dbent.Driver(entsql.OpenDB(dialect.Postgres, db)))
	accounts := NewAccountRepository(client, db, nil)
	_, moved, err := repo.QuarantineIQAccount(ctx, iqQuarantineTestInput(1))
	require.NoError(t, err)
	require.True(t, moved)

	// 编辑备注时管理端会同时提交当前分组。
	require.NoError(t, accounts.BindGroups(ctx, 1, []int64{3}))
	ids, err := repo.ListIQRecoveryCandidates(ctx)
	require.NoError(t, err)
	require.Empty(t, ids)

	// 恢复事务持有账号锁时，管理员替换绑定必须等待，再按提交后的状态替换。
	_, err = db.ExecContext(ctx, `UPDATE iq_detection_quarantine_logs SET recover_after = NOW()`)
	require.NoError(t, err)
	locked := make(chan struct{})
	resume := make(chan struct{})
	recovered := make(chan error, 1)
	go func() {
		moved, err := repo.RecoverIQAccount(ctx, 1, func(*service.Account) error {
			close(locked)
			select {
			case <-resume:
				return nil
			case <-ctx.Done():
				return ctx.Err()
			}
		})
		if err == nil && !moved {
			err = fmt.Errorf("expected account to be restored")
		}
		recovered <- err
	}()
	select {
	case <-locked:
	case err := <-recovered:
		t.Fatalf("recovery finished before acquiring lock: %v", err)
	case <-ctx.Done():
		t.Fatal(ctx.Err())
	}
	bound := make(chan error, 1)
	go func() { bound <- accounts.BindGroups(ctx, 1, []int64{2}) }()
	waitForBlockedGroupUsageRollupStatement(t, ctx, `FROM "accounts"`)
	close(resume)
	require.NoError(t, <-recovered)
	require.NoError(t, <-bound)
	var groups []int64
	require.NoError(t, db.QueryRow(`SELECT array_agg(group_id) FROM account_groups WHERE account_id = 1`).Scan(pq.Array(&groups)))
	require.Equal(t, []int64{2}, groups)
}

func TestIQDetectionQuarantineEffectiveAvailability(t *testing.T) {
	ctx := context.Background()
	db := iqQuarantineTestDB(t)
	repo := NewIQDetectionRepository(db)
	_, err := db.Exec(`
		UPDATE accounts SET extra = '{"codex_5h_used_percent":96,"auto_pause_5h_threshold":0.95}' WHERE id=2;
		UPDATE accounts SET status = 'error' WHERE id=12;
		UPDATE accounts SET parent_account_id = 12, quota_dimension = 'spark' WHERE id=3;
		UPDATE accounts SET overload_until = NOW()+INTERVAL '1 hour' WHERE id=4;
		UPDATE accounts SET rate_limit_reset_at = NOW()+INTERVAL '1 hour' WHERE id=5;
		UPDATE accounts SET temp_unschedulable_until = NOW()+INTERVAL '1 hour' WHERE id=6;
		UPDATE accounts SET expires_at = NOW()-INTERVAL '1 hour' WHERE id=7;
		UPDATE accounts SET type='apikey', extra='{"quota_limit":1,"quota_used":1}' WHERE id=8;
		UPDATE accounts SET credentials='{"account_scheduling_threshold":80}',
			extra=jsonb_build_object('codex_7d_used_percent',90,'codex_7d_reset_at',NOW()+INTERVAL '1 hour') WHERE id=9;`)
	require.NoError(t, err)
	_, moved, err := repo.QuarantineIQAccount(ctx, iqQuarantineTestInput(1))
	require.NoError(t, err)
	require.False(t, moved)
	var detail string
	require.NoError(t, db.QueryRow(`SELECT reason_detail FROM iq_detection_quarantine_logs`).Scan(&detail))
	require.Contains(t, detail, "可用 3，保底 10")
}

type iqWrongAnswerProber struct{}

func (iqWrongAnswerProber) ProbeAccount(context.Context, *service.Account, string, string, string) (*service.IQDetectionProbeResult, error) {
	return &service.IQDetectionProbeResult{AnswerText: "答\x00案 20"}, nil
}

func TestIQDetectionQuarantineAsyncRunAndSnapshot(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	db := iqQuarantineTestDB(t)
	client := dbent.NewClient(dbent.Driver(entsql.OpenDB(dialect.Postgres, db)))
	cache := &schedulerCacheRecorder{}
	repo := NewIQDetectionRepository(db)
	svc := service.NewIQDetectionService(repo, NewGroupRepository(client, db), NewAccountRepository(client, db, cache), iqWrongAnswerProber{})
	cfg, err := svc.GetConfig(ctx)
	require.NoError(t, err)
	cfg.TestsPerGroup = 2
	candy := cfg.GroupBenchmarkSettings[1][service.IQBenchmarkCandyLogic]
	candy.TestsPerGroup = 2
	cfg.GroupBenchmarkSettings[1][service.IQBenchmarkCandyLogic] = candy
	cfg.QuarantineDurationMinutes = 45
	cfg.Enabled = true
	saved, err := svc.UpdateConfig(ctx, *cfg, cfg.Version, 1)
	require.NoError(t, err)
	claimed, tasks, err := repo.ClaimScheduledTasks(ctx, time.Now())
	require.NoError(t, err)
	require.NotEmpty(t, tasks)
	require.Equal(t, saved.QuarantineDurationMinutes, claimed.QuarantineDurationMinutes)
	require.Equal(t, saved.QuarantineGroupID, claimed.QuarantineGroupID)
	require.Equal(t, saved.RecoveryGroupID, claimed.RecoveryGroupID)
	require.True(t, claimed.AutoQuarantineEnabled)
	require.Equal(t, 10, claimed.QuarantineMinAvailable)

	batch, err := svc.StartManualRun(ctx, service.IQDetectionRunNowInput{})
	require.NoError(t, err)
	require.True(t, batch.Async)
	require.NoError(t, svc.WaitBackground(ctx))
	overview, err := svc.GetOverview(ctx)
	require.NoError(t, err)
	require.EqualValues(t, 1, overview.Summary.QuarantinedCount)
	require.Len(t, overview.Groups, 1)
	require.Equal(t, 10, overview.Groups[0].SchedulableAccountCount)
	run := overview.Groups[0].LatestRun
	require.NotNil(t, run)
	require.Equal(t, 2, run.TestsCount)
	require.Len(t, cache.setAccounts, 1)
	require.False(t, cache.setAccounts[0].Schedulable)
	require.Equal(t, []int64{3}, cache.setAccounts[0].GroupIDs)
	logs, total, err := svc.ListQuarantineLogs(ctx, service.IQDetectionQuarantineFilter{})
	require.NoError(t, err)
	require.EqualValues(t, 2, total)
	require.Len(t, logs, 2)
	require.Equal(t, service.IQSkippedLowCapacity, logs[0].Status)
	require.Equal(t, service.IQQuarantined, logs[1].Status)
	require.Equal(t, 45*time.Minute, logs[1].RecoverAfter.Sub(logs[1].QuarantinedAt))
	for _, log := range logs {
		require.Equal(t, &run.ID, log.RunID)
		require.Contains(t, log.ReasonDetail, "答案 20")
	}
}
