package service

import (
	"context"
	"encoding/json"
	"errors"
	"slices"
	"testing"
	"time"

	"github.com/Wei-Shaw/sub2api/internal/config"
	"github.com/Wei-Shaw/sub2api/internal/domain"
	"github.com/Wei-Shaw/sub2api/internal/pkg/ctxkey"
	"github.com/Wei-Shaw/sub2api/internal/pkg/pagination"
	"github.com/stretchr/testify/require"
)

// poolTestGroupRepo implements AdminGroupRepository, GroupPoolRefRepository, and GroupKindQueryRepository in-memory.
type poolTestGroupRepo struct {
	AdminGroupRepository
	groups            map[int64]*Group
	refs              map[int64][]int64 // userGroupID -> ordered poolGroupIDs
	directAccounts    map[int64][]int64 // groupID -> direct accountIDs
	deleteClearCalled []int64
	replaceCalls      []int64
	replaceErr        error
	boundToGroup      map[int64][]int64
	getByIDLiteCalls  int
	listEffIDsCalls   int
	belongsSQLCalls   int
	nextID            int64
}

func newPoolTestGroupRepo() *poolTestGroupRepo {
	return &poolTestGroupRepo{
		groups:         make(map[int64]*Group),
		refs:           make(map[int64][]int64),
		directAccounts: make(map[int64][]int64),
		boundToGroup:   make(map[int64][]int64),
		nextID:         100,
	}
}

func (r *poolTestGroupRepo) GetByID(_ context.Context, id int64) (*Group, error) {
	g, ok := r.groups[id]
	if !ok || g == nil {
		return nil, ErrGroupNotFound
	}
	cp := *g
	return &cp, nil
}

func (r *poolTestGroupRepo) GetByIDLite(ctx context.Context, id int64) (*Group, error) {
	r.getByIDLiteCalls++
	return r.GetByID(ctx, id)
}

func (r *poolTestGroupRepo) ExistsByName(_ context.Context, name string) (bool, error) {
	for _, g := range r.groups {
		if g != nil && g.Name == name {
			return true, nil
		}
	}
	return false, nil
}

func (r *poolTestGroupRepo) Create(_ context.Context, group *Group) error {
	if group.ID == 0 {
		r.nextID++
		group.ID = r.nextID
	}
	cp := *group
	r.groups[cp.ID] = &cp
	return nil
}

func (r *poolTestGroupRepo) Update(_ context.Context, group *Group) error {
	cp := *group
	r.groups[cp.ID] = &cp
	return nil
}

func (r *poolTestGroupRepo) DeleteCascade(_ context.Context, id int64) ([]int64, error) {
	g, ok := r.groups[id]
	if !ok || g == nil {
		return nil, ErrGroupNotFound
	}
	if g.IsPool() {
		for _, poolIDs := range r.refs {
			if slices.Contains(poolIDs, id) {
				return nil, ErrPoolGroupInUse
			}
		}
	}
	delete(r.groups, id)
	delete(r.refs, id)
	return nil, nil
}

func (r *poolTestGroupRepo) GetAccountIDsByGroupIDs(_ context.Context, groupIDs []int64) ([]int64, error) {
	seen := make(map[int64]struct{})
	var out []int64
	for _, gid := range groupIDs {
		for _, aid := range r.directAccounts[gid] {
			if _, ok := seen[aid]; !ok {
				seen[aid] = struct{}{}
				out = append(out, aid)
			}
		}
	}
	return out, nil
}

func (r *poolTestGroupRepo) DeleteAccountGroupsByGroupID(_ context.Context, groupID int64) (int64, error) {
	r.deleteClearCalled = append(r.deleteClearCalled, groupID)
	r.directAccounts[groupID] = nil
	return 0, nil
}

func (r *poolTestGroupRepo) BindAccountsToGroup(_ context.Context, groupID int64, accountIDs []int64) error {
	r.boundToGroup[groupID] = append([]int64(nil), accountIDs...)
	r.directAccounts[groupID] = append([]int64(nil), accountIDs...)
	return nil
}

func (r *poolTestGroupRepo) ReplaceGroupAccounts(_ context.Context, groupID int64, accountIDs []int64) error {
	r.replaceCalls = append(r.replaceCalls, groupID)
	if r.replaceErr != nil {
		return r.replaceErr
	}
	r.boundToGroup[groupID] = append([]int64(nil), accountIDs...)
	r.directAccounts[groupID] = append([]int64(nil), accountIDs...)
	return nil
}

func (r *poolTestGroupRepo) ListEffectiveGroupIDs(_ context.Context, userGroupID int64) ([]int64, error) {
	r.listEffIDsCalls++
	ug, ok := r.groups[userGroupID]
	if !ok || ug == nil || ug.IsPool() || !ug.IsActive() {
		return nil, nil
	}
	out := []int64{userGroupID}
	for _, pid := range r.refs[userGroupID] {
		pg := r.groups[pid]
		if pg != nil && pg.IsPool() && pg.IsActive() {
			out = append(out, pid)
		}
	}
	return out, nil
}

func (r *poolTestGroupRepo) ListReferencingUserGroupIDs(_ context.Context, poolGroupIDs []int64) ([]int64, error) {
	var out []int64
	for ugID, pids := range r.refs {
		for _, pid := range poolGroupIDs {
			if slices.Contains(pids, pid) {
				out = append(out, ugID)
				break
			}
		}
	}
	slices.Sort(out)
	return out, nil
}

