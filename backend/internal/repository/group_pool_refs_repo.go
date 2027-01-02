package repository

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"strings"
	"time"

	dbent "github.com/Wei-Shaw/sub2api/ent"
	"github.com/Wei-Shaw/sub2api/ent/group"
	infraerrors "github.com/Wei-Shaw/sub2api/internal/pkg/errors"
	"github.com/Wei-Shaw/sub2api/internal/pkg/pagination"
	"github.com/Wei-Shaw/sub2api/internal/service"
	"github.com/lib/pq"
)

var (
	_ service.GroupPoolRefRepository        = (*groupRepository)(nil)
	_ service.GroupKindQueryRepository      = (*groupRepository)(nil)
	_ service.GroupAccountReplaceRepository = (*groupRepository)(nil)
)

const groupHealthSummariesBatchSQL = `
WITH target_groups AS (
	SELECT g.id, COALESCE(NULLIF(g.kind, ''), 'user') AS kind, g.require_oauth_only
	FROM groups g
	WHERE g.id = ANY($1)
	  AND g.deleted_at IS NULL
),
direct_counts AS (
	SELECT ag.group_id, COUNT(DISTINCT a.id) AS direct_count
	FROM account_groups ag
	JOIN accounts a ON a.id = ag.account_id AND a.deleted_at IS NULL
	WHERE ag.group_id = ANY($1)
	GROUP BY ag.group_id
),
pool_ref_counts AS (
	SELECT gpr.group_id, COUNT(*) AS ref_count
	FROM group_pool_refs gpr
	JOIN groups pg ON pg.id = gpr.pool_group_id AND pg.deleted_at IS NULL AND pg.kind = 'pool'
	WHERE gpr.group_id = ANY($1)
	GROUP BY gpr.group_id
),
effective_sources AS (
	SELECT tg.id AS target_group_id, tg.id AS source_group_id, tg.require_oauth_only
	FROM target_groups tg
	UNION ALL
	SELECT tg.id AS target_group_id, gpr.pool_group_id AS source_group_id, tg.require_oauth_only
	FROM target_groups tg
	JOIN group_pool_refs gpr ON gpr.group_id = tg.id
	JOIN groups pg ON pg.id = gpr.pool_group_id
	WHERE tg.kind = 'user'
	  AND pg.deleted_at IS NULL
	  AND pg.kind = 'pool'
	  AND pg.status = 'active'
),
effective_accounts AS (
	SELECT DISTINCT es.target_group_id, COALESCE(es.require_oauth_only, FALSE) AS require_oauth_only, a.id,
		a.type, a.status, a.schedulable, a.expires_at, a.auto_pause_on_expired,
		a.rate_limit_reset_at, a.overload_until, a.temp_unschedulable_until,
		a.blocking_error_code,
		COALESCE(
			a.parent_account_id IS NULL
			OR (
				pa.id IS NOT NULL
				AND pa.platform = 'openai'
				AND pa.type = 'oauth'
				AND pa.status = 'active'
				AND (pa.expires_at IS NULL OR pa.expires_at > NOW() OR pa.auto_pause_on_expired = FALSE)
				AND (pa.temp_unschedulable_until IS NULL OR pa.temp_unschedulable_until <= NOW())
			),
			FALSE
		) AS parent_usable,
		COALESCE(
			a.parent_account_id IS NOT NULL
			AND pa.id IS NOT NULL
			AND COALESCE(pa.blocking_error_code, 0) = 401
			AND (pa.expires_at IS NULL OR pa.expires_at > NOW() OR pa.auto_pause_on_expired = FALSE)
			AND (
				pa.status = 'error'
				OR (pa.status = 'active' AND COALESCE(pa.temp_unschedulable_until > NOW(), FALSE))
			),
			FALSE
		) AS parent_401,
		COALESCE(
			a.parent_account_id IS NOT NULL
			AND pa.id IS NOT NULL
			AND pa.platform = 'openai'
			AND pa.type = 'oauth'
			AND pa.status = 'active'
			AND (pa.expires_at IS NULL OR pa.expires_at > NOW() OR pa.auto_pause_on_expired = FALSE)
			AND COALESCE(pa.temp_unschedulable_until > NOW(), FALSE)
			AND COALESCE(pa.blocking_error_code, 0) <> 401,
			FALSE
		) AS parent_temp_limited
	FROM effective_sources es
	JOIN account_groups ag ON ag.group_id = es.source_group_id
	JOIN accounts a ON a.id = ag.account_id AND a.deleted_at IS NULL
	LEFT JOIN accounts pa ON pa.id = a.parent_account_id AND pa.deleted_at IS NULL
),
classified AS (
	SELECT target_group_id,
		COUNT(*) AS total,
		COUNT(*) FILTER (WHERE
			(NOT require_oauth_only OR type <> 'apikey')
			AND parent_usable
			AND status = 'active'
			AND schedulable = TRUE
			AND (expires_at IS NULL OR expires_at > NOW() OR auto_pause_on_expired = FALSE)
			AND (rate_limit_reset_at IS NULL OR rate_limit_reset_at <= NOW())
			AND (overload_until IS NULL OR overload_until <= NOW())
			AND (temp_unschedulable_until IS NULL OR temp_unschedulable_until <= NOW())
		) AS available_count,
		COUNT(*) FILTER (WHERE
			(NOT require_oauth_only OR type <> 'apikey')
			AND (expires_at IS NULL OR expires_at > NOW() OR auto_pause_on_expired = FALSE)
			AND (
				(
					COALESCE(blocking_error_code, 0) = 401
					AND (
						status = 'error'
						OR (
							status = 'active'
							AND schedulable = TRUE
							AND COALESCE(temp_unschedulable_until > NOW(), FALSE)
						)
					)
				)
				OR (
					status = 'active'
					AND schedulable = TRUE
					AND parent_401
				)
			)
		) AS auth_401_count,
		COUNT(*) FILTER (WHERE
			(NOT require_oauth_only OR type <> 'apikey')
			AND status = 'active'
			AND schedulable = TRUE
			AND (expires_at IS NULL OR expires_at > NOW() OR auto_pause_on_expired = FALSE)
			AND NOT (
				COALESCE(blocking_error_code, 0) = 401
				AND COALESCE(temp_unschedulable_until > NOW(), FALSE)
			)
			AND NOT parent_401
			AND (
				(
					parent_usable
					AND (
						COALESCE(rate_limit_reset_at > NOW(), FALSE)
						OR COALESCE(overload_until > NOW(), FALSE)
						OR COALESCE(temp_unschedulable_until > NOW(), FALSE)
					)
				)
				OR parent_temp_limited
			)
		) AS rate_limited_count
	FROM effective_accounts
	GROUP BY target_group_id
)
SELECT tg.id,
	COALESCE(dc.direct_count, 0) AS direct_account_count,
	COALESCE(c.total, 0) AS account_count,
	COALESCE(c.available_count, 0) AS available_account_count,
	COALESCE(c.rate_limited_count, 0) AS rate_limited_account_count,
	COALESCE(c.auth_401_count, 0) AS auth_failed_401_count,
	GREATEST(0, COALESCE(c.total, 0) - COALESCE(c.available_count, 0) - COALESCE(c.auth_401_count, 0) - COALESCE(c.rate_limited_count, 0)) AS other_unavailable_account_count,
	COALESCE(prc.ref_count, 0) AS pool_ref_count
FROM target_groups tg
LEFT JOIN direct_counts dc ON dc.group_id = tg.id
LEFT JOIN pool_ref_counts prc ON prc.group_id = tg.id
LEFT JOIN classified c ON c.target_group_id = tg.id
`

