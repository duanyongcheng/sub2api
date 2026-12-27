package repository

import (
	"context"
	"testing"
	"time"

	"github.com/DATA-DOG/go-sqlmock"
	"github.com/Wei-Shaw/sub2api/internal/service"
	"github.com/lib/pq"
	"github.com/stretchr/testify/require"
)

func TestIQDetectionRepository_ConfigAndScheduledWindowIntervalMinutes(t *testing.T) {
	db, mock, err := sqlmock.New(sqlmock.QueryMatcherOption(sqlmock.QueryMatcherRegexp))
	require.NoError(t, err)
	t.Cleanup(func() { _ = db.Close() })

	repo := NewIQDetectionRepository(db)
	now := time.Date(2026, time.November, 15, 10, 30, 0, 0, time.UTC)
	actorID := int64(1)
	quarantineID, recoveryID := int64(30), int64(40)

	// 1. UpdateConfig with 30 minutes interval, dual benchmarks, per-group models, and per-group benchmarks enabled
	mock.ExpectQuery(`UPDATE iq_detection_config\s+SET version = version \+ 1,\s+enabled = \$1,\s+interval_minutes = \$2,\s+interval_hours = \$3,\s+benchmark_type = \$4,\s+benchmark_types = \$5[\s\S]+group_benchmarks, '\{\}'::jsonb\) IS DISTINCT FROM \$14::jsonb[\s\S]+group_benchmarks = \$14,
		auto_quarantine_enabled = \$15, quarantine_group_id = \$16, recovery_group_id = \$17,
		quarantine_duration_minutes = \$18, quarantine_min_available = \$19,[\s\S]+RETURNING[\s\S]+`+iqQuarantineColumnsPattern).
		WithArgs(
			true,
			30,
			0,
			service.IQBenchmarkCandyLogic,
			pq.Array([]string{service.IQBenchmarkCandyLogic, service.IQBenchmarkPelicanSVG}),
			pq.Array([]int64{10, 20}),
			"gpt-5.4",
			"medium",
			3,
			&actorID,
			int64(1),
			false,
			[]byte(`{"10":"gpt-5.4","20":"claude-sonnet-4-6"}`),
			[]byte(`{"10":["candy_logic"],"20":["candy_logic","pelican_svg"]}`),
			true, quarantineID, recoveryID, 75, 0,
			[]byte("{}"), []byte("{}"), []byte("{}"), []byte("{}"), "family", 75, 1, false, false, 15, 2,
		).
		WillReturnRows(
			sqlmock.NewRows(iqDetectionConfigRowColumns()).AddRow(
				int64(2),
				true,
				30,
				service.IQBenchmarkCandyLogic,
				pq.Array([]string{service.IQBenchmarkCandyLogic, service.IQBenchmarkPelicanSVG}),
				pq.Array([]int64{10, 20}),
				"gpt-5.4",
				"medium",
				3,
				nil,
				now,
				actorID,
				false,
				[]byte(`{"10":"gpt-5.4","20":"claude-sonnet-4-6"}`),
				[]byte(`{"10":["candy_logic"],"20":["candy_logic","pelican_svg"]}`),
				true, quarantineID, recoveryID, 75, 0,
				[]byte("{}"), []byte("{}"), []byte("{}"), []byte("{}"), []byte("{}"), "family", 75, 1, false, false, 15, 2,
			),
		)

	updated, err := repo.UpdateConfig(context.Background(), service.IQDetectionConfig{
		Enabled:         true,
		IntervalMinutes: 30,
		BenchmarkTypes:  []string{service.IQBenchmarkCandyLogic, service.IQBenchmarkPelicanSVG},
		GroupIDs:        []int64{10, 20},
		GroupModels:     map[int64]string{10: "gpt-5.4", 20: "claude-sonnet-4-6"},
		GroupBenchmarks: map[int64][]string{10: {service.IQBenchmarkCandyLogic}, 20: {service.IQBenchmarkCandyLogic, service.IQBenchmarkPelicanSVG}},
		Model:           "gpt-5.4",
		ReasoningEffort: "medium",
		TestsPerGroup:   3,
		UpdatedBy:       &actorID,

		AutoQuarantineEnabled:     true,
		QuarantineGroupID:         &quarantineID,
		RecoveryGroupID:           &recoveryID,
		QuarantineDurationMinutes: 75,
		QuarantineMinAvailable:    0,
	}, 1)
	require.NoError(t, err)
	require.Equal(t, 30, updated.IntervalMinutes)
	require.Equal(t, []string{service.IQBenchmarkCandyLogic, service.IQBenchmarkPelicanSVG}, updated.BenchmarkTypes)
	require.Equal(t, map[int64]string{10: "gpt-5.4", 20: "claude-sonnet-4-6"}, updated.GroupModels)
	require.Equal(t, map[int64][]string{10: {service.IQBenchmarkCandyLogic}, 20: {service.IQBenchmarkCandyLogic, service.IQBenchmarkPelicanSVG}}, updated.GroupBenchmarks)
	require.Equal(t, int64(2), updated.Version)
	require.Equal(t, &actorID, updated.UpdatedBy)
	require.Nil(t, updated.LastScheduledAt)
	require.True(t, updated.AutoQuarantineEnabled)
	require.Equal(t, &quarantineID, updated.QuarantineGroupID)
	require.Equal(t, &recoveryID, updated.RecoveryGroupID)
	require.Equal(t, 75, updated.QuarantineDurationMinutes)
	require.Zero(t, updated.QuarantineMinAvailable)

	// 2. ClaimScheduledWindow uses interval_minutes * INTERVAL '1 minute' and returns benchmark_types + group_models + group_benchmarks
	mock.ExpectQuery(`last_scheduled_at \+ \(interval_minutes \* INTERVAL '1 minute'\) <= \$1[\s\S]+RETURNING[\s\S]+` + iqQuarantineColumnsPattern).
		WithArgs(now).
		WillReturnRows(
			sqlmock.NewRows(iqDetectionConfigRowColumns()).AddRow(
				int64(2),
				true,
				60,
				service.IQBenchmarkCandyLogic,
				pq.Array([]string{service.IQBenchmarkCandyLogic, service.IQBenchmarkPelicanSVG}),
				pq.Array([]int64{10, 20}),
				"gpt-5.4",
				"medium",
				3,
				now,
				now,
				actorID,
				false,
				[]byte(`{"10":"gpt-5.4","20":"claude-sonnet-4-6"}`),
				[]byte(`{"10":["candy_logic"],"20":["pelican_svg"]}`),
				true, quarantineID, nil, 90, 6,
				[]byte("{}"), []byte("{}"), []byte("{}"), []byte("{}"), []byte("{}"), "family", 75, 1, false, false, 15, 2,
			),
		)

	claimedCfg, claimed, err := repo.ClaimScheduledWindow(context.Background(), now)
	require.NoError(t, err)
	require.True(t, claimed)
	require.Equal(t, 60, claimedCfg.IntervalMinutes)
	require.Equal(t, &now, claimedCfg.LastScheduledAt)
	require.True(t, claimedCfg.AutoQuarantineEnabled)
	require.Equal(t, &quarantineID, claimedCfg.QuarantineGroupID)
	require.Nil(t, claimedCfg.RecoveryGroupID)
	require.Equal(t, 90, claimedCfg.QuarantineDurationMinutes)
	require.Equal(t, 6, claimedCfg.QuarantineMinAvailable)
	require.Equal(t, []string{service.IQBenchmarkCandyLogic, service.IQBenchmarkPelicanSVG}, claimedCfg.BenchmarkTypes)
	require.Equal(t, map[int64]string{10: "gpt-5.4", 20: "claude-sonnet-4-6"}, claimedCfg.GroupModels)
	require.Equal(t, map[int64][]string{10: {service.IQBenchmarkCandyLogic}, 20: {service.IQBenchmarkPelicanSVG}}, claimedCfg.GroupBenchmarks)
	require.NoError(t, mock.ExpectationsWereMet())
}

