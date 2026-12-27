package repository

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"slices"
	"time"

	"github.com/Wei-Shaw/sub2api/internal/service"
	"github.com/lib/pq"
)

func (r *iqDetectionRepository) CountQuarantinedAccounts(ctx context.Context) (int64, error) {
	var total int64
	err := r.db.QueryRowContext(ctx, `SELECT COUNT(*) FROM iq_detection_quarantine_logs WHERE status = 'quarantined'`).Scan(&total)
	return total, err
}

func (r *iqDetectionRepository) ListQuarantineLogs(ctx context.Context, filter service.IQDetectionQuarantineFilter) ([]service.IQDetectionQuarantineLog, int64, error) {
	const from = ` FROM iq_detection_quarantine_logs
		WHERE ($1 = '' OR status = $1) AND ($2 = '' OR trigger_reason = $2)`
	var total int64
	err := r.db.QueryRowContext(ctx, "SELECT COUNT(*)"+from, filter.Status, filter.TriggerReason).Scan(&total)
	if err != nil {
		return nil, 0, err
	}
	rows, err := r.db.QueryContext(ctx, `SELECT `+iqLogColumns+from+`
		ORDER BY created_at DESC, id DESC LIMIT $3 OFFSET $4`,
		filter.Status, filter.TriggerReason, filter.PageSize, (filter.Page-1)*filter.PageSize)
	if err != nil {
		return nil, 0, err
	}
	defer func() { _ = rows.Close() }()

	items := make([]service.IQDetectionQuarantineLog, 0, filter.PageSize)
	for rows.Next() {
		var item service.IQDetectionQuarantineLog
		if err := scanIQLog(rows, &item); err != nil {
			return nil, 0, err
		}
		items = append(items, item)
	}
	return items, total, rows.Err()
}

const iqLogColumns = `id, account_id, account_name, platform, run_id, benchmark_type,
		trigger_reason, reason_detail, original_group_ids, original_group_names, quarantine_group_id,
		quarantine_group_name, restored_group_ids, restored_group_names, status,
		quarantined_at, recover_after, recovered_at, created_at, keep_schedulable, requested_model,
		recheck_pass_count, recheck_required_passes, last_rechecked_at`

func scanIQLog(row interface{ Scan(...any) error }, item *service.IQDetectionQuarantineLog) error {
	return row.Scan(&item.ID, &item.AccountID, &item.AccountName, &item.Platform, &item.RunID, &item.BenchmarkType,
		&item.TriggerReason, &item.ReasonDetail, pq.Array(&item.OriginalGroupIDs), pq.Array(&item.OriginalGroupNames),
		&item.QuarantineGroupID, &item.QuarantineGroupName, pq.Array(&item.RestoredGroupIDs), pq.Array(&item.RestoredGroupNames),
		&item.Status, &item.QuarantinedAt, &item.RecoverAfter, &item.RecoveredAt, &item.CreatedAt, &item.KeepSchedulable, &item.RequestedModel,
		&item.RecheckPassCount, &item.RecheckRequiredPasses, &item.LastRecheckedAt)
}

func (r *iqDetectionRepository) GetQuarantineLog(ctx context.Context, id int64) (*service.IQDetectionQuarantineLog, error) {
	var item service.IQDetectionQuarantineLog
	err := scanIQLog(r.db.QueryRowContext(ctx, `SELECT `+iqLogColumns+` FROM iq_detection_quarantine_logs WHERE id=$1`, id), &item)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, service.ErrIQLogNotFound
	}
	if err != nil {
		return nil, err
	}
	return &item, nil
}

type iqAccountState struct {
	service.Account
	disabledAt *time.Time
	groups     []iqGroupBinding
}

type iqGroupBinding struct {
	service.Group
	priority int64
	boundAt  time.Time
}

// 先锁账号，再读取并锁定所有当前绑定。账号行锁也阻止通过外键并发新增关联。
func lockIQAccount(ctx context.Context, tx *sql.Tx, id int64) (*iqAccountState, error) {
	a := &iqAccountState{}
	var extra, models []byte
	err := tx.QueryRowContext(ctx, `
		SELECT id, name, platform, type, status, schedulable, schedulable_disabled_at, expires_at, auto_pause_on_expired,
		       CASE WHEN platform = 'ollama_cloud' THEN extra ELSE '{}'::jsonb END,
		       CASE WHEN platform = 'ollama_cloud' THEN jsonb_build_object('model_mapping', credentials->'model_mapping') END
		FROM accounts WHERE id = $1 AND deleted_at IS NULL FOR UPDATE`, id).
		Scan(&a.ID, &a.Name, &a.Platform, &a.Type, &a.Status, &a.Schedulable, &a.disabledAt, &a.ExpiresAt, &a.AutoPauseOnExpired,
			&extra, &models)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	if err := json.Unmarshal(extra, &a.Extra); err != nil {
		return nil, err
	}
	if len(models) > 0 {
		if err := json.Unmarshal(models, &a.Credentials); err != nil {
			return nil, err
		}
	}
	rows, err := tx.QueryContext(ctx, `
		SELECT g.id, g.name, g.platform, g.status, g.require_oauth_only, g.require_privacy_set, ag.priority, ag.created_at
		FROM account_groups ag JOIN groups g ON g.id = ag.group_id
		WHERE ag.account_id = $1 AND g.deleted_at IS NULL
		ORDER BY g.id FOR SHARE OF g FOR UPDATE OF ag`, id)
	if err != nil {
		return nil, err
	}
	defer func() { _ = rows.Close() }()
	for rows.Next() {
		var group iqGroupBinding
		if err := rows.Scan(&group.ID, &group.Name, &group.Platform, &group.Status, &group.RequireOAuthOnly,
			&group.RequirePrivacySet, &group.priority, &group.boundAt); err != nil {
			return nil, err
		}
		a.groups = append(a.groups, group)
	}
	return a, rows.Err()
}

