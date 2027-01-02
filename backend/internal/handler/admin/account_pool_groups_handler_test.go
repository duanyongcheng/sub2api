package admin

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/Wei-Shaw/sub2api/internal/config"
	"github.com/Wei-Shaw/sub2api/internal/service"
	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/require"
)

type poolAwareStubAdminService struct {
	*stubAdminService
	poolRefsView      *service.GroupPoolRefsView
	poolRefsErr       error
	lastUpdatedRefs   []service.GroupPoolRefInput
	effectiveAccounts []service.Account
	effectiveErr      error
	lastBulkBindInput *service.BulkBindAccountsInput
	bulkBindResult    *service.BulkUpdateAccountsResult
	bulkBindErr       error
	deleteErr         error
}

func (s *poolAwareStubAdminService) ListGroupsWithKind(_ context.Context, page, pageSize int, platform, status, search, kind string, isExclusive *bool, sortBy, sortOrder string) ([]service.Group, int64, error) {
	var filtered []service.Group
	for _, g := range s.groups {
		if kind != "" && kind != "all" && g.EffectiveKind() != kind {
			continue
		}
		if platform != "" && g.Platform != platform {
			continue
		}
		if status != "" && g.Status != status {
			continue
		}
		filtered = append(filtered, g)
	}
	return filtered, int64(len(filtered)), nil
}

var (
	_ service.AdminGroupPoolService   = (*poolAwareStubAdminService)(nil)
	_ service.AdminAccountPoolService = (*poolAwareStubAdminService)(nil)
)

func (s *poolAwareStubAdminService) GetAllGroupsByKind(_ context.Context, platform, kind string, includeInactive bool) ([]service.Group, error) {
	wantKind := kind
	if wantKind == "" {
		wantKind = service.GroupKindUser
	}
	var out []service.Group
	for _, g := range s.groups {
		if !includeInactive && !g.IsActive() {
			continue
		}
		if platform != "" && g.Platform != platform {
			continue
		}
		if wantKind != "all" && g.EffectiveKind() != wantKind {
			continue
		}
		out = append(out, g)
	}
	return out, nil
}

func (s *poolAwareStubAdminService) GetGroupPoolRefs(_ context.Context, groupID int64) (*service.GroupPoolRefsView, error) {
	if s.poolRefsErr != nil {
		return nil, s.poolRefsErr
	}
	if s.poolRefsView != nil {
		return s.poolRefsView, nil
	}
	return &service.GroupPoolRefsView{GroupID: groupID}, nil
}

func (s *poolAwareStubAdminService) UpdateGroupPoolRefs(_ context.Context, groupID int64, refs []service.GroupPoolRefInput) (*service.GroupPoolRefsView, error) {
	s.lastUpdatedRefs = refs
	if s.poolRefsErr != nil {
		return nil, s.poolRefsErr
	}
	if s.poolRefsView != nil {
		return s.poolRefsView, nil
	}
	return &service.GroupPoolRefsView{GroupID: groupID}, nil
}

func (s *poolAwareStubAdminService) DeleteGroup(ctx context.Context, id int64) error {
	if s.deleteErr != nil {
		return s.deleteErr
	}
	return s.stubAdminService.DeleteGroup(ctx, id)
}

func (s *poolAwareStubAdminService) ListEffectiveAccounts(_ context.Context, _, _ int, _, _, _, _ string, _ int64, _, purpose, _, _ string) ([]service.Account, int64, error) {
	if s.effectiveErr != nil {
		return nil, 0, s.effectiveErr
	}
	if purpose != "codex_manifest" && purpose != "account_management" {
		return nil, 0, service.ErrPoolGroupNotBindable
	}
	return s.effectiveAccounts, int64(len(s.effectiveAccounts)), nil
}

func (s *poolAwareStubAdminService) BulkBindAccountGroups(_ context.Context, input *service.BulkBindAccountsInput) (*service.BulkUpdateAccountsResult, error) {
	s.lastBulkBindInput = input
	if s.bulkBindErr != nil {
		return nil, s.bulkBindErr
	}
	if s.bulkBindResult != nil {
		return s.bulkBindResult, nil
	}
	return &service.BulkUpdateAccountsResult{
		Success:    len(input.AccountIDs),
		SuccessIDs: input.AccountIDs,
	}, nil
}