func (r *poolTestGroupRepo) AccountBelongsToEffectiveGroup(ctx context.Context, accountID, userGroupID int64) (bool, error) {
	r.belongsSQLCalls++
	ug, ok := r.groups[userGroupID]
	if !ok || ug == nil || ug.IsPool() || !ug.IsActive() {
		return false, nil
	}
	effIDs, err := r.ListEffectiveGroupIDs(ctx, userGroupID)
	if err != nil {
		return false, err
	}
	for _, gid := range effIDs {
		if slices.Contains(r.directAccounts[gid], accountID) {
			return true, nil
		}
	}
	return false, nil
}

func (r *poolTestGroupRepo) GetPoolRefsView(_ context.Context, userGroupID int64) (*GroupPoolRefsView, error) {
	ug, ok := r.groups[userGroupID]
	if !ok || ug == nil {
		return nil, ErrGroupNotFound
	}
	if ug.IsPool() {
		return nil, ErrPoolGroupNotBindable
	}
	var details []GroupPoolRefDetail
	for i, pid := range r.refs[userGroupID] {
		if pg := r.groups[pid]; pg != nil {
			details = append(details, GroupPoolRefDetail{
				PoolGroupID: pg.ID,
				Name:        pg.Name,
				Platform:    pg.Platform,
				Status:      pg.Status,
				SortOrder:   i * 10,
			})
		}
	}
	return &GroupPoolRefsView{GroupID: userGroupID, Refs: details}, nil
}

func (r *poolTestGroupRepo) ReplacePoolRefs(ctx context.Context, userGroupID int64, refs []GroupPoolRefInput) (*GroupPoolRefsView, error) {
	ug, ok := r.groups[userGroupID]
	if !ok || ug == nil {
		return nil, ErrGroupNotFound
	}
	if ug.IsPool() {
		return nil, ErrPoolGroupNotBindable
	}
	if ug.Platform != PlatformOpenAI {
		return nil, ErrPoolPlatformMismatch
	}
	var pids []int64
	for _, ref := range refs {
		if ref.PoolGroupID == userGroupID {
			return nil, ErrPoolGroupRefSelf
		}
		pg, exists := r.groups[ref.PoolGroupID]
		if !exists || pg == nil {
			return nil, ErrGroupNotFound
		}
		if !pg.IsPool() {
			return nil, ErrPoolGroupNotBindable
		}
		if pg.Platform != PlatformOpenAI {
			return nil, ErrPoolPlatformMismatch
		}
		pids = append(pids, ref.PoolGroupID)
	}
	r.refs[userGroupID] = pids
	return r.GetPoolRefsView(ctx, userGroupID)
}

func (r *poolTestGroupRepo) ListWithKindFilters(_ context.Context, params pagination.PaginationParams, platform, status, _ string, kind string, _ *bool, _ bool) ([]Group, *pagination.PaginationResult, error) {
	var out []Group
	for _, g := range r.groups {
		if g == nil {
			continue
		}
		if platform != "" && g.Platform != platform {
			continue
		}
		if status != "" && g.Status != status {
			continue
		}
		if kind != "" && kind != "all" && g.EffectiveKind() != kind {
			continue
		}
		out = append(out, *g)
	}
	return out, &pagination.PaginationResult{Total: int64(len(out)), Page: params.Page, PageSize: params.PageSize}, nil
}

func (r *poolTestGroupRepo) ListAllByKind(_ context.Context, platform, kind string, includeInactive bool) ([]Group, error) {
	var out []Group
	wantKind := kind
	if wantKind == "" {
		wantKind = GroupKindUser
	}
	for _, g := range r.groups {
		if g == nil {
			continue
		}
		if !includeInactive && !g.IsActive() {
			continue
		}
		if platform != "" && g.Platform != platform {
			continue
		}
		if wantKind != "all" && g.EffectiveKind() != wantKind {
			continue
		}
		out = append(out, *g)
	}
	return out, nil
}

// poolTestEffectiveAccountRepo returns deduplicated effective accounts (direct + active referenced pools),
// while NEVER mutating Account.GroupIDs with userGroupID!
type poolTestEffectiveAccountRepo struct {
	AccountRepository
	groupRepo *poolTestGroupRepo
	accounts  map[int64]*Account
	bindCalls []struct {
		accountID int64
		groupIDs  []int64
		mode      string
	}
}

func (r *poolTestEffectiveAccountRepo) GetByID(_ context.Context, id int64) (*Account, error) {
	acc, ok := r.accounts[id]
	if !ok || acc == nil {
		return nil, ErrAccountNotFound
	}
	cp := *acc
	cp.GroupIDs = append([]int64(nil), acc.GroupIDs...)
	return &cp, nil
}

func (r *poolTestEffectiveAccountRepo) GetByIDs(ctx context.Context, ids []int64) ([]*Account, error) {
	var out []*Account
	for _, id := range ids {
		if acc, err := r.GetByID(ctx, id); err == nil && acc != nil {
			out = append(out, acc)
		}
	}
	return out, nil
}