const iqQuarantineColumnsPattern = `auto_quarantine_enabled, quarantine_group_id, recovery_group_id, quarantine_duration_minutes, quarantine_min_available`

func iqDetectionConfigRowColumns() []string {
	return []string{
		"version", "enabled", "interval_minutes", "benchmark_type", "benchmark_types", "group_ids",
		"model", "reasoning_effort", "tests_per_group",
		"last_scheduled_at", "updated_at", "updated_by", "user_visible", "group_models", "group_benchmarks",
		"auto_quarantine_enabled", "quarantine_group_id", "recovery_group_id", "quarantine_duration_minutes", "quarantine_min_available",
		"group_intervals", "group_last_scheduled_at", "group_fingerprint_modes", "group_user_visible", "group_quarantine_groups", "fingerprint_match_mode", "fingerprint_confidence_threshold", "fingerprint_fail_streak", "quarantine_keep_schedulable", "quarantine_recheck_enabled", "quarantine_recheck_interval_minutes", "quarantine_recheck_required_passes",
	}
}

func TestIQDetectionRepository_UserVisibleRoundTrip(t *testing.T) {
	db, mock, err := sqlmock.New(sqlmock.QueryMatcherOption(sqlmock.QueryMatcherRegexp))
	require.NoError(t, err)
	t.Cleanup(func() { _ = db.Close() })

	repo := NewIQDetectionRepository(db)
	now := time.Date(2026, time.November, 20, 9, 0, 0, 0, time.UTC)
	quarantineID, recoveryID := int64(30), int64(40)

	mock.ExpectQuery(`SELECT version, enabled, interval_minutes,[\s\S]+updated_by, user_visible,[\s\S]+group_models[\s\S]+group_benchmarks[\s\S]+` + iqQuarantineColumnsPattern + `[\s\S]+ FROM iq_detection_config`).
		WillReturnRows(sqlmock.NewRows(iqDetectionConfigRowColumns()).AddRow(
			int64(3), false, 720, service.IQBenchmarkCandyLogic,
			pq.Array([]string{service.IQBenchmarkCandyLogic}), pq.Array([]int64{10}),
			"gpt-5.4", "medium", 1, nil, now, nil, true, []byte(`{"10":"gpt-5.4"}`), []byte(`{"10":["pelican_svg"]}`),
			true, quarantineID, recoveryID, 75, 0,
			[]byte("{}"), []byte("{}"), []byte("{}"), []byte("{}"), []byte("{}"), "family", 75, 1, false, false, 15, 2,
		))
	cfg, err := repo.GetConfig(context.Background())
	require.NoError(t, err)
	require.True(t, cfg.UserVisible)
	require.True(t, cfg.AutoQuarantineEnabled)
	require.Equal(t, &quarantineID, cfg.QuarantineGroupID)
	require.Equal(t, &recoveryID, cfg.RecoveryGroupID)
	require.Equal(t, 75, cfg.QuarantineDurationMinutes)
	require.Zero(t, cfg.QuarantineMinAvailable)
	require.Equal(t, map[int64]string{10: "gpt-5.4"}, cfg.GroupModels)
	require.Equal(t, map[int64][]string{10: {service.IQBenchmarkPelicanSVG}}, cfg.GroupBenchmarks)

	mock.ExpectQuery(`UPDATE iq_detection_config[\s\S]+user_visible = \$12,[\s\S]+group_models = \$13,[\s\S]+group_benchmarks = \$14,[\s\S]+WHERE id = 1 AND version = \$11[\s\S]+updated_by, user_visible`).
		WithArgs(
			false, 720, 12, service.IQBenchmarkCandyLogic,
			pq.Array([]string{service.IQBenchmarkCandyLogic}), pq.Array([]int64{10}),
			"gpt-5.4", "medium", 1, nil, int64(3), true, []byte(`{}`), []byte(`{}`),
			false, nil, nil, 180, 10,
			[]byte("{}"), []byte("{}"), []byte("{}"), []byte("{}"), "family", 75, 1, false, false, 15, 2,
		).
		WillReturnRows(sqlmock.NewRows(iqDetectionConfigRowColumns()).AddRow(
			int64(4), false, 720, service.IQBenchmarkCandyLogic,
			pq.Array([]string{service.IQBenchmarkCandyLogic}), pq.Array([]int64{10}),
			"gpt-5.4", "medium", 1, nil, now, nil, true, []byte(`{}`), []byte(`{}`),
			false, nil, nil, 180, 10,
			[]byte("{}"), []byte("{}"), []byte("{}"), []byte("{}"), []byte("{}"), "family", 75, 1, false, false, 15, 2,
		))
	updated, err := repo.UpdateConfig(context.Background(), service.IQDetectionConfig{
		UserVisible:     true,
		IntervalMinutes: 720,
		BenchmarkTypes:  []string{service.IQBenchmarkCandyLogic},
		GroupIDs:        []int64{10},
		Model:           "gpt-5.4",
		ReasoningEffort: "medium",
		TestsPerGroup:   1,

		QuarantineDurationMinutes: 180,
		QuarantineMinAvailable:    10,
	}, 3)
	require.NoError(t, err)
	require.True(t, updated.UserVisible)
	require.False(t, updated.AutoQuarantineEnabled)
	require.Nil(t, updated.QuarantineGroupID)
	require.Nil(t, updated.RecoveryGroupID)
	require.Equal(t, 180, updated.QuarantineDurationMinutes)
	require.Equal(t, 10, updated.QuarantineMinAvailable)
	require.Equal(t, map[int64]string{}, updated.GroupModels)
	require.Equal(t, map[int64][]string{}, updated.GroupBenchmarks)
	require.Equal(t, int64(4), updated.Version)
	require.NoError(t, mock.ExpectationsWereMet())
}

