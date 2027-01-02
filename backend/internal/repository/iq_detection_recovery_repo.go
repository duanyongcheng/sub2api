package repository

import (
	"context"
	"database/sql"
	"errors"
	"time"

	"github.com/Wei-Shaw/sub2api/internal/service"
	"github.com/lib/pq"
)

func (r *iqDetectionRepository) ListDueQuarantineRechecks(ctx context.Context) ([]int64, error) {
	rows, err := r.db.QueryContext(ctx, `
		SELECT l.id FROM iq_detection_quarantine_logs l JOIN iq_detection_config c ON c.id = 1
		WHERE l.status = 'quarantined' AND c.quarantine_recheck_enabled
		  AND (l.last_rechecked_at IS NULL OR l.last_rechecked_at + c.quarantine_recheck_interval_minutes * INTERVAL '1 minute' <= NOW())
		ORDER BY l.last_rechecked_at NULLS FIRST, l.id`)
	if err != nil {
		return nil, err
	}
	return scanIQIDs(rows)
}

// 已隔离账号按记录到期，即使后来关闭自动隔离也继续恢复。人工停调同时满足
// “仅在降智组”和“已停调”满指定时长才生效。每个候选在事务内重新核对。
func (r *iqDetectionRepository) ListIQRecoveryCandidates(ctx context.Context) ([]int64, error) {
	rows, err := r.db.QueryContext(ctx, `
		SELECT l.account_id
		FROM iq_detection_quarantine_logs l
		LEFT JOIN accounts a ON a.id = l.account_id AND a.deleted_at IS NULL
		LEFT JOIN account_groups ag ON ag.account_id = l.account_id AND ag.group_id = l.quarantine_group_id
		WHERE l.status = 'quarantined' AND (
			(l.recheck_required_passes = 0 AND l.recover_after <= NOW()
			 AND NOT (SELECT quarantine_recheck_enabled FROM iq_detection_config WHERE id = 1))
			OR a.id IS NULL OR a.status <> 'active' OR a.platform <> l.platform OR a.schedulable <> l.keep_schedulable
			OR (a.auto_pause_on_expired AND a.expires_at <= NOW())
			OR ag.group_id IS NULL OR NOT EXISTS (SELECT 1 FROM groups g WHERE g.id = l.quarantine_group_id AND g.deleted_at IS NULL)
			OR (NOT l.keep_schedulable AND (ag.created_at > l.quarantined_at
			    OR a.schedulable_disabled_at > l.quarantined_at OR a.schedulable_disabled_at IS NULL))
			OR EXISTS (SELECT 1 FROM account_groups other WHERE other.account_id = l.account_id AND other.group_id <> l.quarantine_group_id)
		)
		UNION ALL
		SELECT a.id
		FROM iq_detection_config c
		JOIN account_groups ag ON ag.group_id = c.quarantine_group_id
		JOIN accounts a ON a.id = ag.account_id
		JOIN groups q ON q.id = ag.group_id AND q.deleted_at IS NULL AND q.platform = a.platform
		JOIN groups d ON d.id = c.recovery_group_id AND d.deleted_at IS NULL AND d.platform = a.platform AND d.status = 'active'
		WHERE c.id = 1 AND c.auto_quarantine_enabled AND c.recovery_group_id <> c.quarantine_group_id
		  AND a.deleted_at IS NULL AND a.status = 'active' AND NOT a.schedulable AND a.schedulable_disabled_at IS NOT NULL
		  AND (NOT a.auto_pause_on_expired OR a.expires_at IS NULL OR a.expires_at > NOW())
		  AND GREATEST(a.schedulable_disabled_at, ag.created_at) + c.quarantine_duration_minutes * INTERVAL '1 minute' <= NOW()
		  AND NOT EXISTS (SELECT 1 FROM account_groups other WHERE other.account_id = a.id AND other.group_id <> ag.group_id)
		  AND NOT EXISTS (
			SELECT 1 FROM iq_detection_quarantine_logs l WHERE l.account_id = a.id
			  AND (l.status = 'quarantined' OR (l.status = 'cancelled' AND (l.quarantined_at >= GREATEST(a.schedulable_disabled_at, ag.created_at) OR (l.keep_schedulable AND l.quarantined_at >= ag.created_at))))
		  )`)
	if err != nil {
		return nil, err
	}
	return scanIQIDs(rows)
}