func (r *poolTestEffectiveAccountRepo) ListModelAvailabilityCandidates(ctx context.Context, groupID *int64, platforms []string, sharedPool bool) ([]Account, error) {
	if sharedPool {
		var out []Account
		for _, acc := range r.accounts {
			if acc == nil || !slices.Contains(platforms, acc.Platform) {
				continue
			}
			// Shared simple mode excludes pool-only accounts
			if len(acc.GroupIDs) > 0 {
				hasUserGroup := false
				for _, gid := range acc.GroupIDs {
					if g := r.groupRepo.groups[gid]; g != nil && g.IsUserGroup() {
						hasUserGroup = true
						break
					}
				}
				if !hasUserGroup {
					continue
				}
			}
			cp := *acc
			cp.GroupIDs = append([]int64(nil), acc.GroupIDs...)
			out = append(out, cp)
		}
		return out, nil
	}
	if groupID == nil {
		return nil, nil
	}
	ug := r.groupRepo.groups[*groupID]
	if ug == nil || ug.IsPool() || !ug.IsActive() {
		return nil, nil
	}
	effGroupIDs, _ := r.groupRepo.ListEffectiveGroupIDs(ctx, *groupID)
	seen := make(map[int64]struct{})
	var out []Account
	for _, acc := range r.accounts {
		if acc == nil || !slices.Contains(platforms, acc.Platform) {
			continue
		}
		if ug.RequireOAuthOnly && acc.Type == AccountTypeAPIKey {
			continue
		}
		matched := false
		for _, gid := range acc.GroupIDs {
			if slices.Contains(effGroupIDs, gid) {
				matched = true
				break
			}
		}
		if !matched {
			continue
		}
		if _, dup := seen[acc.ID]; dup {
			continue
		}
		seen[acc.ID] = struct{}{}
		cp := *acc
		cp.GroupIDs = append([]int64(nil), acc.GroupIDs...)
		out = append(out, cp)
	}
	slices.SortFunc(out, func(a, b Account) int {
		if a.Priority != b.Priority {
			return a.Priority - b.Priority
		}
		return int(a.ID - b.ID)
	})
	return out, nil
}

func (r *poolTestEffectiveAccountRepo) ListByGroup(ctx context.Context, groupID int64) ([]Account, error) {
	return r.ListModelAvailabilityCandidates(ctx, &groupID, []string{PlatformOpenAI, PlatformAnthropic, PlatformGemini, PlatformAntigravity, PlatformGrok}, false)
}

func (r *poolTestEffectiveAccountRepo) ListEffectiveWithFilters(ctx context.Context, params pagination.PaginationParams, platform, _, _, _ string, userGroupID int64, _ string) ([]Account, *pagination.PaginationResult, error) {
	platforms := []string{PlatformOpenAI, PlatformAnthropic, PlatformGemini, PlatformAntigravity, PlatformGrok}
	if platform != "" {
		platforms = []string{platform}
	}
	items, err := r.ListModelAvailabilityCandidates(ctx, &userGroupID, platforms, false)
	if err != nil {
		return nil, nil, err
	}
	return items, &pagination.PaginationResult{Total: int64(len(items)), Page: params.Page, PageSize: params.PageSize}, nil
}

func (r *poolTestEffectiveAccountRepo) BindGroupsWithMode(_ context.Context, accountID int64, groupIDs []int64, mode string) error {
	acc, ok := r.accounts[accountID]
	if !ok || acc == nil {
		return ErrAccountNotFound
	}
	r.bindCalls = append(r.bindCalls, struct {
		accountID int64
		groupIDs  []int64
		mode      string
	}{accountID: accountID, groupIDs: append([]int64(nil), groupIDs...), mode: mode})
	switch mode {
	case AccountGroupBindModeAppend:
		for _, gid := range groupIDs {
			if !slices.Contains(acc.GroupIDs, gid) {
				acc.GroupIDs = append(acc.GroupIDs, gid)
			}
		}
	case AccountGroupBindModeRemove:
		acc.GroupIDs = slices.DeleteFunc(acc.GroupIDs, func(id int64) bool {
			return slices.Contains(groupIDs, id)
		})
	case AccountGroupBindModeReplace:
		acc.GroupIDs = append([]int64(nil), groupIDs...)
	default:
		return ErrInvalidGroupBindMode
	}
	return nil
}

func (r *poolTestEffectiveAccountRepo) BindGroups(ctx context.Context, accountID int64, groupIDs []int64) error {
	return r.BindGroupsWithMode(ctx, accountID, groupIDs, AccountGroupBindModeReplace)
}

func TestAPIKeyAuthSnapshotRequireOAuthOnlyRoundtrip(t *testing.T) {
	svc := &APIKeyService{}
	apiKey := profitAuthTestAPIKey()
	apiKey.Group.RequireOAuthOnly = true

	payload, err := json.Marshal(&APIKeyAuthCacheEntry{Snapshot: svc.snapshotFromAPIKey(context.Background(), apiKey)})
	require.NoError(t, err)

	var restored APIKeyAuthCacheEntry
	require.NoError(t, json.Unmarshal(payload, &restored))
	require.Equal(t, apiKeyAuthSnapshotVersion, restored.Snapshot.Version)

	materialized, used, err := svc.applyAuthCacheEntry(apiKey.Key, &restored)
	require.NoError(t, err)
	require.True(t, used)
	require.NotNil(t, materialized.Group)
	require.True(t, materialized.Group.RequireOAuthOnly, "auth cache snapshot v29 must preserve Group.RequireOAuthOnly")
}