func iqBindingSnapshot(groups []iqGroupBinding) (ids []int64, names []string, priorities []int64) {
	for _, g := range groups {
		ids = append(ids, g.ID)
		names = append(names, g.Name)
		priorities = append(priorities, g.priority)
	}
	return ids, names, priorities
}

// 只投影调度判断所需字段，避免移组时重复加载整个分组的凭证和代理。
func iqAvailableCount(ctx context.Context, tx *sql.Tx, group *service.Group, floor int, thresholds map[string]int) (int, error) {
	rows, err := tx.QueryContext(ctx, `
		SELECT a.platform, a.type, a.extra, a.expires_at, a.auto_pause_on_expired,
		       jsonb_build_object('account_scheduling_threshold', a.credentials->'account_scheduling_threshold',
		           'email', a.credentials->'email', 'chatgpt_account_id', a.credentials->'chatgpt_account_id',
		           'workspace_id', COALESCE(a.credentials->'workspace_id', a.credentials->'chatgpt_workspace_id',
		               a.credentials->'organization_id', a.credentials->'org_id')),
		       a.overload_until, a.rate_limit_reset_at, a.temp_unschedulable_until, a.parent_account_id,
		       COALESCE(p.platform,''), COALESCE(p.type,''), COALESCE(p.status,''),
		       p.expires_at, COALESCE(p.auto_pause_on_expired, false), p.temp_unschedulable_until
		FROM account_groups ag JOIN accounts a ON a.id = ag.account_id
		LEFT JOIN accounts p ON p.id = a.parent_account_id AND p.deleted_at IS NULL
		WHERE ag.group_id = $1 AND a.deleted_at IS NULL AND a.status = 'active' AND a.schedulable
		  AND (a.platform = $2 OR $2 = 'composite' OR
		      ($2 IN ('anthropic', 'gemini') AND a.platform = 'antigravity' AND a.extra->'mixed_scheduling' = 'true'::jsonb))
		ORDER BY a.id FOR SHARE OF a, ag`, group.ID, group.Platform)
	if err != nil {
		return 0, err
	}
	defer func() { _ = rows.Close() }()
	count := 0
	for rows.Next() {
		a := service.Account{Status: service.StatusActive, Schedulable: true}
		var parent service.Account
		var extra, thresholdFields []byte
		if err := rows.Scan(&a.Platform, &a.Type, &extra, &a.ExpiresAt, &a.AutoPauseOnExpired,
			&thresholdFields,
			&a.OverloadUntil, &a.RateLimitResetAt, &a.TempUnschedulableUntil, &a.ParentAccountID,
			&parent.Platform, &parent.Type, &parent.Status, &parent.ExpiresAt, &parent.AutoPauseOnExpired, &parent.TempUnschedulableUntil); err != nil {
			return 0, err
		}
		if err := json.Unmarshal(extra, &a.Extra); err != nil {
			return 0, err
		}
		if err := json.Unmarshal(thresholdFields, &a.Credentials); err != nil {
			return 0, err
		}
		if service.IQDetectionAccountAvailable(ctx, &a, group, thresholds) && service.IQDetectionParentAvailable(&a, &parent) {
			count++
			if count > floor {
				break
			}
		}
	}
	return count, rows.Err()
}

// 绑定按原优先级恢复，账号、绑定、日志和调度通知共用事务。调用者已锁定目标分组。
func moveIQAccount(ctx context.Context, tx *sql.Tx, a *iqAccountState, targets []iqGroupBinding, enable bool) error {
	if len(targets) == 0 {
		return service.ErrGroupNotFound
	}
	oldIDs, _, _ := iqBindingSnapshot(a.groups)
	newIDs, _, priorities := iqBindingSnapshot(targets)
	if _, err := tx.ExecContext(ctx, `DELETE FROM account_groups WHERE account_id = $1`, a.ID); err != nil {
		return err
	}
	if _, err := tx.ExecContext(ctx, `
		INSERT INTO account_groups (account_id, group_id, priority)
		SELECT $1, group_id, priority FROM unnest($2::bigint[], $3::int[]) AS t(group_id, priority)`,
		a.ID, pq.Array(newIDs), pq.Array(priorities)); err != nil {
		return err
	}
	if _, err := tx.ExecContext(ctx, `UPDATE accounts SET schedulable = $2, updated_at = NOW() WHERE id = $1`, a.ID, enable); err != nil {
		return err
	}
	return enqueueSchedulerOutbox(ctx, tx, service.SchedulerOutboxEventAccountGroupsChanged, &a.ID, nil,
		buildSchedulerGroupPayload(mergeGroupIDs(oldIDs, newIDs)))
}