func applyGroupHealthSummary(g *service.Group, s service.GroupHealthSummary) {
	if g == nil {
		return
	}
	g.DirectAccountCount = s.DirectAccountCount
	g.AccountCount = s.AccountCount
	g.AvailableAccountCount = s.AvailableAccountCount
	g.ActiveAccountCount = s.ActiveAccountCount
	g.RateLimitedAccountCount = s.RateLimitedAccountCount
	g.AuthFailed401Count = s.AuthFailed401Count
	g.OtherUnavailableAccountCount = s.OtherUnavailableAccountCount
	g.PoolRefCount = s.PoolRefCount
}

func (r *groupRepository) loadGroupHealthSummaries(ctx context.Context, groupIDs []int64) (summaries map[int64]service.GroupHealthSummary, err error) {
	summaries = make(map[int64]service.GroupHealthSummary, len(groupIDs))
	if r == nil || r.sql == nil || len(groupIDs) == 0 {
		return summaries, nil
	}

	rows, err := r.sql.QueryContext(ctx, groupHealthSummariesBatchSQL, pq.Array(groupIDs))
	if err != nil {
		return nil, err
	}
	defer func() {
		if closeErr := rows.Close(); closeErr != nil && err == nil {
			err = closeErr
			summaries = nil
		}
	}()

	for rows.Next() {
		var groupID int64
		var s service.GroupHealthSummary
		if err = rows.Scan(
			&groupID,
			&s.DirectAccountCount,
			&s.AccountCount,
			&s.AvailableAccountCount,
			&s.RateLimitedAccountCount,
			&s.AuthFailed401Count,
			&s.OtherUnavailableAccountCount,
			&s.PoolRefCount,
		); err != nil {
			return nil, err
		}
		s.ActiveAccountCount = s.AvailableAccountCount
		summaries[groupID] = s
	}
	if err = rows.Err(); err != nil {
		return nil, err
	}
	return summaries, nil
}