func TestOpenAIGatewayService_AccountPoolEffectiveSchedulingAndRechecks(t *testing.T) {
	ctx := context.Background()
	userGroupID := int64(11)
	poolPlusID := int64(21)
	poolProID := int64(22)

	setupEnv := func() (*poolTestGroupRepo, *poolTestEffectiveAccountRepo, *schedulerTestGatewayCache, OpenAIWSStateStore, *OpenAIGatewayService) {
		groupRepo := newPoolTestGroupRepo()
		groupRepo.groups[userGroupID] = &Group{ID: userGroupID, Name: "ChatGPT Monthly", Kind: GroupKindUser, Platform: PlatformOpenAI, Status: StatusActive}
		groupRepo.groups[poolPlusID] = &Group{ID: poolPlusID, Name: "Plus Pool", Kind: GroupKindPool, Platform: PlatformOpenAI, Status: StatusActive}
		groupRepo.groups[poolProID] = &Group{ID: poolProID, Name: "Pro Pool", Kind: GroupKindPool, Platform: PlatformOpenAI, Status: StatusActive}
		groupRepo.refs[userGroupID] = []int64{poolPlusID, poolProID}

		// Account 501 is bound ONLY to Plus Pool (21); Account 502 is bound to BOTH Plus Pool (21) and Pro Pool (22); Account 503 is API Key in Plus Pool (21)
		acc501 := &Account{
			ID: 501, Name: "plus-oauth-501", Platform: PlatformOpenAI, Type: AccountTypeOAuth,
			Status: StatusActive, Schedulable: true, Concurrency: 4, Priority: 1,
			GroupIDs: []int64{poolPlusID},
		}
		acc502 := &Account{
			ID: 502, Name: "dual-pool-oauth-502", Platform: PlatformOpenAI, Type: AccountTypeOAuth,
			Status: StatusActive, Schedulable: true, Concurrency: 4, Priority: 5,
			GroupIDs: []int64{poolPlusID, poolProID},
		}
		acc503 := &Account{
			ID: 503, Name: "pool-apikey-503", Platform: PlatformOpenAI, Type: AccountTypeAPIKey,
			Status: StatusActive, Schedulable: true, Concurrency: 4, Priority: 0,
			GroupIDs: []int64{poolPlusID},
		}
		groupRepo.directAccounts[poolPlusID] = []int64{501, 502, 503}
		groupRepo.directAccounts[poolProID] = []int64{502}

		accRepo := &poolTestEffectiveAccountRepo{
			groupRepo: groupRepo,
			accounts:  map[int64]*Account{501: acc501, 502: acc502, 503: acc503},
		}
		cache := &schedulerTestGatewayCache{}
		wsStore := NewOpenAIWSStateStore(cache)
		cfg := &config.Config{RunMode: config.RunModeStandard}
		cfg.Gateway.Scheduling.DbFallbackEnabled = true
		cfg.Gateway.OpenAIWS.Enabled = true
		cfg.Gateway.OpenAIWS.OAuthEnabled = true
		cfg.Gateway.OpenAIWS.APIKeyEnabled = true
		cfg.Gateway.OpenAIWS.ResponsesWebsocketsV2 = true

		snapshot := NewSchedulerSnapshotService(nil, nil, accRepo, groupRepo, cfg)
		svc := &OpenAIGatewayService{
			accountRepo:        accRepo,
			cache:              cache,
			cfg:                cfg,
			rateLimitService:   newOpenAIAdvancedSchedulerRateLimitService("false"),
			concurrencyService: NewConcurrencyService(&schedulerTestConcurrencyCache{}),
			openaiWSStateStore: wsStore,
			schedulerSnapshot:  snapshot,
		}
		return groupRepo, accRepo, cache, wsStore, svc
	}

	t.Run("RequireOAuthOnly filters out APIKey accounts in referenced pool and never mutates Account.GroupIDs", func(t *testing.T) {
		groupRepo, accRepo, _, _, svc := setupEnv()
		groupRepo.groups[userGroupID].RequireOAuthOnly = true

		sel, _, err := svc.SelectAccountWithScheduler(ctx, &userGroupID, "", "sess-oauth-only", "gpt-5.1", nil, OpenAIUpstreamTransportAny, false)
		require.NoError(t, err)
		require.NotNil(t, sel)
		// Account 503 has Priority 0 (highest) and is in Plus Pool, but is Type=apikey -> must be excluded!
		require.Equal(t, int64(501), sel.Account.ID)
		// Global account GroupIDs must NEVER have userGroupID (11) injected!
		require.Equal(t, []int64{poolPlusID}, sel.Account.GroupIDs)
		require.Equal(t, []int64{poolPlusID}, accRepo.accounts[501].GroupIDs)
		if sel.ReleaseFunc != nil {
			sel.ReleaseFunc()
		}
	})

	t.Run("sticky session, WebSocket probe fallback preservation, previous_response_id, and dual-pool survival", func(t *testing.T) {
		groupRepo, accRepo, _, wsStore, svc := setupEnv()
		// Remove apikey 503 for clean OAuth pool tests
		delete(accRepo.accounts, 503)
		groupRepo.directAccounts[poolPlusID] = []int64{501, 502}

		// 1. Bind HTTP sticky session to pool account 501; neither 501 nor 502 supports WS v2.
		// When a WS probe fails across all pool candidates, it must NOT overwrite or clear the valid HTTP sticky binding to 501!
		accRepo.accounts[501].Extra = map[string]any{"openai_oauth_responses_websockets_v2_enabled": false}
		accRepo.accounts[502].Extra = map[string]any{"openai_oauth_responses_websockets_v2_enabled": false}
		require.NoError(t, svc.BindStickySession(ctx, &userGroupID, "sess-http-sticky", 501))

		_, _, wsErr := svc.SelectAccountWithScheduler(ctx, &userGroupID, "", "sess-http-sticky", "gpt-5.1", nil, OpenAIUpstreamTransportResponsesWebsocketV2, false)
		require.ErrorIs(t, wsErr, ErrNoAvailableAccounts)

		boundAfterWS, err := svc.getStickySessionAccountID(ctx, &userGroupID, "sess-http-sticky")
		require.NoError(t, err)
		require.Equal(t, int64(501), boundAfterWS, "failed WS probe must not overwrite valid HTTP sticky binding on pool account")

		// Subsequent HTTP request still hits sticky pool account 501!
		httpSel, decision, err := svc.SelectAccountWithScheduler(ctx, &userGroupID, "", "sess-http-sticky", "gpt-5.1", nil, OpenAIUpstreamTransportHTTPSSE, false)
		require.NoError(t, err)
		require.NotNil(t, httpSel)
		require.Equal(t, int64(501), httpSel.Account.ID)
		require.True(t, decision.StickySessionHit)
		if httpSel.ReleaseFunc != nil {
			httpSel.ReleaseFunc()
		}

		// 2. previous_response_id bound to WSv2-enabled pool account 501 succeeds while Plus Pool is active
		accRepo.accounts[501].Extra = map[string]any{"openai_oauth_responses_websockets_v2_enabled": true}
		require.NoError(t, wsStore.BindResponseAccount(ctx, userGroupID, "resp_pool_501", 501, time.Hour))
		prevSel, err := svc.SelectAccountByPreviousResponseID(ctx, &userGroupID, "resp_pool_501", "gpt-5.1", nil, false)
		require.NoError(t, err)
		require.NotNil(t, prevSel)
		require.Equal(t, int64(501), prevSel.Account.ID)
		if prevSel.ReleaseFunc != nil {
			prevSel.ReleaseFunc()
		}

		// 3. Deactivate Plus Pool (status = inactive):
		// - Account 501 (only in Plus Pool) loses effective membership -> previous_response_id and post-slot verification reject 501!
		// - Account 502 (also in active Pro Pool) remains schedulable via Pro Pool!
		groupRepo.groups[poolPlusID].Status = StatusInactive

		prevAfterDeactivate, err := svc.SelectAccountByPreviousResponseID(ctx, &userGroupID, "resp_pool_501", "gpt-5.1", nil, false)
		require.NoError(t, err)
		require.Nil(t, prevAfterDeactivate, "previous_response_id must reject account from deactivated pool")

		// Post-slot verification (queued before pool deactivation) must detect revocation!
		selCtx := ContextWithSelectionProfitGate(ctx, httpSel)
		_, vetoed, reason := profitControlVetoLatest(selCtx, accRepo.accounts[501], svc.schedulerSnapshot)
		require.True(t, vetoed)
		require.Equal(t, "effective_group_revoked", reason)

		// Dual-pool account 502 continues serving requests via active Pro Pool!
		survivingSel, _, err := svc.SelectAccountWithScheduler(ctx, &userGroupID, "", "sess-http-sticky", "gpt-5.1", nil, OpenAIUpstreamTransportAny, false)
		require.NoError(t, err)
		require.NotNil(t, survivingSel)
		require.Equal(t, int64(502), survivingSel.Account.ID)
		if survivingSel.ReleaseFunc != nil {
			survivingSel.ReleaseFunc()
		}
	})

	t.Run("shared simple mode excludes pool-only accounts while allowing user-grouped accounts", func(t *testing.T) {
		groupRepo, accRepo, cache, _, _ := setupEnv()
		userAcc := &Account{
			ID: 599, Name: "user-acc-599", Platform: PlatformOpenAI, Type: AccountTypeOAuth,
			Status: StatusActive, Schedulable: true, Concurrency: 2, Priority: 10,
			GroupIDs: []int64{userGroupID},
		}
		accRepo.accounts[599] = userAcc
		groupRepo.directAccounts[userGroupID] = []int64{599}

		sharedCfg := &config.Config{RunMode: config.RunModeSimple}
		sharedCfg.SimpleMode.GroupIsolation = false
		sharedCfg.Gateway.Scheduling.DbFallbackEnabled = true
		snapshot := NewSchedulerSnapshotService(nil, nil, accRepo, groupRepo, sharedCfg)
		svc := &OpenAIGatewayService{
			accountRepo:        accRepo,
			cache:              cache,
			cfg:                sharedCfg,
			rateLimitService:   newOpenAIAdvancedSchedulerRateLimitService("false"),
			concurrencyService: NewConcurrencyService(&schedulerTestConcurrencyCache{}),
			schedulerSnapshot:  snapshot,
		}

		// Direct recheck on pool-only account 501 must fail in shared simple mode
		require.Nil(t, svc.recheckSelectedOpenAIAccountFromDB(ctx, accRepo.accounts[501], &userGroupID, PlatformOpenAI, "gpt-5.1", false, ""))
		// Scheduler selects user-grouped account 599, skipping pool-only 501/502/503
		sel, _, err := svc.SelectAccountWithScheduler(ctx, &userGroupID, "", "", "gpt-5.1", nil, OpenAIUpstreamTransportAny, false)
		require.NoError(t, err)
		require.NotNil(t, sel)
		require.Equal(t, int64(599), sel.Account.ID)
		if sel.ReleaseFunc != nil {
			sel.ReleaseFunc()
		}
	})
}