// QuarantineIQAccount 先锁单例配置，跨实例串行执行保底检查和移组。
// READ COMMITTED 下等待者的后续查询会看到前一笔已提交的移组结果。
func (r *iqDetectionRepository) QuarantineIQAccount(ctx context.Context, input service.IQDetectionQuarantineInput) (int64, bool, error) {
	tx, err := r.db.BeginTx(ctx, nil)
	if err != nil {
		return 0, false, err
	}
	defer func() { _ = tx.Rollback() }()
	var quarantine iqGroupBinding
	var floor, minutes, recheckPasses int
	var keepSchedulable bool
	err = tx.QueryRowContext(ctx, `
		SELECT g.id, g.name, g.require_oauth_only, c.quarantine_min_available, c.quarantine_duration_minutes,
		       c.quarantine_keep_schedulable,
		       CASE WHEN c.quarantine_recheck_enabled THEN c.quarantine_recheck_required_passes ELSE 0 END
		FROM iq_detection_config c JOIN groups g ON g.id = COALESCE(
		    NULLIF((c.group_quarantine_groups ->> ($3::bigint)::text)::bigint, 0), c.quarantine_group_id)
		WHERE c.id = 1 AND c.version = $1 AND c.auto_quarantine_enabled
		  AND g.platform = $2 AND g.deleted_at IS NULL AND g.id <> $3
		FOR UPDATE OF c FOR SHARE OF g`, input.ConfigVersion, input.Platform, input.GroupID).
		Scan(&quarantine.ID, &quarantine.Name, &quarantine.RequireOAuthOnly, &floor, &minutes, &keepSchedulable, &recheckPasses)
	if errors.Is(err, sql.ErrNoRows) {
		return 0, false, nil
	}
	if err != nil {
		return 0, false, err
	}
	account, err := lockIQAccount(ctx, tx, input.AccountID)
	if err != nil || account == nil || !account.IsActive() || !account.Schedulable || account.Platform != input.Platform {
		return 0, false, err
	}
	if quarantine.RequireOAuthOnly && account.Type == service.AccountTypeAPIKey {
		return 0, false, nil
	}
	ids, names, priorities := iqBindingSnapshot(account.groups)
	if !slices.Contains(ids, input.GroupID) || slices.Contains(ids, quarantine.ID) {
		return 0, false, nil
	}

	status := service.IQQuarantined
	detail := input.ReasonDetail
	for i := range account.groups {
		group := &account.groups[i].Group
		if !group.IsActive() || floor == 0 {
			continue
		}
		available, err := iqAvailableCount(ctx, tx, group, floor, input.SchedulingThresholds)
		if err != nil {
			return 0, false, err
		}
		if available <= floor {
			status = service.IQSkippedLowCapacity
			detail = fmt.Sprintf("分组 %s (#%d) 可用 %d，保底 %d。%s", group.Name, group.ID, available, floor, detail)
			break
		}
	}
	var logID int64
	err = tx.QueryRowContext(ctx, `
		INSERT INTO iq_detection_quarantine_logs
			(account_id, account_name, platform, benchmark_type, trigger_reason, reason_detail,
			 original_group_ids, original_group_names, original_group_priorities, quarantine_group_id,
			 quarantine_group_name, status, recover_after, keep_schedulable, requested_model, recheck_required_passes)
		VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11,$12,
			CASE WHEN $12::varchar = 'quarantined' AND $16::int = 0 THEN NOW() + $13::int * INTERVAL '1 minute' END, $14, $15, $16)
		RETURNING id`, account.ID, account.Name, account.Platform, input.BenchmarkType, input.TriggerReason,
		detail, pq.Array(ids), pq.Array(names), pq.Array(priorities), quarantine.ID, quarantine.Name, status, minutes, keepSchedulable, input.RequestedModel, recheckPasses).Scan(&logID)
	if err != nil {
		return 0, false, err
	}
	moved := status == service.IQQuarantined
	if moved {
		quarantine.priority = 1
		if err := moveIQAccount(ctx, tx, account, []iqGroupBinding{quarantine}, keepSchedulable); err != nil {
			return 0, false, err
		}
	}
	if err := tx.Commit(); err != nil {
		return 0, false, err
	}
	return logID, moved, nil
}