func TestGroupHandler_AccountPoolEndpointsAndModeBoundaries(t *testing.T) {
	gin.SetMode(gin.TestMode)

	t.Run("standard mode supports pool-refs GET/PUT, kind filtering, and 409 POOL_GROUP_IN_USE", func(t *testing.T) {
		base := newStubAdminService()
		base.groups = []service.Group{
			{ID: 11, Name: "ChatGPT Monthly", Kind: service.GroupKindUser, Platform: service.PlatformOpenAI, Status: service.StatusActive, DirectAccountCount: 0, AccountCount: 50, AvailableAccountCount: 45, ActiveAccountCount: 45, AuthFailed401Count: 2, PoolRefCount: 1},
			{ID: 21, Name: "Plus Pool", Kind: service.GroupKindPool, Platform: service.PlatformOpenAI, Status: service.StatusActive, DirectAccountCount: 50, AccountCount: 50, AvailableAccountCount: 45, ActiveAccountCount: 45, AuthFailed401Count: 2},
		}
		svc := &poolAwareStubAdminService{
			stubAdminService: base,
			poolRefsView: &service.GroupPoolRefsView{
				GroupID: 11,
				Refs: []service.GroupPoolRefDetail{
					{PoolGroupID: 21, Name: "Plus Pool", Platform: service.PlatformOpenAI, Status: service.StatusActive},
				},
				EffectiveSummary: service.GroupHealthSummary{
					DirectAccountCount:    0,
					AccountCount:          50,
					AvailableAccountCount: 45,
					ActiveAccountCount:    45,
					AuthFailed401Count:    2,
					PoolRefCount:          1,
				},
			},
		}

		h := NewGroupHandlerWithConfig(svc, nil, nil, &config.Config{RunMode: config.RunModeStandard})
		r := gin.New()
		r.GET("/groups", h.List)
		r.GET("/groups/all", h.GetAll)
		r.GET("/groups/:id/pool-refs", h.GetPoolRefs)
		r.PUT("/groups/:id/pool-refs", h.UpdatePoolRefs)
		r.DELETE("/groups/:id", h.Delete)

		// Default /groups/all returns kind='user' only!
		recAllDefault := httptest.NewRecorder()
		r.ServeHTTP(recAllDefault, httptest.NewRequest(http.MethodGet, "/groups/all", nil))
		require.Equal(t, http.StatusOK, recAllDefault.Code)
		var allDefault struct {
			Data []map[string]any `json:"data"`
		}
		require.NoError(t, json.Unmarshal(recAllDefault.Body.Bytes(), &allDefault))
		require.Len(t, allDefault.Data, 1)
		require.Equal(t, "user", allDefault.Data[0]["kind"])

		// /groups/all?kind=all returns both user and pool!
		recAllBoth := httptest.NewRecorder()
		r.ServeHTTP(recAllBoth, httptest.NewRequest(http.MethodGet, "/groups/all?kind=all", nil))
		require.Equal(t, http.StatusOK, recAllBoth.Code)
		require.NoError(t, json.Unmarshal(recAllBoth.Body.Bytes(), &allDefault))
		require.Len(t, allDefault.Data, 2)

		// GET /groups/11/pool-refs
		recRefs := httptest.NewRecorder()
		r.ServeHTTP(recRefs, httptest.NewRequest(http.MethodGet, "/groups/11/pool-refs", nil))
		require.Equal(t, http.StatusOK, recRefs.Code)
		require.Contains(t, recRefs.Body.String(), `"auth_failed_401_count":2`)

		// PUT /groups/11/pool-refs
		putReq := httptest.NewRequest(http.MethodPut, "/groups/11/pool-refs", bytes.NewBufferString(`{"refs":[{"pool_group_id":21,"sort_order":0}]}`))
		putReq.Header.Set("Content-Type", "application/json")
		recPut := httptest.NewRecorder()
		r.ServeHTTP(recPut, putReq)
		require.Equal(t, http.StatusOK, recPut.Code)
		require.Len(t, svc.lastUpdatedRefs, 1)
		require.Equal(t, int64(21), svc.lastUpdatedRefs[0].PoolGroupID)

		// DELETE /groups/21 when referenced -> 409 POOL_GROUP_IN_USE
		svc.deleteErr = service.ErrPoolGroupInUse
		recDel := httptest.NewRecorder()
		r.ServeHTTP(recDel, httptest.NewRequest(http.MethodDelete, "/groups/21", nil))
		require.Equal(t, http.StatusConflict, recDel.Code)
		require.Contains(t, recDel.Body.String(), "POOL_GROUP_IN_USE")
	})

	t.Run("shared simple mode rejects pool operations with POOL_UNSUPPORTED_IN_SHARED_MODE while isolated simple mode allows them", func(t *testing.T) {
		svc := &poolAwareStubAdminService{stubAdminService: newStubAdminService()}

		sharedCfg := &config.Config{RunMode: config.RunModeSimple}
		sharedCfg.SimpleMode.GroupIsolation = false
		hShared := NewGroupHandlerWithConfig(svc, nil, nil, sharedCfg)
		rShared := gin.New()
		rShared.POST("/groups", hShared.Create)
		rShared.GET("/groups/:id/pool-refs", hShared.GetPoolRefs)

		reqCreate := httptest.NewRequest(http.MethodPost, "/groups", bytes.NewBufferString(`{"name":"Pool","kind":"pool","platform":"openai"}`))
		reqCreate.Header.Set("Content-Type", "application/json")
		recCreate := httptest.NewRecorder()
		rShared.ServeHTTP(recCreate, reqCreate)
		require.Equal(t, http.StatusBadRequest, recCreate.Code)
		require.Contains(t, recCreate.Body.String(), "POOL_UNSUPPORTED_IN_SHARED_MODE")

		recRefs := httptest.NewRecorder()
		rShared.ServeHTTP(recRefs, httptest.NewRequest(http.MethodGet, "/groups/11/pool-refs", nil))
		require.Equal(t, http.StatusBadRequest, recRefs.Code)
		require.Contains(t, recRefs.Body.String(), "POOL_UNSUPPORTED_IN_SHARED_MODE")

		// Isolated simple mode allows pool creation and pool-refs!
		isoCfg := &config.Config{RunMode: config.RunModeSimple}
		isoCfg.SimpleMode.GroupIsolation = true
		hIso := NewGroupHandlerWithConfig(svc, nil, nil, isoCfg)
		rIso := gin.New()
		rIso.GET("/groups/:id/pool-refs", hIso.GetPoolRefs)
		recIso := httptest.NewRecorder()
		rIso.ServeHTTP(recIso, httptest.NewRequest(http.MethodGet, "/groups/11/pool-refs", nil))
		require.Equal(t, http.StatusOK, recIso.Code)
	})
}