type recordingModelsCacheInvalidator struct {
	invalidatedGroupIDs []int64
}

func (m *recordingModelsCacheInvalidator) InvalidateAvailableModelsCache(groupID *int64, _ string) {
	if groupID != nil {
		m.invalidatedGroupIDs = append(m.invalidatedGroupIDs, *groupID)
	}
}

func TestSchedulerSnapshotAndAdminCacheReverseFanOut(t *testing.T) {
	ctx := context.Background()
	groupRepo := newPoolTestGroupRepo()
	groupRepo.groups[11] = &Group{ID: 11, Name: "User A", Kind: GroupKindUser, Platform: PlatformOpenAI, Status: StatusActive}
	groupRepo.groups[12] = &Group{ID: 12, Name: "User B", Kind: GroupKindUser, Platform: PlatformOpenAI, Status: StatusActive}
	groupRepo.groups[21] = &Group{ID: 21, Name: "Shared Plus Pool", Kind: GroupKindPool, Platform: PlatformOpenAI, Status: StatusActive}
	groupRepo.refs[11] = []int64{21}
	groupRepo.refs[12] = []int64{21}

	snapshot := NewSchedulerSnapshotService(nil, nil, nil, groupRepo, &config.Config{RunMode: config.RunModeStandard})
	expanded, err := snapshot.expandPoolRefsToUserGroupIDs(ctx, []int64{21})
	require.NoError(t, err)
	require.ElementsMatch(t, []int64{21, 11, 12}, expanded, "pool outbox event must fan out to all referencing user groups")

	modelsInv := &recordingModelsCacheInvalidator{}
	openAISvc := &OpenAIGatewayService{}
	openAISvc.openaiVideoOptInCache.entries = map[openAIVideoOptInCacheKey]openAIVideoOptInCacheEntry{
		{groupID: 11}: {enabled: true, expiresAt: time.Now().Add(time.Minute)},
	}

	adminSvc := &adminServiceImpl{
		groupRepo:                  groupRepo,
		runtimeBlocker:             openAISvc,
		modelsListCacheInvalidator: modelsInv,
	}
	adminSvc.invalidateGroupRelatedCaches(ctx, 21)

	require.Empty(t, openAISvc.openaiVideoOptInCache.entries, "pool mutation must invalidate OpenAI video_read group opt-in cache")
	require.Equal(t, uint64(1), openAISvc.openaiVideoOptInCache.gen)
	require.ElementsMatch(t, []int64{21, 11, 12}, modelsInv.invalidatedGroupIDs, "pool mutation must invalidate models list cache for pool and all referencing user groups")
}

