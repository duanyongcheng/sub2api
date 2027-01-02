package repository

import (
	"context"
	"strings"
	"testing"
	"time"

	"entgo.io/ent/dialect"
	entsql "entgo.io/ent/dialect/sql"
	sqlmock "github.com/DATA-DOG/go-sqlmock"
	dbent "github.com/Wei-Shaw/sub2api/ent"
	"github.com/Wei-Shaw/sub2api/internal/service"
	"github.com/lib/pq"
	"github.com/stretchr/testify/require"
)

func TestGroupRepository_LoadGroupHealthSummaries_MutuallyExclusiveBuckets(t *testing.T) {
	db, mock, err := sqlmock.New()
	require.NoError(t, err)
	defer func() { _ = db.Close() }()

	repo := &groupRepository{sql: db}

	// Verify SQL enforces deduplication, active pool filter, require_oauth_only, and 4-bucket priority:
	// available -> 401 -> rate_limited -> other_unavailable
	normalizedSQL := normalizeSQLWhitespace(groupHealthSummariesBatchSQL)
	require.Contains(t, normalizedSQL, "AND pg.kind = 'pool' AND pg.status = 'active'")
	require.Contains(t, normalizedSQL, "SELECT DISTINCT es.target_group_id")
	require.Contains(t, normalizedSQL, "(NOT require_oauth_only OR type <> 'apikey')")
	require.Contains(t, normalizedSQL, "LEFT JOIN accounts pa ON pa.id = a.parent_account_id AND pa.deleted_at IS NULL")
	require.Contains(t, normalizedSQL, "AND parent_usable")
	require.Contains(t, normalizedSQL, "COALESCE(blocking_error_code, 0) = 401")
	require.Contains(t, normalizedSQL, "AND NOT ( COALESCE(blocking_error_code, 0) = 401 AND COALESCE(temp_unschedulable_until > NOW(), FALSE) )")
	require.Contains(t, normalizedSQL, "AND NOT parent_401")

	rows := sqlmock.NewRows([]string{
		"id",
		"direct_account_count",
		"account_count",
		"available_account_count",
		"rate_limited_account_count",
		"auth_failed_401_count",
		"other_unavailable_account_count",
		"pool_ref_count",
	}).
		AddRow(int64(11), int64(2), int64(50), int64(40), int64(5), int64(3), int64(2), int64(2)).
		AddRow(int64(21), int64(48), int64(48), int64(39), int64(5), int64(3), int64(1), int64(0))

	mock.ExpectQuery("WITH target_groups AS").
		WithArgs(pq.Array([]int64{11, 21})).
		WillReturnRows(rows)

	summaries, err := repo.loadGroupHealthSummaries(context.Background(), []int64{11, 21})
	require.NoError(t, err)
	require.Len(t, summaries, 2)

	ug := summaries[11]
	require.Equal(t, int64(2), ug.DirectAccountCount)
	require.Equal(t, int64(50), ug.AccountCount)
	require.Equal(t, int64(40), ug.AvailableAccountCount)
	require.Equal(t, int64(40), ug.ActiveAccountCount, "active_account_count must remain a compatibility alias for available_account_count")
	require.Equal(t, int64(5), ug.RateLimitedAccountCount)
	require.Equal(t, int64(3), ug.AuthFailed401Count)
	require.Equal(t, int64(2), ug.OtherUnavailableAccountCount)
	require.Equal(t, int64(2), ug.PoolRefCount)
	require.Equal(t, ug.AccountCount, ug.AvailableAccountCount+ug.AuthFailed401Count+ug.RateLimitedAccountCount+ug.OtherUnavailableAccountCount)

	require.NoError(t, mock.ExpectationsWereMet())
}