func (r *groupRepository) ListWithKindFilters(
	ctx context.Context,
	params pagination.PaginationParams,
	platform, status, search, kind string,
	isExclusive *bool,
	excludeComposite bool,
) ([]service.Group, *pagination.PaginationResult, error) {
	q := r.client.Group.Query()
	if excludeComposite {
		q = q.Where(group.PlatformNEQ(service.PlatformComposite))
	}
	trimmedKind := strings.ToLower(strings.TrimSpace(kind))
	switch trimmedKind {
	case "", "all":
		// Show both user and pool groups when kind filter is omitted or "all".
	case service.GroupKindUser, service.GroupKindPool:
		q = q.Where(group.KindEQ(trimmedKind))
	default:
		return nil, nil, service.ErrInvalidGroupKind
	}
	return r.listWithFiltersQuery(ctx, q, params, platform, status, search, isExclusive)
}

func (r *groupRepository) ListAllByKind(
	ctx context.Context,
	platform, kind string,
	includeInactive bool,
) ([]service.Group, error) {
	q := r.client.Group.Query()
	if !includeInactive {
		q = q.Where(group.StatusEQ(service.StatusActive))
	}
	if trimmedPlatform := strings.TrimSpace(platform); trimmedPlatform != "" {
		q = q.Where(group.PlatformEQ(trimmedPlatform))
	}
	trimmedKind := strings.ToLower(strings.TrimSpace(kind))
	switch trimmedKind {
	case "", service.GroupKindUser:
		q = q.Where(group.KindEQ(service.GroupKindUser))
	case service.GroupKindPool:
		q = q.Where(group.KindEQ(service.GroupKindPool))
	case "all":
		// Explicitly include both user and pool groups.
	default:
		return nil, service.ErrInvalidGroupKind
	}

	groups, err := q.
		Order(dbent.Asc(group.FieldSortOrder), dbent.Asc(group.FieldID)).
		All(ctx)
	if err != nil {
		return nil, err
	}

	groupIDs := make([]int64, 0, len(groups))
	outGroups := make([]service.Group, 0, len(groups))
	for i := range groups {
		g := groupEntityToService(groups[i])
		outGroups = append(outGroups, *g)
		groupIDs = append(groupIDs, g.ID)
	}

	if summaries, err := r.loadGroupHealthSummaries(ctx, groupIDs); err == nil {
		for i := range outGroups {
			applyGroupHealthSummary(&outGroups[i], summaries[outGroups[i].ID])
		}
	}
	r.populateGroupPoolRefRelations(ctx, outGroups)
	return outGroups, nil
}