func TestAdminService_AccountPoolGuardsMigrationAndManifest(t *testing.T) {
	ctx := context.Background()
	groupRepo := newPoolTestGroupRepo()
	groupRepo.groups[11] = &Group{ID: 11, Name: "Pure Pool User Group", Kind: GroupKindUser, Platform: PlatformOpenAI, Status: StatusActive, RateMultiplier: 1}
	groupRepo.groups[12] = &Group{ID: 12, Name: "Direct OpenAI Group", Kind: GroupKindUser, Platform: PlatformOpenAI, Status: StatusActive, RateMultiplier: 1}
	groupRepo.groups[13] = &Group{ID: 13, Name: "Claude User Group", Kind: GroupKindUser, Platform: PlatformAnthropic, Status: StatusActive, RateMultiplier: 1}
	groupRepo.groups[21] = &Group{ID: 21, Name: "Plus Pool", Kind: GroupKindPool, Platform: PlatformOpenAI, Status: StatusActive, RateMultiplier: 1}
	groupRepo.refs[11] = []int64{21}
	groupRepo.directAccounts[11] = nil // 0 direct accounts!
	groupRepo.directAccounts[12] = []int64{601}
	groupRepo.directAccounts[21] = []int64{501}

	accRepo := &poolTestEffectiveAccountRepo{
		groupRepo: groupRepo,
		accounts: map[int64]*Account{
			501: {ID: 501, Name: "pool-oauth-501", Platform: PlatformOpenAI, Type: AccountTypeOAuth, Status: StatusActive, Schedulable: true, GroupIDs: []int64{21}},
			601: {ID: 601, Name: "direct-oauth-601", Platform: PlatformOpenAI, Type: AccountTypeOAuth, Status: StatusActive, Schedulable: true, GroupIDs: []int64{12}},
			701: {ID: 701, Name: "claude-701", Platform: PlatformAnthropic, Type: AccountTypeOAuth, Status: StatusActive, Schedulable: true, GroupIDs: []int64{13}},
		},
	}

	adminSvc := &adminServiceImpl{
		cfg:         &config.Config{RunMode: config.RunModeStandard},
		groupRepo:   groupRepo,
		accountRepo: accRepo,
	}

	t.Run("rejects non-OpenAI pool creation and forbidden strategy fields on pool", func(t *testing.T) {
		_, err := adminSvc.CreateGroup(ctx, &CreateGroupInput{
			Name:     "Anthropic Pool",
			Kind:     GroupKindPool,
			Platform: PlatformAnthropic,
		})
		require.ErrorIs(t, err, ErrPoolPlatformMismatch)

		_, err = adminSvc.CreateGroup(ctx, &CreateGroupInput{
			Name:             "Invalid Priced Pool",
			Kind:             GroupKindPool,
			Platform:         PlatformOpenAI,
			SubscriptionType: SubscriptionTypeSubscription,
		})
		require.Error(t, err)
		require.Contains(t, err.Error(), "account pool")

		badRate := 2.5
		_, err = adminSvc.UpdateGroup(ctx, 21, &UpdateGroupInput{RateMultiplier: &badRate})
		require.Error(t, err)

		// Changing kind is immutable
		_, err = adminSvc.UpdateGroup(ctx, 21, &UpdateGroupInput{Kind: GroupKindUser})
		require.Error(t, err)
	})

	t.Run("copy_accounts_from_group_ids rejects 0-direct-account source BEFORE clearing target bindings", func(t *testing.T) {
		// Group 11 has 1 effective account via Plus Pool (21), but 0 direct accounts!
		// Updating Group 12 with copy_accounts_from_group_ids=[11] MUST fail with ErrDirectAccountSourceEmpty
		// and MUST NOT call DeleteAccountGroupsByGroupID(12)!
		_, err := adminSvc.UpdateGroup(ctx, 12, &UpdateGroupInput{
			CopyAccountsFromGroupIDs: []int64{11},
		})
		require.ErrorIs(t, err, ErrDirectAccountSourceEmpty)
		require.Empty(t, groupRepo.deleteClearCalled, "target group's existing bindings must not be cleared when source has 0 direct accounts")
		require.Equal(t, []int64{601}, groupRepo.directAccounts[12])
	})

	t.Run("BulkBindAccountGroups supports append, remove, replace and rejects cross-platform pool binding", func(t *testing.T) {
		// Append pool 21 to direct OpenAI account 601 (preserves existing binding 12!)
		res, err := adminSvc.BulkBindAccountGroups(ctx, &BulkBindAccountsInput{
			AccountIDs: []int64{601},
			GroupIDs:   []int64{21},
			Mode:       AccountGroupBindModeAppend,
		})
		require.NoError(t, err)
		require.Equal(t, 1, res.Success)
		require.Equal(t, []int64{12, 21}, accRepo.accounts[601].GroupIDs)

		// Idempotent re-append
		res, err = adminSvc.BulkBindAccountGroups(ctx, &BulkBindAccountsInput{
			AccountIDs: []int64{601},
			GroupIDs:   []int64{21},
			Mode:       AccountGroupBindModeAppend,
		})
		require.NoError(t, err)
		require.Equal(t, 1, res.Success)
		require.Equal(t, []int64{12, 21}, accRepo.accounts[601].GroupIDs)

		// Remove direct binding 12 while keeping pool binding 21!
		res, err = adminSvc.BulkBindAccountGroups(ctx, &BulkBindAccountsInput{
			AccountIDs: []int64{601},
			GroupIDs:   []int64{12},
			Mode:       AccountGroupBindModeRemove,
		})
		require.NoError(t, err)
		require.Equal(t, 1, res.Success)
		require.Equal(t, []int64{21}, accRepo.accounts[601].GroupIDs)

		// Reject binding Anthropic account 701 into OpenAI pool 21 with ErrPoolPlatformMismatch
		_, err = adminSvc.BulkBindAccountGroups(ctx, &BulkBindAccountsInput{
			AccountIDs: []int64{701},
			GroupIDs:   []int64{21},
			Mode:       AccountGroupBindModeAppend,
		})
		require.ErrorIs(t, err, ErrPoolPlatformMismatch)
	})

	t.Run("Codex Manifest accepts pool-supplied effective accounts and ListEffectiveAccounts enforces purpose", func(t *testing.T) {
		items, total, err := adminSvc.ListEffectiveAccounts(ctx, 1, 20, PlatformOpenAI, "", "", "", 11, "", "codex_manifest", "", "")
		require.NoError(t, err)
		require.Equal(t, int64(2), total)
		require.Len(t, items, 2)
		require.Equal(t, []int64{501, 601}, []int64{items[0].ID, items[1].ID})

		mgmtItems, mgmtTotal, err := adminSvc.ListEffectiveAccounts(ctx, 1, 20, "", "", "", "", 11, "", "account_management", "", "")
		require.NoError(t, err)
		require.Equal(t, int64(2), mgmtTotal)
		require.Len(t, mgmtItems, 2)

		_, _, err = adminSvc.ListEffectiveAccounts(ctx, 1, 20, PlatformOpenAI, "", "", "", 11, "", "unknown_purpose", "", "")
		require.Error(t, err)

		// Updating pure pool-backed User Group 11 with Codex Manifest pinned to pool account 501 succeeds!
		manifestCfg := domain.GroupCodexModelsManifestConfig{
			Enabled:             true,
			AccountIDs:          []int64{501},
			FallbackToScheduler: true,
		}
		updated, err := adminSvc.UpdateGroup(ctx, 11, &UpdateGroupInput{
			CodexModelsManifestConfig: &manifestCfg,
		})
		require.NoError(t, err)
		require.True(t, updated.CodexModelsManifestConfig.Enabled)
		require.Equal(t, []int64{501}, updated.CodexModelsManifestConfig.AccountIDs)
	})

	t.Run("rejects binding pool group (kind=pool) to user resources with ErrPoolGroupNotBindable", func(t *testing.T) {
		// 1. FallbackGroupID pointing to pool
		poolID := int64(21)
		_, err := adminSvc.UpdateGroup(ctx, 13, &UpdateGroupInput{FallbackGroupID: &poolID})
		require.ErrorIs(t, err, ErrPoolGroupNotBindable)

		// 2. Pool referencing another pool
		_, err = adminSvc.UpdateGroupPoolRefs(ctx, 21, []GroupPoolRefInput{{PoolGroupID: 21}})
		require.Error(t, err)

		// 3. Delete pool while still referenced by User Group 11 -> 409 ErrPoolGroupInUse
		err = adminSvc.DeleteGroup(ctx, 21)
		require.ErrorIs(t, err, ErrPoolGroupInUse)

		// 4. APIKeyService rejects binding API Key to pool group (even for admin user)
		apiKeySvc := &APIKeyService{groupRepo: groupRepo}
		require.False(t, apiKeySvc.canUserBindGroup(ctx, &User{ID: 1, Role: RoleAdmin, Status: StatusActive}, groupRepo.groups[21]))

		// 5. SubscriptionService rejects assigning subscription to pool group
		subSvc := &SubscriptionService{groupRepo: groupRepo}
		_, _, err = subSvc.AssignOrExtendSubscription(ctx, &AssignSubscriptionInput{
			UserID:       1,
			GroupID:      21,
			ValidityDays: 30,
		})
		require.ErrorIs(t, err, ErrPoolGroupNotBindable)

		// 6. ChannelService rejects binding channel to pool group
		chSvc := &ChannelService{groupRepo: groupRepo}
		err = chSvc.validateChannelUserGroups(ctx, []int64{21}, nil)
		require.ErrorIs(t, err, ErrPoolGroupNotBindable)
	})

	t.Run("copy_accounts_from_group_ids uses atomic ReplaceGroupAccounts and preserves target bindings on error", func(t *testing.T) {
		groupRepo.directAccounts[12] = []int64{601}
		groupRepo.replaceErr = errors.New("simulated transient db error")
		defer func() { groupRepo.replaceErr = nil }()

		_, err := adminSvc.UpdateGroup(ctx, 12, &UpdateGroupInput{
			CopyAccountsFromGroupIDs: []int64{21},
		})
		require.Error(t, err)
		require.Empty(t, groupRepo.deleteClearCalled, "must use atomic ReplaceGroupAccounts rather than non-transactional clear+bind")
		require.Equal(t, []int64{601}, groupRepo.directAccounts[12], "failed atomic replace must keep existing direct bindings intact")
	})
}