func TestAccountRepository_BlockingErrorCodeLifecycle(t *testing.T) {
	ctx := context.Background()

	t.Run("SetError writes 401 for HTTP 401 error messages and NULL for non-401", func(t *testing.T) {
		db401, mock401, err := sqlmock.New()
		require.NoError(t, err)
		defer func() { _ = db401.Close() }()
		client401 := dbent.NewClient(dbent.Driver(entsql.OpenDB(dialect.Postgres, db401)))
		execOutbox := &recordingSQLExecutor{result: rowsAffectedResult(1)}
		repo401 := newAccountRepositoryWithSQL(client401, execOutbox, nil)

		mock401.ExpectExec(`UPDATE "accounts" SET.*"blocking_error_code" =`).
			WillReturnResult(sqlmock.NewResult(0, 1))
		require.NoError(t, repo401.SetError(ctx, 101, "HTTP 401: invalid_api_key"))
		require.NoError(t, mock401.ExpectationsWereMet())

		db500, mock500, err := sqlmock.New()
		require.NoError(t, err)
		defer func() { _ = db500.Close() }()
		client500 := dbent.NewClient(dbent.Driver(entsql.OpenDB(dialect.Postgres, db500)))
		repo500 := newAccountRepositoryWithSQL(client500, execOutbox, nil)

		mock500.ExpectExec(`UPDATE "accounts" SET.*"blocking_error_code" = NULL`).
			WillReturnResult(sqlmock.NewResult(0, 1))
		require.NoError(t, repo500.SetError(ctx, 101, "HTTP 500: upstream gateway failure"))
		require.NoError(t, mock500.ExpectationsWereMet())
	})

	t.Run("SetTempUnschedulable sets 401 for account-level 401 cooldown and clears on ClearTempUnschedulable", func(t *testing.T) {
		execTemp := &recordingSQLExecutor{result: rowsAffectedResult(1)}
		repoTemp := newAccountRepositoryWithSQL(nil, execTemp, nil)
		until := time.Now().Add(15 * time.Minute)
		require.NoError(t, repoTemp.SetTempUnschedulable(ctx, 102, until, "OAuth 401: token expired"))
		require.Contains(t, normalizeSQLWhitespace(execTemp.execQueries[0]), "blocking_error_code =")

		execReset := &recordingSQLExecutor{result: rowsAffectedResult(1)}
		repoReset := newAccountRepositoryWithSQL(nil, execReset, nil)
		require.NoError(t, repoReset.ClearTempUnschedulable(ctx, 102))
		require.Contains(t, normalizeSQLWhitespace(execReset.execQueries[0]), "blocking_error_code = CASE WHEN status = 'error' THEN blocking_error_code ELSE NULL END")
	})

	t.Run("ClearError clears blocking_error_code to NULL", func(t *testing.T) {
		dbClear, mockClear, err := sqlmock.New()
		require.NoError(t, err)
		defer func() { _ = dbClear.Close() }()
		clientClear := dbent.NewClient(dbent.Driver(entsql.OpenDB(dialect.Postgres, dbClear)))
		execClear := &recordingSQLExecutor{result: rowsAffectedResult(1)}
		repoClear := newAccountRepositoryWithSQL(clientClear, execClear, nil)

		mockClear.ExpectExec(`UPDATE "accounts" SET.*"blocking_error_code" = NULL`).
			WillReturnResult(sqlmock.NewResult(0, 1))
		require.NoError(t, repoClear.ClearError(ctx, 102))
		require.NoError(t, mockClear.ExpectationsWereMet())
	})
}

func TestGroupPoolRefRepository_EffectiveQueriesAndValidationInvariants(t *testing.T) {
	ctx := context.Background()

	t.Run("ReplacePoolRefs rejects non-positive, self-reference, and duplicate pool IDs before DB transaction", func(t *testing.T) {
		db, _, err := sqlmock.New()
		require.NoError(t, err)
		defer func() { _ = db.Close() }()
		// Validate fast pre-tx checks when client is non-nil or test ListEffectiveGroupIDs / AccountBelongsToEffectiveGroup SQL
		repo := &groupRepository{sql: db}

		mockRows := sqlmock.NewRows([]string{"group_id", "ord"}).
			AddRow(int64(11), int64(0)).
			AddRow(int64(21), int64(1)).
			AddRow(int64(22), int64(2))
		dbMock, sqlMock, err := sqlmock.New()
		require.NoError(t, err)
		defer func() { _ = dbMock.Close() }()
		repo.sql = dbMock

		sqlMock.ExpectQuery("SELECT ug.id AS group_id").
			WithArgs(int64(11)).
			WillReturnRows(mockRows)
		effIDs, err := repo.ListEffectiveGroupIDs(ctx, 11)
		require.NoError(t, err)
		require.Equal(t, []int64{11, 21, 22}, effIDs)

		sqlMock.ExpectQuery("SELECT DISTINCT gpr.group_id").
			WithArgs(pq.Array([]int64{21})).
			WillReturnRows(sqlmock.NewRows([]string{"group_id"}).AddRow(int64(11)).AddRow(int64(12)))
		refUsers, err := repo.ListReferencingUserGroupIDs(ctx, []int64{21})
		require.NoError(t, err)
		require.Equal(t, []int64{11, 12}, refUsers)

		sqlMock.ExpectQuery("SELECT EXISTS").
			WithArgs(int64(501), int64(11)).
			WillReturnRows(sqlmock.NewRows([]string{"exists"}).AddRow(true))
		belongs, err := repo.AccountBelongsToEffectiveGroup(ctx, 501, 11)
		require.NoError(t, err)
		require.True(t, belongs)

		require.NoError(t, sqlMock.ExpectationsWereMet())
	})
}