func (r *groupRepository) populateGroupPoolRefRelations(ctx context.Context, groups []service.Group) {
	if r == nil || r.sql == nil || len(groups) == 0 {
		return
	}
	groupIDs := make([]int64, 0, len(groups))
	indexByID := make(map[int64]int, len(groups))
	for i := range groups {
		if groups[i].ID <= 0 {
			continue
		}
		groupIDs = append(groupIDs, groups[i].ID)
		indexByID[groups[i].ID] = i
	}
	if len(groupIDs) == 0 {
		return
	}

	rows, err := r.sql.QueryContext(ctx, `
		SELECT gpr.group_id, gpr.pool_group_id
		FROM group_pool_refs gpr
		JOIN groups ug ON ug.id = gpr.group_id AND ug.deleted_at IS NULL AND COALESCE(NULLIF(ug.kind, ''), 'user') = 'user'
		JOIN groups pg ON pg.id = gpr.pool_group_id AND pg.deleted_at IS NULL AND pg.kind = 'pool'
		WHERE gpr.group_id = ANY($1) OR gpr.pool_group_id = ANY($1)
		ORDER BY gpr.sort_order ASC, gpr.id ASC
	`, pq.Array(groupIDs))
	if err != nil {
		return
	}
	defer func() { _ = rows.Close() }()

	referencingSeen := make(map[int64]map[int64]struct{})
	for rows.Next() {
		var userGroupID, poolGroupID int64
		if err := rows.Scan(&userGroupID, &poolGroupID); err != nil {
			return
		}
		if idx, ok := indexByID[userGroupID]; ok && !groups[idx].IsPool() {
			groups[idx].ReferencedPoolIDs = append(groups[idx].ReferencedPoolIDs, poolGroupID)
		}
		if idx, ok := indexByID[poolGroupID]; ok && groups[idx].IsPool() {
			seen := referencingSeen[poolGroupID]
			if seen == nil {
				seen = make(map[int64]struct{})
				referencingSeen[poolGroupID] = seen
			}
			if _, exists := seen[userGroupID]; !exists {
				seen[userGroupID] = struct{}{}
				groups[idx].ReferencingGroupIDs = append(groups[idx].ReferencingGroupIDs, userGroupID)
			}
		}
	}
}

func (r *groupRepository) GetPoolRefsView(ctx context.Context, userGroupID int64) (*service.GroupPoolRefsView, error) {
	if r == nil || r.sql == nil {
		return nil, errors.New("group repository SQL executor not configured")
	}
	ug, err := r.GetByIDLite(ctx, userGroupID)
	if err != nil {
		return nil, err
	}
	if !ug.IsUserGroup() {
		return nil, service.ErrPoolGroupNotBindable
	}

	rows, err := r.sql.QueryContext(ctx, `
		SELECT gpr.pool_group_id, pg.name, COALESCE(pg.description, ''), pg.platform, pg.status, gpr.sort_order, gpr.created_at
		FROM group_pool_refs gpr
		JOIN groups pg ON pg.id = gpr.pool_group_id
		WHERE gpr.group_id = $1
		  AND pg.deleted_at IS NULL
		  AND pg.kind = 'pool'
		ORDER BY gpr.sort_order ASC, gpr.id ASC
	`, userGroupID)
	if err != nil {
		return nil, err
	}
	defer func() { _ = rows.Close() }()

	refs := make([]service.GroupPoolRefDetail, 0)
	summaryGroupIDs := []int64{userGroupID}
	for rows.Next() {
		var item service.GroupPoolRefDetail
		if err := rows.Scan(
			&item.PoolGroupID,
			&item.Name,
			&item.Description,
			&item.Platform,
			&item.Status,
			&item.SortOrder,
			&item.CreatedAt,
		); err != nil {
			return nil, err
		}
		refs = append(refs, item)
		summaryGroupIDs = append(summaryGroupIDs, item.PoolGroupID)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}

	summaries, err := r.loadGroupHealthSummaries(ctx, summaryGroupIDs)
	if err != nil {
		return nil, err
	}
	for i := range refs {
		refs[i].Summary = summaries[refs[i].PoolGroupID]
	}
	return &service.GroupPoolRefsView{
		GroupID:          userGroupID,
		Refs:             refs,
		EffectiveSummary: summaries[userGroupID],
	}, nil
}