func scanIQIDs(rows *sql.Rows) ([]int64, error) {
	defer func() { _ = rows.Close() }()
	var ids []int64
	for rows.Next() {
		var id int64
		if err := rows.Scan(&id); err != nil {
			return nil, err
		}
		ids = append(ids, id)
	}
	return ids, rows.Err()
}

type iqPendingRecovery struct {
	logID                 int64
	groupID               int64
	platform              string
	originalIDs           []int64
	priorities            []int64
	since                 time.Time
	due                   *time.Time
	keepSchedulable       bool
	recheckPassCount      int
	recheckRequiredPasses int
}

func (p *iqPendingRecovery) cancellationReason(a *iqAccountState, now time.Time) string {
	switch {
	case a == nil:
		return "账号已删除"
	case !a.IsActive() || a.Platform != p.platform:
		return "账号状态或平台已变更"
	case a.AutoPauseOnExpired && a.ExpiresAt != nil && !a.ExpiresAt.After(now):
		return "账号已过期"
	case p.keepSchedulable && !a.Schedulable:
		return "账号已被手动停调"
	case !p.keepSchedulable && (a.Schedulable || a.disabledAt == nil || a.disabledAt.After(p.since)):
		return "账号调度开关已变更"
	case len(a.groups) != 1 || a.groups[0].ID != p.groupID || (!p.keepSchedulable && a.groups[0].boundAt.After(p.since)):
		return "账号分组已变更"
	default:
		return ""
	}
}