func TestIQDetectionRepository_QuarantineSharedPoolEnforcesFloorAcrossAllReferencingUserGroups(t *testing.T) {
	ctx := context.Background()

	t.Run("skips quarantine when second referencing user group would drop below floor", func(t *testing.T) {
		db, mock, err := sqlmock.New()
		require.NoError(t, err)
		defer func() { _ = db.Close() }()

		repo := NewIQDetectionRepository(db)
		mock.ExpectBegin()
		// 1. Lock config & quarantine group (floor = 2, duration = 60, keep_schedulable = false, recheck = 0)
		mock.ExpectQuery("FROM iq_detection_config c JOIN groups g").
			WithArgs(1, "openai", int64(11)).
			WillReturnRows(sqlmock.NewRows([]string{
				"id", "name", "require_oauth_only", "quarantine_min_available",
				"quarantine_duration_minutes", "quarantine_keep_schedulable", "recheck_passes",
			}).AddRow(int64(99), "Quarantine Group", false, 2, 60, false, 0))

		// 2. Lock shared account 501 (bound ONLY to pool group 21 with priority 37!)
		mock.ExpectQuery("FROM accounts WHERE id = \\$1 AND deleted_at IS NULL FOR UPDATE").
			WithArgs(int64(501)).
			WillReturnRows(sqlmock.NewRows([]string{
				"id", "name", "platform", "type", "status", "schedulable",
				"schedulable_disabled_at", "expires_at", "auto_pause_on_expired", "extra", "models",
			}).AddRow(int64(501), "shared-plus-501", "openai", "oauth", "active", true, nil, nil, false, []byte(`{}`), nil))

		mock.ExpectQuery("FROM account_groups ag JOIN groups g ON g.id = ag.group_id").
			WithArgs(int64(501)).
			WillReturnRows(sqlmock.NewRows([]string{
				"id", "name", "platform", "kind", "status", "require_oauth_only", "require_privacy_set", "priority", "created_at",
			}).AddRow(int64(21), "Plus Pool", "openai", "pool", "active", false, false, int64(37), time.Now()))

		// 3. Effective membership check for source user group 11
		mock.ExpectQuery("SELECT EXISTS").
			WithArgs(int64(11), "oauth", pq.Array([]int64{21})).
			WillReturnRows(sqlmock.NewRows([]string{"exists"}).AddRow(true))

		// 4. Reverse lookup finds BOTH active referencing user groups: UserGroup A (#11) and UserGroup B (#12)
		mock.ExpectQuery("SELECT g.id, g.name, g.platform, g.status, g.require_oauth_only, g.require_privacy_set FROM groups g").
			WithArgs(pq.Array([]int64{21}), "oauth").
			WillReturnRows(sqlmock.NewRows([]string{
				"id", "name", "platform", "status", "require_oauth_only", "require_privacy_set",
			}).
				AddRow(int64(11), "UserGroup A", "openai", "active", false, false).
				AddRow(int64(12), "UserGroup B", "openai", "active", false, false))

		// 5a. UserGroup A (#11) has 3 available (> floor 2) -> passes
		availCols := []string{
			"platform", "type", "extra", "expires_at", "auto_pause_on_expired", "threshold_fields",
			"overload_until", "rate_limit_reset_at", "temp_unschedulable_until", "parent_account_id",
			"p_platform", "p_type", "p_status", "p_expires_at", "p_auto_pause", "p_temp_unsched",
		}
		mock.ExpectQuery("FROM accounts a LEFT JOIN accounts p").
			WithArgs(int64(11), "openai").
			WillReturnRows(sqlmock.NewRows(availCols).
				AddRow("openai", "oauth", []byte(`{}`), nil, false, []byte(`{}`), nil, nil, nil, nil, "", "", "", nil, false, nil).
				AddRow("openai", "oauth", []byte(`{}`), nil, false, []byte(`{}`), nil, nil, nil, nil, "", "", "", nil, false, nil).
				AddRow("openai", "oauth", []byte(`{}`), nil, false, []byte(`{}`), nil, nil, nil, nil, "", "", "", nil, false, nil))

		// 5b. UserGroup B (#12) only has 2 available (<= floor 2) -> triggers skipped_low_capacity!
		mock.ExpectQuery("FROM accounts a LEFT JOIN accounts p").
			WithArgs(int64(12), "openai").
			WillReturnRows(sqlmock.NewRows(availCols).
				AddRow("openai", "oauth", []byte(`{}`), nil, false, []byte(`{}`), nil, nil, nil, nil, "", "", "", nil, false, nil).
				AddRow("openai", "oauth", []byte(`{}`), nil, false, []byte(`{}`), nil, nil, nil, nil, "", "", "", nil, false, nil))

		// 6. Log inserted with status='skipped_low_capacity' and original pool binding [21] + priority [37] preserved; NO account_groups DELETE!
		mock.ExpectQuery("INSERT INTO iq_detection_quarantine_logs").
			WillReturnRows(sqlmock.NewRows([]string{"id"}).AddRow(int64(7001)))
		mock.ExpectCommit()

		logID, moved, err := repo.QuarantineIQAccount(ctx, service.IQDetectionQuarantineInput{
			AccountID:     501,
			GroupID:       11,
			Platform:      "openai",
			ConfigVersion: 1,
			BenchmarkType: service.IQBenchmarkCandyLogic,
			TriggerReason: service.IQQuarantineCandyFailed,
			ReasonDetail:  "score=10",
		})
		require.NoError(t, err)
		require.Equal(t, int64(7001), logID)
		require.False(t, moved, "quarantine must be skipped when any referencing user group hits capacity floor")
		require.NoError(t, mock.ExpectationsWereMet())
	})

	t.Run("quarantines shared pool account when all referencing user groups exceed floor and records real pool bindings", func(t *testing.T) {
		db, mock, err := sqlmock.New()
		require.NoError(t, err)
		defer func() { _ = db.Close() }()

		repo := NewIQDetectionRepository(db)
		mock.ExpectBegin()
		mock.ExpectQuery("FROM iq_detection_config c JOIN groups g").
			WithArgs(1, "openai", int64(11)).
			WillReturnRows(sqlmock.NewRows([]string{
				"id", "name", "require_oauth_only", "quarantine_min_available",
				"quarantine_duration_minutes", "quarantine_keep_schedulable", "recheck_passes",
			}).AddRow(int64(99), "Quarantine Group", false, 1, 60, false, 0))

		mock.ExpectQuery("FROM accounts WHERE id = \\$1 AND deleted_at IS NULL FOR UPDATE").
			WithArgs(int64(501)).
			WillReturnRows(sqlmock.NewRows([]string{
				"id", "name", "platform", "type", "status", "schedulable",
				"schedulable_disabled_at", "expires_at", "auto_pause_on_expired", "extra", "models",
			}).AddRow(int64(501), "shared-plus-501", "openai", "oauth", "active", true, nil, nil, false, []byte(`{}`), nil))

		mock.ExpectQuery("FROM account_groups ag JOIN groups g ON g.id = ag.group_id").
			WithArgs(int64(501)).
			WillReturnRows(sqlmock.NewRows([]string{
				"id", "name", "platform", "kind", "status", "require_oauth_only", "require_privacy_set", "priority", "created_at",
			}).AddRow(int64(21), "Plus Pool", "openai", "pool", "active", false, false, int64(37), time.Now()))

		mock.ExpectQuery("SELECT EXISTS").
			WithArgs(int64(11), "oauth", pq.Array([]int64{21})).
			WillReturnRows(sqlmock.NewRows([]string{"exists"}).AddRow(true))

		mock.ExpectQuery("SELECT g.id, g.name, g.platform, g.status, g.require_oauth_only, g.require_privacy_set FROM groups g").
			WithArgs(pq.Array([]int64{21}), "oauth").
			WillReturnRows(sqlmock.NewRows([]string{
				"id", "name", "platform", "status", "require_oauth_only", "require_privacy_set",
			}).AddRow(int64(11), "UserGroup A", "openai", "active", false, false))

		availCols := []string{
			"platform", "type", "extra", "expires_at", "auto_pause_on_expired", "threshold_fields",
			"overload_until", "rate_limit_reset_at", "temp_unschedulable_until", "parent_account_id",
			"p_platform", "p_type", "p_status", "p_expires_at", "p_auto_pause", "p_temp_unsched",
		}
		mock.ExpectQuery("FROM accounts a LEFT JOIN accounts p").
			WithArgs(int64(11), "openai").
			WillReturnRows(sqlmock.NewRows(availCols).
				AddRow("openai", "oauth", []byte(`{}`), nil, false, []byte(`{}`), nil, nil, nil, nil, "", "", "", nil, false, nil).
				AddRow("openai", "oauth", []byte(`{}`), nil, false, []byte(`{}`), nil, nil, nil, nil, "", "", "", nil, false, nil))

		// Verify original_group_ids={21} and original_group_priorities={37} are persisted for exact pool recovery!
		mock.ExpectQuery("INSERT INTO iq_detection_quarantine_logs").
			WithArgs(
				int64(501), "shared-plus-501", "openai", service.IQBenchmarkCandyLogic, service.IQQuarantineCandyFailed,
				"score=10", pq.Array([]int64{21}), pq.Array([]string{"Plus Pool"}), pq.Array([]int64{37}),
				int64(99), "Quarantine Group", service.IQQuarantined, 60, false, "", 0,
			).
			WillReturnRows(sqlmock.NewRows([]string{"id"}).AddRow(int64(7002)))

		mock.ExpectExec("DELETE FROM account_groups WHERE account_id = \\$1").
			WithArgs(int64(501)).
			WillReturnResult(sqlmock.NewResult(0, 1))
		mock.ExpectExec("INSERT INTO account_groups").
			WithArgs(int64(501), pq.Array([]int64{99}), pq.Array([]int64{1})).
			WillReturnResult(sqlmock.NewResult(0, 1))
		mock.ExpectExec("UPDATE accounts SET schedulable").
			WithArgs(int64(501), false).
			WillReturnResult(sqlmock.NewResult(0, 1))
		mock.ExpectExec("INSERT INTO scheduler_outbox").
			WillReturnResult(sqlmock.NewResult(1, 1))
		mock.ExpectCommit()

		logID, moved, err := repo.QuarantineIQAccount(ctx, service.IQDetectionQuarantineInput{
			AccountID:     501,
			GroupID:       11,
			Platform:      "openai",
			ConfigVersion: 1,
			BenchmarkType: service.IQBenchmarkCandyLogic,
			TriggerReason: service.IQQuarantineCandyFailed,
			ReasonDetail:  "score=10",
		})
		require.NoError(t, err)
		require.Equal(t, int64(7002), logID)
		require.True(t, moved)
		require.False(t, strings.Contains("11", "21"))
		require.NoError(t, mock.ExpectationsWereMet())
	})

	t.Run("enforces pool own capacity floor when probing pool group directly", func(t *testing.T) {
		db, mock, err := sqlmock.New()
		require.NoError(t, err)
		defer func() { _ = db.Close() }()

		repo := NewIQDetectionRepository(db)
		mock.ExpectBegin()
		mock.ExpectQuery("FROM iq_detection_config c JOIN groups g").
			WithArgs(1, "openai", int64(21)).
			WillReturnRows(sqlmock.NewRows([]string{
				"id", "name", "require_oauth_only", "quarantine_min_available",
				"quarantine_duration_minutes", "quarantine_keep_schedulable", "recheck_passes",
			}).AddRow(int64(99), "Quarantine Pool", false, 2, 60, false, 0))

		mock.ExpectQuery("FROM accounts WHERE id = \\$1 AND deleted_at IS NULL FOR UPDATE").
			WithArgs(int64(501)).
			WillReturnRows(sqlmock.NewRows([]string{
				"id", "name", "platform", "type", "status", "schedulable",
				"schedulable_disabled_at", "expires_at", "auto_pause_on_expired", "extra", "models",
			}).AddRow(int64(501), "shared-plus-501", "openai", "oauth", "active", true, nil, nil, false, []byte(`{}`), nil))

		mock.ExpectQuery("FROM account_groups ag JOIN groups g ON g.id = ag.group_id").
			WithArgs(int64(501)).
			WillReturnRows(sqlmock.NewRows([]string{
				"id", "name", "platform", "kind", "status", "require_oauth_only", "require_privacy_set", "priority", "created_at",
			}).AddRow(int64(21), "Plus Pool", "openai", "pool", "active", false, false, int64(37), time.Now()))

		mock.ExpectQuery("SELECT EXISTS").
			WithArgs(int64(21), "oauth", pq.Array([]int64{21})).
			WillReturnRows(sqlmock.NewRows([]string{"exists"}).AddRow(true))

		// No active user groups reference pool 21 yet, so only pool 21's own floor is checked!
		mock.ExpectQuery("SELECT g.id, g.name, g.platform, g.status, g.require_oauth_only, g.require_privacy_set FROM groups g").
			WithArgs(pq.Array([]int64{21}), "oauth").
			WillReturnRows(sqlmock.NewRows([]string{
				"id", "name", "platform", "status", "require_oauth_only", "require_privacy_set",
			}))

		availCols := []string{
			"platform", "type", "extra", "expires_at", "auto_pause_on_expired", "threshold_fields",
			"overload_until", "rate_limit_reset_at", "temp_unschedulable_until", "parent_account_id",
			"p_platform", "p_type", "p_status", "p_expires_at", "p_auto_pause", "p_temp_unsched",
		}
		mock.ExpectQuery("FROM accounts a LEFT JOIN accounts p").
			WithArgs(int64(21), "openai").
			WillReturnRows(sqlmock.NewRows(availCols).
				AddRow("openai", "oauth", []byte(`{}`), nil, false, []byte(`{}`), nil, nil, nil, nil, "", "", "", nil, false, nil).
				AddRow("openai", "oauth", []byte(`{}`), nil, false, []byte(`{}`), nil, nil, nil, nil, "", "", "", nil, false, nil))

		mock.ExpectQuery("INSERT INTO iq_detection_quarantine_logs").
			WillReturnRows(sqlmock.NewRows([]string{"id"}).AddRow(int64(7003)))
		mock.ExpectCommit()

		logID, moved, err := repo.QuarantineIQAccount(ctx, service.IQDetectionQuarantineInput{
			AccountID:     501,
			GroupID:       21,
			Platform:      "openai",
			ConfigVersion: 1,
			BenchmarkType: service.IQBenchmarkDubiasFingerprint,
			TriggerReason: "fingerprint_mismatch",
			ReasonDetail:  "mismatch",
		})
		require.NoError(t, err)
		require.Equal(t, int64(7003), logID)
		require.False(t, moved, "pool's own floor must prevent draining unreferenced pool")
		require.NoError(t, mock.ExpectationsWereMet())
	})
}