func TestAccountHandler_EffectiveGroupAndBulkBind(t *testing.T) {
	gin.SetMode(gin.TestMode)
	baseRouter, baseStub := setupAccountListRouter()
	_ = baseRouter

	svc := &poolAwareStubAdminService{
		stubAdminService: baseStub,
		effectiveAccounts: []service.Account{
			{ID: 501, Name: "pool-oauth-501", Platform: service.PlatformOpenAI, Type: service.AccountTypeOAuth, Status: service.StatusActive, Schedulable: true, GroupIDs: []int64{21}},
		},
	}
	h := NewAccountHandler(svc, nil, nil, nil, nil, nil, nil, nil, nil, nil, nil, nil, nil, nil)
	r := gin.New()
	r.GET("/api/v1/admin/accounts", h.List)
	r.POST("/api/v1/admin/accounts/bulk-bind", h.BulkBind)

	// 1. effective_group without purpose=codex_manifest -> 400
	recMissingPurpose := httptest.NewRecorder()
	r.ServeHTTP(recMissingPurpose, httptest.NewRequest(http.MethodGet, "/api/v1/admin/accounts?effective_group=11", nil))
	require.Equal(t, http.StatusBadRequest, recMissingPurpose.Code)

	// 2. effective_group=11&purpose=codex_manifest (and purpose=account_management) returns pool-supplied account 501!
	recEffective := httptest.NewRecorder()
	r.ServeHTTP(recEffective, httptest.NewRequest(http.MethodGet, "/api/v1/admin/accounts?effective_group=11&purpose=codex_manifest", nil))
	require.Equal(t, http.StatusOK, recEffective.Code)
	require.Contains(t, recEffective.Body.String(), `"pool-oauth-501"`)

	recAccountMgmt := httptest.NewRecorder()
	r.ServeHTTP(recAccountMgmt, httptest.NewRequest(http.MethodGet, "/api/v1/admin/accounts?effective_group=11&purpose=account_management", nil))
	require.Equal(t, http.StatusOK, recAccountMgmt.Code)
	require.Contains(t, recAccountMgmt.Body.String(), `"pool-oauth-501"`)

	// 3. POST /api/v1/admin/accounts/bulk-bind with append mode
	bindBody := `{"account_ids":[501,502],"group_ids":[21],"mode":"append"}`
	reqBind := httptest.NewRequest(http.MethodPost, "/api/v1/admin/accounts/bulk-bind", bytes.NewBufferString(bindBody))
	reqBind.Header.Set("Content-Type", "application/json")
	recBind := httptest.NewRecorder()
	r.ServeHTTP(recBind, reqBind)
	require.Equal(t, http.StatusOK, recBind.Code)
	require.NotNil(t, svc.lastBulkBindInput)
	require.Equal(t, service.AccountGroupBindModeAppend, svc.lastBulkBindInput.Mode)
	require.Equal(t, []int64{21}, svc.lastBulkBindInput.GroupIDs)
	require.Equal(t, []int64{501, 502}, svc.lastBulkBindInput.AccountIDs)
}