// 原分组依然存在时按原优先级恢复，只有原分组全部删除后才使用默认恢复组。
func (p *iqPendingRecovery) targets(ctx context.Context, tx *sql.Tx, fallback *int64) ([]iqGroupBinding, error) {
	rows, err := tx.QueryContext(ctx, `
		SELECT g.id, g.name, g.require_oauth_only, original.priority
		FROM unnest($1::bigint[], $2::int[]) AS original(id, priority)
		JOIN groups g ON g.id = original.id AND g.deleted_at IS NULL
		ORDER BY g.id FOR SHARE OF g`, pq.Array(p.originalIDs), pq.Array(p.priorities))
	if err != nil {
		return nil, err
	}
	defer func() { _ = rows.Close() }()
	var targets []iqGroupBinding
	for rows.Next() {
		var target iqGroupBinding
		if err := rows.Scan(&target.ID, &target.Name, &target.RequireOAuthOnly, &target.priority); err != nil {
			return nil, err
		}
		targets = append(targets, target)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	if len(targets) != 0 || fallback == nil || *fallback == p.groupID {
		return targets, nil
	}
	target := iqGroupBinding{priority: 1}
	err = tx.QueryRowContext(ctx, `
		SELECT id, name, require_oauth_only FROM groups
		WHERE id = $1 AND deleted_at IS NULL AND platform = $2 AND status = 'active'
		  AND COALESCE(NULLIF(kind, ''), 'user') IN ('user', 'pool')
		FOR SHARE`,
		*fallback, p.platform).Scan(&target.ID, &target.Name, &target.RequireOAuthOnly)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	return []iqGroupBinding{target}, nil
}

func (p *iqPendingRecovery) cancel(ctx context.Context, tx *sql.Tx, reason string) error {
	_, err := tx.ExecContext(ctx, `
		UPDATE iq_detection_quarantine_logs SET status = 'cancelled',
			reason_detail = concat_ws(' · ', NULLIF(reason_detail, ''), $2::text)
		WHERE id = $1`, p.logID, reason)
	if err != nil {
		return err
	}
	return tx.Commit()
}

func (r *iqDetectionRepository) RecoverIQAccount(ctx context.Context, accountID int64, validate func(*service.Account) error) (bool, error) {
	return r.recoverIQAccount(ctx, accountID, validate, nil, 0, nil)
}

func (r *iqDetectionRepository) ApplyIQQuarantineAction(ctx context.Context, log *service.IQDetectionQuarantineLog, version int64, run *service.IQDetectionRun, validate func(*service.Account) error) (bool, error) {
	return r.recoverIQAccount(ctx, log.AccountID, validate, log, version, run)
}

func (r *iqDetectionRepository) recoverIQAccount(ctx context.Context, accountID int64, validate func(*service.Account) error, log *service.IQDetectionQuarantineLog, version int64, run *service.IQDetectionRun) (bool, error) {
	tx, err := r.db.BeginTx(ctx, nil)
	if err != nil {
		return false, err
	}
	defer func() { _ = tx.Rollback() }()
	var cfg service.IQDetectionConfig
	var now time.Time
	err = tx.QueryRowContext(ctx, `
		SELECT auto_quarantine_enabled, quarantine_group_id, recovery_group_id, quarantine_duration_minutes,
		       version, quarantine_recheck_enabled, quarantine_recheck_required_passes, NOW()
		FROM iq_detection_config WHERE id = 1 FOR SHARE`).
		Scan(&cfg.AutoQuarantineEnabled, &cfg.QuarantineGroupID, &cfg.RecoveryGroupID, &cfg.QuarantineDurationMinutes, &cfg.Version, &cfg.QuarantineRecheckEnabled, &cfg.QuarantineRecheckRequiredPasses, &now)
	if err != nil {
		return false, err
	}
	a, err := lockIQAccount(ctx, tx, accountID)
	if err != nil {
		return false, err
	}
	var p iqPendingRecovery
	err = tx.QueryRowContext(ctx, `
		SELECT id, quarantine_group_id, platform, original_group_ids, original_group_priorities, quarantined_at,
		       recover_after, keep_schedulable, recheck_pass_count, recheck_required_passes
		FROM iq_detection_quarantine_logs WHERE account_id = $1 AND status = 'quarantined' FOR UPDATE`, accountID).
		Scan(&p.logID, &p.groupID, &p.platform, pq.Array(&p.originalIDs), pq.Array(&p.priorities), &p.since, &p.due,
			&p.keepSchedulable, &p.recheckPassCount, &p.recheckRequiredPasses)
	if err != nil && !errors.Is(err, sql.ErrNoRows) {
		return false, err
	}
	if log != nil && (p.logID != log.ID || (run != nil && version != cfg.Version)) {
		return false, service.ErrIQLogChanged
	}
	if errors.Is(err, sql.ErrNoRows) {
		if !cfg.AutoQuarantineEnabled || cfg.QuarantineGroupID == nil || cfg.RecoveryGroupID == nil ||
			a == nil || a.disabledAt == nil || len(a.groups) != 1 || a.groups[0].Platform != a.Platform {
			return false, nil
		}
		p.platform, p.groupID = a.Platform, *cfg.QuarantineGroupID
		p.since = *a.disabledAt
		if a.groups[0].boundAt.After(p.since) {
			p.since = a.groups[0].boundAt
		}
		// 另一个实例可能在候选查询之后取消了同一段停调记录，禁止当成人工移入重新接管。
		var cancelled bool
		err := tx.QueryRowContext(ctx, `SELECT EXISTS (
			SELECT 1 FROM iq_detection_quarantine_logs
			WHERE account_id = $1 AND status = 'cancelled' AND (quarantined_at >= $2 OR (keep_schedulable AND quarantined_at >= $3)))`,
			accountID, p.since, a.groups[0].boundAt).Scan(&cancelled)
		if err != nil || cancelled {
			return false, err
		}
		due := p.since.Add(time.Duration(cfg.QuarantineDurationMinutes) * time.Minute)
		p.due = &due
	}
	if reason := p.cancellationReason(a, now); reason != "" {
		if p.logID == 0 {
			return false, nil
		}
		return false, p.cancel(ctx, tx, reason)
	}
	switch {
	case run != nil:
		// A concurrent check of the same snapshot may commit only once, even across instances.
		if run.Verdict == service.IQVerdictNormal {
			p.recheckPassCount++
		} else if run.GradedCount > 0 {
			p.recheckPassCount = 0
		}
		required := max(1, cfg.QuarantineRecheckRequiredPasses)
		if cfg.QuarantineRecheckEnabled || p.recheckRequiredPasses > 0 {
			p.recheckRequiredPasses = required
		}
		result, err := tx.ExecContext(ctx, `
			UPDATE iq_detection_quarantine_logs
			SET last_rechecked_at = clock_timestamp(), recheck_pass_count = $2, recheck_required_passes = $3
			WHERE id = $1 AND last_rechecked_at IS NOT DISTINCT FROM $4::timestamptz`, p.logID, p.recheckPassCount, p.recheckRequiredPasses, log.LastRecheckedAt)
		if err != nil {
			return false, err
		}
		changed, err := result.RowsAffected()
		if err != nil {
			return false, err
		}
		if changed != 1 {
			return false, service.ErrIQLogChanged
		}
		if err = createIQRun(ctx, tx, run); err != nil {
			return false, err
		}
		if run.Verdict != service.IQVerdictNormal || p.recheckPassCount < required {
			return false, tx.Commit()
		}
	case log == nil:
		if p.recheckRequiredPasses > 0 || (p.logID != 0 && cfg.QuarantineRecheckEnabled) || p.due == nil || p.due.After(now) {
			return false, nil
		}
	}

	targets, err := p.targets(ctx, tx, cfg.RecoveryGroupID)
	if err != nil {
		return false, err
	}
	if len(targets) == 0 {
		if p.logID == 0 {
			return false, nil
		}
		return false, p.cancel(ctx, tx, "原分组已删除且无有效的默认恢复分组")
	}
	for _, target := range targets {
		if target.RequireOAuthOnly && a.Type == service.AccountTypeAPIKey {
			if p.logID == 0 {
				return false, nil
			}
			return false, p.cancel(ctx, tx, "目标分组仅允许 OAuth 账号")
		}
	}
	if validate != nil {
		if err := validate(&a.Account); err != nil {
			if p.logID == 0 {
				return false, err
			}
			return false, p.cancel(ctx, tx, "账号启用校验失败，需检查模型定价")
		}
	}
	if err := moveIQAccount(ctx, tx, a, targets, true); err != nil {
		return false, err
	}
	ids, names, _ := iqBindingSnapshot(targets)
	if p.logID > 0 {
		_, err = tx.ExecContext(ctx, `
			UPDATE iq_detection_quarantine_logs SET status = 'recovered', restored_group_ids = $2,
				restored_group_names = $3, recovered_at = NOW() WHERE id = $1`, p.logID, pq.Array(ids), pq.Array(names))
	} else {
		_, err = tx.ExecContext(ctx, `
			INSERT INTO iq_detection_quarantine_logs
				(account_id, account_name, platform, trigger_reason, quarantine_group_id, quarantine_group_name,
				 restored_group_ids, restored_group_names, status, quarantined_at, recover_after, recovered_at)
			VALUES ($1,$2,$3,'manual_quarantine',$4,$5,$6,$7,'recovered',$8,$9,NOW())`,
			a.ID, a.Name, a.Platform, p.groupID, a.groups[0].Name, pq.Array(ids), pq.Array(names), p.since, p.due)
	}
	if err != nil {
		return false, err
	}
	if err := tx.Commit(); err != nil {
		return false, err
	}
	return true, nil
}