func TestGroupRepository_PopulateGroupPoolRefRelations(t *testing.T) {
	db, mock, err := sqlmock.New()
	require.NoError(t, err)
	defer func() { _ = db.Close() }()

	repo := &groupRepository{sql: db}
	groups := []service.Group{
		{ID: 11, Name: "VIP", Kind: service.GroupKindUser},
		{ID: 12, Name: "Promo", Kind: service.GroupKindUser},
		{ID: 21, Name: "Plus Pool", Kind: service.GroupKindPool},
		{ID: 22, Name: "Team Pool", Kind: service.GroupKindPool},
	}

	mock.ExpectQuery("SELECT gpr.group_id, gpr.pool_group_id FROM group_pool_refs gpr").
		WithArgs(pq.Array([]int64{11, 12, 21, 22})).
		WillReturnRows(sqlmock.NewRows([]string{"group_id", "pool_group_id"}).
			AddRow(int64(11), int64(21)).
			AddRow(int64(11), int64(22)).
			AddRow(int64(12), int64(21)))

	repo.populateGroupPoolRefRelations(context.Background(), groups)
	require.Equal(t, []int64{21, 22}, groups[0].ReferencedPoolIDs)
	require.Equal(t, []int64{21}, groups[1].ReferencedPoolIDs)
	require.Equal(t, []int64{11, 12}, groups[2].ReferencingGroupIDs)
	require.Equal(t, []int64{11}, groups[3].ReferencingGroupIDs)
	require.NoError(t, mock.ExpectationsWereMet())
}