func (r *groupRepository) ReplacePoolRefs(ctx context.Context, userGroupID int64, refs []service.GroupPoolRefInput) (*service.GroupPoolRefsView, error) {
	if r == nil || r.client == nil {
		return nil, errors.New("group repository client not configured")
	}

	seen := make(map[int64]struct{}, len(refs))
	poolIDs := make([]int64, 0, len(refs))
	normalized := make([]service.GroupPoolRefInput, 0, len(refs))
	for i, ref := range refs {
		if ref.PoolGroupID <= 0 {
			return nil, infraerrors.BadRequest("INVALID_POOL_GROUP_ID", "pool_group_id must be positive")
		}
		if ref.PoolGroupID == userGroupID {
			return nil, service.ErrPoolGroupRefSelf
		}
		if _, exists := seen[ref.PoolGroupID]; exists {
			return nil, infraerrors.BadRequest("DUPLICATE_POOL_REF", "duplicate account pool reference")
		}
		seen[ref.PoolGroupID] = struct{}{}
		poolIDs = append(poolIDs, ref.PoolGroupID)
		sortOrder := ref.SortOrder
		if sortOrder == 0 && i > 0 {
			sortOrder = i
		}
		normalized = append(normalized, service.GroupPoolRefInput{
			PoolGroupID: ref.PoolGroupID,
			SortOrder:   sortOrder,
		})
	}

	tx, err := r.client.Tx(ctx)
	if err != nil && !errors.Is(err, dbent.ErrTxStarted) {
		return nil, err
	}
	exec := sqlExecutor(r.client)
	if tx != nil {
		defer func() { _ = tx.Rollback() }()
		exec = tx.Client()
	}

	var ugID int64
	var ugKind, ugPlatform string
	ugRows, err := exec.QueryContext(ctx, `
		SELECT id, COALESCE(NULLIF(kind, ''), 'user'), platform
		FROM groups
		WHERE id = $1 AND deleted_at IS NULL
		FOR UPDATE
	`, userGroupID)
	if err != nil {
		return nil, err
	}
	if ugRows.Next() {
		if err := ugRows.Scan(&ugID, &ugKind, &ugPlatform); err != nil {
			_ = ugRows.Close()
			return nil, err
		}
	}
	if err := ugRows.Close(); err != nil {
		return nil, err
	}
	if err := ugRows.Err(); err != nil {
		return nil, err
	}
	if ugID == 0 {
		return nil, service.ErrGroupNotFound
	}
	if service.NormalizeGroupKind(ugKind) != service.GroupKindUser {
		return nil, service.ErrPoolGroupNotBindable
	}
	if ugPlatform != service.PlatformOpenAI {
		return nil, service.ErrPoolPlatformMismatch
	}

	if len(poolIDs) > 0 {
		poolRows, err := exec.QueryContext(ctx, `
			SELECT id, COALESCE(NULLIF(kind, ''), 'user'), platform
			FROM groups
			WHERE id = ANY($1) AND deleted_at IS NULL
			ORDER BY id
			FOR SHARE
		`, pq.Array(poolIDs))
		if err != nil {
			return nil, err
		}
		foundPools := 0
		for poolRows.Next() {
			var pid int64
			var pKind, pPlatform string
			if err := poolRows.Scan(&pid, &pKind, &pPlatform); err != nil {
				_ = poolRows.Close()
				return nil, err
			}
			foundPools++
			if service.NormalizeGroupKind(pKind) != service.GroupKindPool {
				_ = poolRows.Close()
				return nil, service.ErrPoolGroupNotBindable
			}
			if pPlatform != service.PlatformOpenAI || pPlatform != ugPlatform {
				_ = poolRows.Close()
				return nil, service.ErrPoolPlatformMismatch
			}
		}
		if err := poolRows.Close(); err != nil {
			return nil, err
		}
		if err := poolRows.Err(); err != nil {
			return nil, err
		}
		if foundPools != len(poolIDs) {
			return nil, service.ErrGroupNotFound
		}
	}

	if _, err := exec.ExecContext(ctx, `DELETE FROM group_pool_refs WHERE group_id = $1`, userGroupID); err != nil {
		return nil, err
	}
	if len(normalized) > 0 {
		valuePlaceholders := make([]string, 0, len(normalized))
		args := make([]any, 0, len(normalized)*3)
		now := time.Now()
		for i, item := range normalized {
			base := i*4 + 1
			valuePlaceholders = append(valuePlaceholders, fmt.Sprintf("($%d, $%d, $%d, $%d)", base, base+1, base+2, base+3))
			args = append(args, userGroupID, item.PoolGroupID, item.SortOrder, now)
		}
		insertSQL := fmt.Sprintf(
			`INSERT INTO group_pool_refs (group_id, pool_group_id, sort_order, created_at) VALUES %s`,
			strings.Join(valuePlaceholders, ", "),
		)
		if _, err := exec.ExecContext(ctx, insertSQL, args...); err != nil {
			return nil, err
		}
	}

	if err := enqueueSchedulerOutbox(ctx, exec, service.SchedulerOutboxEventGroupChanged, nil, &userGroupID, nil); err != nil {
		return nil, err
	}

	if tx != nil {
		if err := tx.Commit(); err != nil {
			return nil, err
		}
	}
	return r.GetPoolRefsView(ctx, userGroupID)
}