func TestIQDetectionRepository_ListRunsGroupScope(t *testing.T) {
	db, mock, err := sqlmock.New(sqlmock.QueryMatcherOption(sqlmock.QueryMatcherRegexp))
	require.NoError(t, err)
	t.Cleanup(func() { _ = db.Close() })
	repo := NewIQDetectionRepository(db)

	// 非 nil 空集合：直接返回空，不查询数据库
	items, total, err := repo.ListRuns(context.Background(), service.IQDetectionRunFilter{GroupIDs: []int64{}})
	require.NoError(t, err)
	require.Zero(t, total)
	require.Empty(t, items)

	// 指定可见分组集合：作为 $4 bigint[] 下推到 COUNT 与 LIST
	mock.ExpectQuery(`SELECT COUNT\(\*\)[\s\S]+AND \(\$4::bigint\[\] IS NULL OR group_id = ANY\(\$4\)\)`).
		WithArgs(int64(0), "", "", pq.Array([]int64{10, 20})).
		WillReturnRows(sqlmock.NewRows([]string{"count"}).AddRow(int64(0)))
	items, total, err = repo.ListRuns(context.Background(), service.IQDetectionRunFilter{GroupIDs: []int64{10, 20}, Page: 1, PageSize: 20})
	require.NoError(t, err)
	require.Zero(t, total)
	require.Empty(t, items)

	mock.ExpectQuery(`SELECT COUNT\(\*\)[\s\S]+group_id = ANY\(\$4\)`).
		WithArgs(int64(10), "", service.IQBenchmarkPelicanSVG, pq.Array([]int64{10})).
		WillReturnRows(sqlmock.NewRows([]string{"count"}).AddRow(int64(1)))
	mock.ExpectQuery(`FROM iq_detection_runs[\s\S]+AND \(\$4::bigint\[\] IS NULL OR group_id = ANY\(\$4\)\)\s+ORDER BY created_at DESC, id DESC\s+LIMIT \$5 OFFSET \$6`).
		WithArgs(int64(10), "", service.IQBenchmarkPelicanSVG, pq.Array([]int64{10}), 20, 20).
		WillReturnRows(sqlmock.NewRows([]string{"id"}))
	items, total, err = repo.ListRuns(context.Background(), service.IQDetectionRunFilter{GroupID: 10, BenchmarkType: service.IQBenchmarkPelicanSVG, GroupIDs: []int64{10}, Page: 2, PageSize: 20})
	require.NoError(t, err)
	require.Equal(t, int64(1), total)
	require.Empty(t, items)

	// nil：管理端不限制分组，$4 为 NULL
	mock.ExpectQuery(`SELECT COUNT\(\*\)`).
		WithArgs(int64(0), "", "", nil).
		WillReturnRows(sqlmock.NewRows([]string{"count"}).AddRow(int64(0)))
	_, _, err = repo.ListRuns(context.Background(), service.IQDetectionRunFilter{Page: 1, PageSize: 20})
	require.NoError(t, err)
	require.NoError(t, mock.ExpectationsWereMet())
}