type poolHotPathSchedulerCache struct {
	SchedulerCache
	accounts map[int64]*Account
}

func (c *poolHotPathSchedulerCache) GetAccount(_ context.Context, accountID int64) (*Account, error) {
	if acc, ok := c.accounts[accountID]; ok && acc != nil {
		cp := *acc
		return &cp, nil
	}
	return nil, nil
}

func TestSchedulerSnapshotService_HotPathZeroDBQueriesWithCache(t *testing.T) {
	ctx := context.Background()
	userGroupID := int64(11)
	directGroupID := int64(12)
	poolPlusID := int64(21)

	groupRepo := newPoolTestGroupRepo()
	userGroup := &Group{ID: userGroupID, Name: "Pool User Group", Kind: GroupKindUser, Platform: PlatformOpenAI, Status: StatusActive, Hydrated: true}
	directGroup := &Group{ID: directGroupID, Name: "Direct User Group", Kind: GroupKindUser, Platform: PlatformOpenAI, Status: StatusActive, Hydrated: true}
	groupRepo.groups[userGroupID] = userGroup
	groupRepo.groups[directGroupID] = directGroup
	groupRepo.groups[poolPlusID] = &Group{ID: poolPlusID, Name: "Plus Pool", Kind: GroupKindPool, Platform: PlatformOpenAI, Status: StatusActive, Hydrated: true}
	groupRepo.refs[userGroupID] = []int64{poolPlusID}
	groupRepo.directAccounts[directGroupID] = []int64{601}
	groupRepo.directAccounts[poolPlusID] = []int64{501}

	poolAcc := &Account{ID: 501, Platform: PlatformOpenAI, Type: AccountTypeOAuth, Status: StatusActive, Schedulable: true, GroupIDs: []int64{poolPlusID}}
	directAcc := &Account{ID: 601, Platform: PlatformOpenAI, Type: AccountTypeOAuth, Status: StatusActive, Schedulable: true, GroupIDs: []int64{directGroupID}}

	schedCache := &poolHotPathSchedulerCache{
		accounts: map[int64]*Account{
			501: poolAcc,
			601: directAcc,
		},
	}
	cfg := &config.Config{RunMode: config.RunModeStandard}
	snapshot := NewSchedulerSnapshotService(schedCache, nil, nil, groupRepo, cfg)

	// 1. Direct-bound account with authenticated ctxkey.Group: 0 DB queries across all hot-path checks!
	directCtx := context.WithValue(ctx, ctxkey.Group, directGroup)
	for range 20 {
		hydrated, err := snapshot.hydrateSelectedAccountWithConfig(directCtx, cfg, &directGroupID, directAcc)
		require.NoError(t, err)
		require.Equal(t, int64(601), hydrated.ID)
		require.True(t, snapshot.AccountBelongsToEffectiveGroupWithConfig(directCtx, cfg, directAcc, &directGroupID))
		_, ok := snapshot.VerifySelectedAccountEffectiveGroupWithConfig(directCtx, cfg, directAcc, &directGroupID)
		require.True(t, ok)
	}
	require.Equal(t, 0, groupRepo.getByIDLiteCalls, "direct account with ctxkey.Group must execute 0 GetByIDLite queries")
	require.Equal(t, 0, groupRepo.listEffIDsCalls, "direct account with ctxkey.Group must execute 0 ListEffectiveGroupIDs queries")
	require.Equal(t, 0, groupRepo.belongsSQLCalls, "direct account with ctxkey.Group must execute 0 AccountBelongsToEffectiveGroup queries")

	// 2. Pool-supplied account: 1 cold load (GetByIDLite + ListEffectiveGroupIDs), then 0 DB queries across repeated hot-path checks!
	poolCtx := context.WithValue(ctx, ctxkey.Group, userGroup)
	for range 25 {
		hydrated, err := snapshot.hydrateSelectedAccountWithConfig(poolCtx, cfg, &userGroupID, poolAcc)
		require.NoError(t, err)
		require.Equal(t, int64(501), hydrated.ID)
		require.True(t, snapshot.AccountBelongsToEffectiveGroupWithConfig(poolCtx, cfg, poolAcc, &userGroupID))
		_, ok := snapshot.VerifySelectedAccountEffectiveGroupWithConfig(poolCtx, cfg, poolAcc, &userGroupID)
		require.True(t, ok)
	}
	require.Equal(t, 1, groupRepo.getByIDLiteCalls, "pool-backed user group must warm cache once without per-request GetByIDLite")
	require.Equal(t, 1, groupRepo.listEffIDsCalls, "pool-backed user group must warm cache once without per-request ListEffectiveGroupIDs")
	require.Equal(t, 0, groupRepo.belongsSQLCalls, "hydrated pool account must evaluate membership in memory without AccountBelongsToEffectiveGroup SQL")

	// 3. Deactivate pool + trigger admin cache invalidation -> immediate revocation on next hot-path check!
	groupRepo.groups[poolPlusID].Status = StatusInactive
	openAISvc := &OpenAIGatewayService{schedulerSnapshot: snapshot}
	adminSvc := &adminServiceImpl{groupRepo: groupRepo, runtimeBlocker: openAISvc}
	adminSvc.invalidateGroupRelatedCaches(ctx, poolPlusID)

	_, err := snapshot.hydrateSelectedAccountWithConfig(poolCtx, cfg, &userGroupID, poolAcc)
	require.ErrorIs(t, err, ErrNoAvailableAccounts, "revoked pool account must fail hydration immediately after invalidation")
	_, ok := snapshot.VerifySelectedAccountEffectiveGroupWithConfig(poolCtx, cfg, poolAcc, &userGroupID)
	require.False(t, ok)
}