func (r *groupRepository) ListEffectiveGroupIDs(ctx context.Context, userGroupID int64) ([]int64, error) {
	if userGroupID <= 0 {
		return nil, nil
	}
	if r == nil || r.sql == nil {
		return []int64{userGroupID}, nil
	}
	rows, err := r.sql.QueryContext(ctx, `
		SELECT ug.id AS group_id, 0 AS ord
		FROM groups ug
		WHERE ug.id = $1
		  AND ug.deleted_at IS NULL
		  AND COALESCE(NULLIF(ug.kind, ''), 'user') = 'user'
		UNION ALL
		SELECT gpr.pool_group_id AS group_id, 1 + ROW_NUMBER() OVER (ORDER BY gpr.sort_order ASC, gpr.id ASC) AS ord
		FROM groups ug
		JOIN group_pool_refs gpr ON gpr.group_id = ug.id
		JOIN groups pg ON pg.id = gpr.pool_group_id
		WHERE ug.id = $1
		  AND ug.deleted_at IS NULL
		  AND COALESCE(NULLIF(ug.kind, ''), 'user') = 'user'
		  AND pg.deleted_at IS NULL
		  AND pg.kind = 'pool'
		  AND pg.status = 'active'
		ORDER BY ord ASC
	`, userGroupID)
	if err != nil {
		return nil, err
	}
	defer func() { _ = rows.Close() }()

	out := make([]int64, 0, 4)
	seen := make(map[int64]struct{}, 4)
	for rows.Next() {
		var gid int64
		var ord int64
		if err := rows.Scan(&gid, &ord); err != nil {
			return nil, err
		}
		if _, ok := seen[gid]; !ok {
			seen[gid] = struct{}{}
			out = append(out, gid)
		}
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	return out, nil
}

func (r *groupRepository) ListReferencingUserGroupIDs(ctx context.Context, poolGroupIDs []int64) ([]int64, error) {
	poolGroupIDs = uniquePositiveInt64s(poolGroupIDs)
	if len(poolGroupIDs) == 0 || r == nil || r.sql == nil {
		return nil, nil
	}
	rows, err := r.sql.QueryContext(ctx, `
		SELECT DISTINCT gpr.group_id
		FROM group_pool_refs gpr
		JOIN groups ug ON ug.id = gpr.group_id
		WHERE gpr.pool_group_id = ANY($1)
		  AND ug.deleted_at IS NULL
		  AND COALESCE(NULLIF(ug.kind, ''), 'user') = 'user'
		ORDER BY gpr.group_id ASC
	`, pq.Array(poolGroupIDs))
	if err != nil {
		return nil, err
	}
	defer func() { _ = rows.Close() }()

	out := make([]int64, 0)
	for rows.Next() {
		var gid int64
		if err := rows.Scan(&gid); err != nil {
			return nil, err
		}
		out = append(out, gid)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	return out, nil
}

func (r *groupRepository) AccountBelongsToEffectiveGroup(ctx context.Context, accountID, userGroupID int64) (bool, error) {
	if accountID <= 0 || userGroupID <= 0 {
		return false, nil
	}
	if r == nil || r.sql == nil {
		return false, errors.New("group repository SQL executor not configured")
	}
	var belongs bool
	err := scanSingleRow(ctx, r.sql, `
		SELECT EXISTS (
			SELECT 1
			FROM groups ug
			JOIN account_groups ag ON (
				ag.group_id = ug.id
				OR EXISTS (
					SELECT 1
					FROM group_pool_refs gpr
					JOIN groups pg ON pg.id = gpr.pool_group_id
					WHERE gpr.group_id = ug.id
					  AND gpr.pool_group_id = ag.group_id
					  AND pg.deleted_at IS NULL
					  AND pg.kind = 'pool'
					  AND pg.status = 'active'
				)
			)
			JOIN accounts a ON a.id = ag.account_id
			WHERE ug.id = $2
			  AND ug.deleted_at IS NULL
			  AND COALESCE(NULLIF(ug.kind, ''), 'user') = 'user'
			  AND ag.account_id = $1
			  AND a.deleted_at IS NULL
			  AND (NOT ug.require_oauth_only OR a.type <> 'apikey')
		)
	`, []any{accountID, userGroupID}, &belongs)
	if err != nil && !errors.Is(err, sql.ErrNoRows) {
		return false, err
	}
	return belongs, nil
}
