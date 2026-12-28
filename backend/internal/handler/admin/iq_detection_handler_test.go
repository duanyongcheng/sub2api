package admin

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"strconv"
	"sync"
	"testing"
	"time"

	"github.com/Wei-Shaw/sub2api/internal/config"
	"github.com/Wei-Shaw/sub2api/internal/server/middleware"
	"github.com/Wei-Shaw/sub2api/internal/service"
	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/require"
)

type handlerIQRepoStub struct {
	service.IQDetectionQuarantineRepository
	mu   sync.Mutex
	cfg  service.IQDetectionConfig
	runs []service.IQDetectionRun

	quarantineFilter service.IQDetectionQuarantineFilter
	quarantineLogs   []service.IQDetectionQuarantineLog
	quarantineTotal  int64
	quarantineErr    error
	lastRunFilter    service.IQDetectionRunFilter
}

func (r *handlerIQRepoStub) CountQuarantinedAccounts(context.Context) (int64, error) {
	return 0, nil
}

func (r *handlerIQRepoStub) GetConfig(_ context.Context) (*service.IQDetectionConfig, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	c := r.cfg
	c.GroupIDs = append([]int64(nil), r.cfg.GroupIDs...)
	c.GroupModels = make(map[int64]string, len(r.cfg.GroupModels))
	for k, v := range r.cfg.GroupModels {
		c.GroupModels[k] = v
	}
	c.GroupBenchmarks = make(map[int64][]string, len(r.cfg.GroupBenchmarks))
	for k, v := range r.cfg.GroupBenchmarks {
		c.GroupBenchmarks[k] = append([]string(nil), v...)
	}
	return &c, nil
}

func (r *handlerIQRepoStub) UpdateConfig(_ context.Context, cfg service.IQDetectionConfig, expectedVersion int64) (*service.IQDetectionConfig, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.cfg.Version != expectedVersion {
		return nil, service.ErrIQDetectionConfigConflict
	}
	cfg.Version = expectedVersion + 1
	cfg.UpdatedAt = time.Now().UTC()
	copiedModels := make(map[int64]string, len(cfg.GroupModels))
	for k, v := range cfg.GroupModels {
		copiedModels[k] = v
	}
	cfg.GroupModels = copiedModels
	copiedBenchmarks := make(map[int64][]string, len(cfg.GroupBenchmarks))
	for k, v := range cfg.GroupBenchmarks {
		copiedBenchmarks[k] = append([]string(nil), v...)
	}
	cfg.GroupBenchmarks = copiedBenchmarks
	r.cfg = cfg
	c := r.cfg
	return &c, nil
}

func (r *handlerIQRepoStub) ClaimScheduledTasks(_ context.Context, _ time.Time) (*service.IQDetectionConfig, []service.IQScheduledTask, error) {
	return nil, nil, nil
}

func (r *handlerIQRepoStub) GetLatestRunsByGroupBenchmarkModel(_ context.Context, _ []int64) (map[int64]map[string]map[string]*service.IQDetectionRun, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	out := make(map[int64]map[string]map[string]*service.IQDetectionRun)
	for i := range r.runs {
		cp := r.runs[i]
		bt := service.NormalizeIQBenchmarkType(cp.BenchmarkType)
		if out[cp.GroupID] == nil {
			out[cp.GroupID] = make(map[string]map[string]*service.IQDetectionRun)
		}
		if out[cp.GroupID][bt] == nil {
			out[cp.GroupID][bt] = make(map[string]*service.IQDetectionRun)
		}
		if _, ok := out[cp.GroupID][bt][cp.RequestedModel]; !ok {
			out[cp.GroupID][bt][cp.RequestedModel] = &cp
		}
	}
	return out, nil
}

func (r *handlerIQRepoStub) CreateRun(_ context.Context, run *service.IQDetectionRun) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	run.ID = int64(len(r.runs) + 1)
	copied := *run
	copied.Samples = append([]service.IQDetectionSample(nil), run.Samples...)
	r.runs = append([]service.IQDetectionRun{copied}, r.runs...)
	return nil
}

func (r *handlerIQRepoStub) GetLatestRunsByGroupIDs(_ context.Context, _ []int64) (map[int64]*service.IQDetectionRun, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	out := make(map[int64]*service.IQDetectionRun)
	for i := range r.runs {
		gid := r.runs[i].GroupID
		if _, ok := out[gid]; !ok {
			cp := r.runs[i]
			out[gid] = &cp
		}
	}
	return out, nil
}

func (r *handlerIQRepoStub) GetLatestRunsByGroupAndBenchmark(_ context.Context, _ []int64) (map[int64]map[string]*service.IQDetectionRun, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	out := make(map[int64]map[string]*service.IQDetectionRun)
	for i := range r.runs {
		gid := r.runs[i].GroupID
		bt := service.NormalizeIQBenchmarkType(r.runs[i].BenchmarkType)
		if out[gid] == nil {
			out[gid] = make(map[string]*service.IQDetectionRun)
		}
		if _, ok := out[gid][bt]; !ok {
			cp := r.runs[i]
			out[gid][bt] = &cp
		}
	}
	return out, nil
}

func (r *handlerIQRepoStub) ListRuns(_ context.Context, filter service.IQDetectionRunFilter) ([]service.IQDetectionRun, int64, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.lastRunFilter = filter
	cp := append([]service.IQDetectionRun(nil), r.runs...)
	return cp, int64(len(cp)), nil
}

func (r *handlerIQRepoStub) ListQuarantineLogs(_ context.Context, filter service.IQDetectionQuarantineFilter) ([]service.IQDetectionQuarantineLog, int64, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.quarantineFilter = filter
	return r.quarantineLogs, r.quarantineTotal, r.quarantineErr
}

func (r *handlerIQRepoStub) PruneGroupRuns(_ context.Context, _ int64, _ int) error {
	return nil
}

type handlerIQGroupRepoStub struct {
	service.GroupRepository
	groups map[int64]*service.Group
}

func (g *handlerIQGroupRepoStub) GetByIDLite(_ context.Context, id int64) (*service.Group, error) {
	if grp, ok := g.groups[id]; ok {
		return grp, nil
	}
	return nil, errors.New("not found")
}

type handlerIQAccountRepoStub struct {
	service.AccountRepository
	accounts []service.Account
}

func (a *handlerIQAccountRepoStub) ListSchedulableByGroupIDAndPlatform(_ context.Context, _ int64, _ string) ([]service.Account, error) {
	return a.accounts, nil
}

type handlerIQProberStub struct {
	fn func(ctx context.Context, account *service.Account, model string, effort string, prompt string) (*service.IQDetectionProbeResult, error)
}

func (p *handlerIQProberStub) ProbeAccount(ctx context.Context, account *service.Account, model string, effort string, prompt string) (*service.IQDetectionProbeResult, error) {
	if p != nil && p.fn != nil {
		return p.fn(ctx, account, model, effort, prompt)
	}
	return &service.IQDetectionProbeResult{
		Protocol:        "codex_oauth_responses",
		InputTokens:     120,
		OutputTokens:    410,
		ReasoningTokens: 380,
		ResponseModel:   model,
		AnswerText:      "答案是 21",
	}, nil
}

func setupIQDetectionTestRouterWithProber(prober service.IQDetectionProber) (*gin.Engine, *handlerIQRepoStub, *service.IQDetectionService) {
	gin.SetMode(gin.TestMode)
	repo := &handlerIQRepoStub{
		cfg:  service.DefaultIQDetectionConfig(),
		runs: []service.IQDetectionRun{},
	}
	groupRepo := &handlerIQGroupRepoStub{
		groups: map[int64]*service.Group{
			11: {ID: 11, Name: "codex-group", Platform: service.PlatformOpenAI, Status: service.StatusActive},
			22: {ID: 22, Name: "gemini-group", Platform: service.PlatformGemini, Status: service.StatusActive},
			33: {ID: 33, Name: "composite-group", Platform: service.PlatformComposite, Status: service.StatusActive},
			44: {ID: 44, Name: "typesafe-group", Platform: service.PlatformTypeSafe, Status: service.StatusActive},
			55: {ID: 55, Name: "quarantine", Platform: service.PlatformOpenAI, Status: service.StatusDisabled},
		},
	}
	accountRepo := &handlerIQAccountRepoStub{
		accounts: []service.Account{
			{ID: 1, Name: "codex-acc", Platform: service.PlatformOpenAI, Type: service.AccountTypeOAuth, Status: service.StatusActive, Schedulable: true},
		},
	}
	if prober == nil {
		prober = &handlerIQProberStub{}
	}
	svc := service.NewIQDetectionService(repo, groupRepo, accountRepo, prober)
	h := NewIQDetectionHandler(svc)

	r := gin.New()
	grp := r.Group("/api/v1/admin/iq-detection")
	grp.GET("/config", h.GetConfig)
	grp.PUT("/config", h.UpdateConfig)
	grp.GET("/overview", h.GetOverview)
	grp.GET("/runs", h.ListRuns)
	grp.GET("/quarantine-logs", h.ListQuarantineLogs)
	grp.POST("/run", h.RunNow)
	return r, repo, svc
}

func setupIQDetectionTestRouter() (*gin.Engine, *handlerIQRepoStub) {
	r, repo, _ := setupIQDetectionTestRouterWithProber(nil)
	return r, repo
}

func TestIQDetectionHandler_ConfigOverviewRunsAndRunNow(t *testing.T) {
	router, _, svc := setupIQDetectionTestRouterWithProber(nil)

	// 1. GET /config
	rec := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodGet, "/api/v1/admin/iq-detection/config", nil)
	router.ServeHTTP(rec, req)
	require.Equal(t, http.StatusOK, rec.Code)

	// 2. POST /run without configured groups -> 400
	rec = httptest.NewRecorder()
	req = httptest.NewRequest(http.MethodPost, "/api/v1/admin/iq-detection/run", bytes.NewBufferString(`{}`))
	req.Header.Set("Content-Type", "application/json")
	router.ServeHTTP(rec, req)
	require.Equal(t, http.StatusBadRequest, rec.Code)

	// 3. PUT /config with unsupported composite or typesafe group -> 400
	for _, payload := range []string{
		`{"version":1,"enabled":false,"interval_minutes":720,"group_ids":[33],"model":"gpt-5.4","reasoning_effort":"medium","tests_per_group":1}`,
		`{"version":1,"enabled":false,"interval_minutes":720,"group_ids":[44],"model":"gpt-5.4","reasoning_effort":"medium","tests_per_group":1}`,
	} {
		rec = httptest.NewRecorder()
		req = httptest.NewRequest(http.MethodPut, "/api/v1/admin/iq-detection/config", bytes.NewBufferString(payload))
		req.Header.Set("Content-Type", "application/json")
		router.ServeHTTP(rec, req)
		require.Equal(t, http.StatusBadRequest, rec.Code)
	}

	// 3a. PUT /config with concrete non-openai group (gemini) and per-group model -> 200
	rec = httptest.NewRecorder()
	req = httptest.NewRequest(http.MethodPut, "/api/v1/admin/iq-detection/config", bytes.NewBufferString(`{
		"version": 1,
		"enabled": false,
		"interval_minutes": 720,
		"group_ids": [11, 22],
		"group_models": {"11": "gpt-5.4", "22": "gemini-3.5-flash"},
		"model": "gpt-5.4",
		"reasoning_effort": "medium",
		"tests_per_group": 1
	}`))
	req.Header.Set("Content-Type", "application/json")
	router.ServeHTTP(rec, req)
	require.Equal(t, http.StatusOK, rec.Code)
	require.Contains(t, rec.Body.String(), `"22":"gemini-3.5-flash"`)

	// Reset version expectation back to current (version is now 2)
	// 3b. PUT /config with unsupported interval_minutes -> 400
	rec = httptest.NewRecorder()
	req = httptest.NewRequest(http.MethodPut, "/api/v1/admin/iq-detection/config", bytes.NewBufferString(`{
		"version": 2,
		"enabled": true,
		"interval_minutes": 45,
		"group_ids": [11],
		"model": "gpt-5.4",
		"reasoning_effort": "medium",
		"tests_per_group": 1
	}`))
	req.Header.Set("Content-Type", "application/json")
	router.ServeHTTP(rec, req)
	require.Equal(t, http.StatusBadRequest, rec.Code)

	// 4. PUT /config with valid openai group and 30-minute interval -> 200
	rec = httptest.NewRecorder()
	req = httptest.NewRequest(http.MethodPut, "/api/v1/admin/iq-detection/config", bytes.NewBufferString(`{
		"version": 2,
		"enabled": true,
		"interval_minutes": 30,
		"group_ids": [11],
		"model": "gpt-5.4",
		"reasoning_effort": "medium",
		"tests_per_group": 1
	}`))
	req.Header.Set("Content-Type", "application/json")
	router.ServeHTTP(rec, req)
	require.Equal(t, http.StatusOK, rec.Code)
	require.Contains(t, rec.Body.String(), `"interval_minutes":30`)

	// 4b. PUT /config with 60-minute (1h) interval -> 200
	rec = httptest.NewRecorder()
	req = httptest.NewRequest(http.MethodPut, "/api/v1/admin/iq-detection/config", bytes.NewBufferString(`{
		"version": 3,
		"enabled": true,
		"interval_minutes": 60,
		"group_ids": [11],
		"model": "gpt-5.4",
		"reasoning_effort": "medium",
		"tests_per_group": 1
	}`))
	req.Header.Set("Content-Type", "application/json")
	router.ServeHTTP(rec, req)
	require.Equal(t, http.StatusOK, rec.Code)
	require.Contains(t, rec.Body.String(), `"interval_minutes":60`)

	// 4c. PUT /config legacy interval_hours fallback -> 200
	rec = httptest.NewRecorder()
	req = httptest.NewRequest(http.MethodPut, "/api/v1/admin/iq-detection/config", bytes.NewBufferString(`{
		"version": 4,
		"enabled": true,
		"interval_hours": 6,
		"group_ids": [11],
		"model": "gpt-5.4",
		"reasoning_effort": "medium",
		"tests_per_group": 1
	}`))
	req.Header.Set("Content-Type", "application/json")
	router.ServeHTTP(rec, req)
	require.Equal(t, http.StatusOK, rec.Code)
	require.Contains(t, rec.Body.String(), `"interval_minutes":360`)

	// 5. PUT /config with stale version -> 409
	rec = httptest.NewRecorder()
	req = httptest.NewRequest(http.MethodPut, "/api/v1/admin/iq-detection/config", bytes.NewBufferString(`{
		"version": 1,
		"enabled": false,
		"interval_minutes": 720,
		"group_ids": [11],
		"model": "gpt-5.4",
		"reasoning_effort": "medium",
		"tests_per_group": 1
	}`))
	req.Header.Set("Content-Type", "application/json")
	router.ServeHTTP(rec, req)
	require.Equal(t, http.StatusConflict, rec.Code)

	// 6. POST /run -> 200 immediately (async=true) and persists run in background
	rec = httptest.NewRecorder()
	req = httptest.NewRequest(http.MethodPost, "/api/v1/admin/iq-detection/run", bytes.NewBufferString(`{}`))
	req.Header.Set("Content-Type", "application/json")
	router.ServeHTTP(rec, req)
	require.Equal(t, http.StatusOK, rec.Code)

	var runResp struct {
		Data service.IQDetectionRunBatchResult `json:"data"`
	}
	require.NoError(t, json.Unmarshal(rec.Body.Bytes(), &runResp))
	require.True(t, runResp.Data.Async)
	require.Equal(t, 1, runResp.Data.ExecutedGroups)
	require.Empty(t, runResp.Data.Runs)

	waitCtx, waitCancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer waitCancel()
	require.NoError(t, svc.WaitBackground(waitCtx))

	// 7. GET /overview & GET /runs verify persisted normal run
	rec = httptest.NewRecorder()
	req = httptest.NewRequest(http.MethodGet, "/api/v1/admin/iq-detection/overview", nil)
	router.ServeHTTP(rec, req)
	require.Equal(t, http.StatusOK, rec.Code)
	require.Contains(t, rec.Body.String(), `"verdict":"normal"`)
	require.Contains(t, rec.Body.String(), `"quarantined_count":0`)

	rec = httptest.NewRecorder()
	req = httptest.NewRequest(http.MethodGet, "/api/v1/admin/iq-detection/runs?page=1&page_size=20&group_id=11&verdict=normal", nil)
	router.ServeHTTP(rec, req)
	require.Equal(t, http.StatusOK, rec.Code)
	require.Contains(t, rec.Body.String(), `"total":1`)

	// Invalid verdict query -> 400
	rec = httptest.NewRecorder()
	req = httptest.NewRequest(http.MethodGet, "/api/v1/admin/iq-detection/runs?verdict=unknown_status", nil)
	router.ServeHTTP(rec, req)
	require.Equal(t, http.StatusBadRequest, rec.Code)

	// Invalid benchmark_type query -> 400
	rec = httptest.NewRecorder()
	req = httptest.NewRequest(http.MethodGet, "/api/v1/admin/iq-detection/runs?benchmark_type=invalid_type", nil)
	router.ServeHTTP(rec, req)
	require.Equal(t, http.StatusBadRequest, rec.Code)

	// PUT /config with pelican_svg -> 200
	rec = httptest.NewRecorder()
	req = httptest.NewRequest(http.MethodPut, "/api/v1/admin/iq-detection/config", bytes.NewBufferString(`{
		"version": 5,
		"enabled": false,
		"interval_minutes": 720,
		"benchmark_type": "pelican_svg",
		"group_ids": [11],
		"model": "gpt-5.4",
		"reasoning_effort": "medium",
		"tests_per_group": 1
	}`))
	req.Header.Set("Content-Type", "application/json")
	router.ServeHTTP(rec, req)
	require.Equal(t, http.StatusOK, rec.Code)
	require.Contains(t, rec.Body.String(), `"benchmark_type":"pelican_svg"`)

	// PUT /config with invalid benchmark_type -> 400
	rec = httptest.NewRecorder()
	req = httptest.NewRequest(http.MethodPut, "/api/v1/admin/iq-detection/config", bytes.NewBufferString(`{
		"version": 6,
		"enabled": false,
		"interval_minutes": 720,
		"benchmark_type": "unknown",
		"group_ids": [11],
		"model": "gpt-5.4",
		"reasoning_effort": "medium",
		"tests_per_group": 1
	}`))
	req.Header.Set("Content-Type", "application/json")
	router.ServeHTTP(rec, req)
	require.Equal(t, http.StatusBadRequest, rec.Code)
}

func TestIQDetectionHandler_ServePelicanSandboxOverridesNonceCSP(t *testing.T) {
	gin.SetMode(gin.TestMode)
	h := NewIQDetectionHandler(nil)

	r := gin.New()
	r.Use(middleware.SecurityHeaders(config.CSPConfig{
		Enabled: true,
		Policy:  config.DefaultCSPPolicy,
	}, nil))
	r.GET("/api/v1/iq-detection-sandbox", h.ServePelicanSandbox)

	rec := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodGet, "/api/v1/iq-detection-sandbox", nil)
	r.ServeHTTP(rec, req)

	require.Equal(t, http.StatusOK, rec.Code)
	require.Contains(t, rec.Header().Get("Content-Type"), "text/html")
	require.Equal(t, "SAMEORIGIN", rec.Header().Get("X-Frame-Options"))
	require.Equal(t, "no-referrer", rec.Header().Get("Referrer-Policy"))
	require.Equal(t, "nosniff", rec.Header().Get("X-Content-Type-Options"))

	csp := rec.Header().Get("Content-Security-Policy")
	require.Contains(t, csp, "sandbox allow-scripts")
	require.NotContains(t, csp, "allow-same-origin")
	require.Contains(t, csp, "default-src 'none'")
	require.Contains(t, csp, "script-src 'unsafe-inline'")
	require.Contains(t, csp, "style-src 'unsafe-inline'")
	require.Contains(t, csp, "frame-ancestors 'self'")
	require.NotContains(t, csp, "'nonce-")

	body := rec.Body.String()
	require.Contains(t, body, "iq-pelican-sandbox-ready")
	require.Contains(t, body, "iq-pelican-sandbox-render")
	require.Contains(t, body, "window.self === window.top")
}

func TestIQDetectionHandler_UserVisibleConfigRoundTrip(t *testing.T) {
	router, repo := setupIQDetectionTestRouter()

	put := func(body string) *httptest.ResponseRecorder {
		rec := httptest.NewRecorder()
		req := httptest.NewRequest(http.MethodPut, "/api/v1/admin/iq-detection/config", bytes.NewBufferString(body))
		req.Header.Set("Content-Type", "application/json")
		router.ServeHTTP(rec, req)
		return rec
	}

	// 默认关闭，GET 返回 user_visible:false
	rec := httptest.NewRecorder()
	router.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/api/v1/admin/iq-detection/config", nil))
	require.Equal(t, http.StatusOK, rec.Code)
	require.Contains(t, rec.Body.String(), `"user_visible":false`)

	// 显式开启
	rec = put(`{"version": 1, "user_visible": true, "group_ids": [11]}`)
	require.Equal(t, http.StatusOK, rec.Code)
	require.Contains(t, rec.Body.String(), `"user_visible":true`)
	require.True(t, repo.cfg.UserVisible)

	// 省略 user_visible → 保持当前值（true）
	rec = put(`{"version": 2, "enabled": true, "group_ids": [11]}`)
	require.Equal(t, http.StatusOK, rec.Code)
	require.Contains(t, rec.Body.String(), `"user_visible":true`)
	require.True(t, repo.cfg.UserVisible)

	// 显式关闭
	rec = put(`{"version": 3, "user_visible": false, "group_ids": [11]}`)
	require.Equal(t, http.StatusOK, rec.Code)
	require.Contains(t, rec.Body.String(), `"user_visible":false`)
	require.False(t, repo.cfg.UserVisible)

	// 乐观锁语义不变：过期 version → 409，且不改变 user_visible
	rec = put(`{"version": 1, "user_visible": true, "group_ids": [11]}`)
	require.Equal(t, http.StatusConflict, rec.Code)
	require.False(t, repo.cfg.UserVisible)

	rec = httptest.NewRecorder()
	router.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/api/v1/admin/iq-detection/config", nil))
	require.Equal(t, http.StatusOK, rec.Code)
	require.Contains(t, rec.Body.String(), `"user_visible":false`)
}

func TestIQDetectionHandler_QuarantineConfigRoundTripAndCompat(t *testing.T) {
	router, repo := setupIQDetectionTestRouter()
	const path = "/api/v1/admin/iq-detection/config"
	config := func(payload map[string]any) map[string]any {
		t.Helper()
		var rec *httptest.ResponseRecorder
		if payload == nil {
			rec = httptest.NewRecorder()
			router.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, path, nil))
		} else {
			rec = doJSON(t, router, http.MethodPut, path, payload)
		}
		require.Equal(t, http.StatusOK, rec.Code, rec.Body.String())
		var result struct {
			Data map[string]any `json:"data"`
		}
		require.NoError(t, json.Unmarshal(rec.Body.Bytes(), &result))
		return result.Data
	}

	require.Subset(t, config(nil), map[string]any{
		"auto_quarantine_enabled": false, "quarantine_group_id": nil, "recovery_group_id": nil,
		"quarantine_duration_minutes": float64(180), "quarantine_min_available": float64(10),
	})
	updated := config(map[string]any{
		"version": 1, "group_ids": []int64{11}, "user_visible": true,
		"group_models": map[string]string{}, "group_benchmarks": map[string][]string{},
		"auto_quarantine_enabled": true, "quarantine_group_id": 55, "recovery_group_id": 11,
		"quarantine_duration_minutes": 45, "quarantine_min_available": 0,
	})
	want := map[string]any{
		"auto_quarantine_enabled": true, "quarantine_group_id": float64(55), "recovery_group_id": float64(11),
		"quarantine_duration_minutes": float64(45), "quarantine_min_available": float64(0),
	}
	require.Subset(t, updated, want)
	require.Subset(t, config(nil), want)

	// 旧客户端只更新巡检设置，保留新字段及显式设置的 0 保底。
	legacy := config(map[string]any{"version": 2, "enabled": true, "interval_hours": 6, "group_ids": []int64{11}})
	require.Subset(t, legacy, want)
	require.Equal(t, float64(360), legacy["interval_minutes"])
	stale := doJSON(t, router, http.MethodPut, path, map[string]any{"version": 2, "group_ids": []int64{55}})
	require.Equal(t, http.StatusConflict, stale.Code)
	require.True(t, repo.cfg.AutoQuarantineEnabled)

	// 单独清空恢复组，其余字段按请求是否出现分别合并。
	want["recovery_group_id"] = nil
	want["quarantine_min_available"] = float64(7)
	require.Subset(t, config(map[string]any{
		"version": 3, "group_ids": []int64{11}, "recovery_group_id": nil, "quarantine_min_available": 7,
	}), want)
	want["auto_quarantine_enabled"] = false
	want["quarantine_group_id"] = nil
	want["quarantine_min_available"] = float64(0)
	require.Subset(t, config(map[string]any{
		"version": 4, "auto_quarantine_enabled": false, "quarantine_group_id": nil, "quarantine_min_available": 0,
	}), want)
	require.Subset(t, config(nil), want)
}

func TestIQDetectionHandler_QuarantineConfigInvalid(t *testing.T) {
	router, repo := setupIQDetectionTestRouter()
	const path = "/api/v1/admin/iq-detection/config"
	for _, payload := range []map[string]any{
		{"auto_quarantine_enabled": true},
		{"auto_quarantine_enabled": nil},
		{"quarantine_group_id": 0},
		{"quarantine_group_id": "55"},
		{"quarantine_group_id": 55, "group_ids": []int64{55}},
		{"quarantine_group_id": 55, "recovery_group_id": 0},
		{"quarantine_group_id": 55, "recovery_group_id": 55},
		{"quarantine_group_id": 55, "recovery_group_id": 22},
		{"quarantine_group_id": 11, "recovery_group_id": 55},
		{"quarantine_duration_minutes": nil},
		{"quarantine_duration_minutes": 0, "quarantine_min_available": 0},
		{"quarantine_duration_minutes": 14},
		{"quarantine_duration_minutes": 1441},
		{"quarantine_min_available": nil},
		{"quarantine_min_available": -1},
		{"quarantine_min_available": 1001},
	} {
		payload["version"] = 1
		rec := doJSON(t, router, http.MethodPut, path, payload)
		require.Equal(t, http.StatusBadRequest, rec.Code, "payload=%v", payload)
		require.Equal(t, int64(1), repo.cfg.Version)
	}
}

func TestIQDetectionHandler_ListQuarantineLogs(t *testing.T) {
	router, repo := setupIQDetectionTestRouter()
	get := func(query string, status int) json.RawMessage {
		t.Helper()
		rec := httptest.NewRecorder()
		req := httptest.NewRequest(http.MethodGet, "/api/v1/admin/iq-detection/quarantine-logs"+query, nil)
		router.ServeHTTP(rec, req)
		require.Equal(t, status, rec.Code, rec.Body.String())
		var result struct {
			Data json.RawMessage `json:"data"`
		}
		require.NoError(t, json.Unmarshal(rec.Body.Bytes(), &result))
		return result.Data
	}
	empty := get("", http.StatusOK)
	require.JSONEq(t, `{"items":[],"total":0,"page":1,"page_size":20,"pages":1}`, string(empty))
	require.Equal(t, service.IQDetectionQuarantineFilter{Page: 1, PageSize: 20}, repo.quarantineFilter)

	now := time.Date(2026, 12, 16, 9, 0, 0, 0, time.UTC)
	due := now.Add(3 * time.Hour)
	repo.quarantineLogs = []service.IQDetectionQuarantineLog{{
		ID: 7, AccountID: 42, AccountName: "sample", Platform: service.PlatformOpenAI,
		BenchmarkType: service.IQBenchmarkCandyLogic, TriggerReason: "overload_503", ReasonDetail: "503",
		OriginalGroupIDs: []int64{11}, OriginalGroupNames: []string{"codex-group"},
		QuarantineGroupID: 55, QuarantineGroupName: "quarantine",
		RestoredGroupIDs: []int64{}, RestoredGroupNames: []string{},
		Status: "quarantined", QuarantinedAt: now, RecoverAfter: &due, CreatedAt: now,
	}}
	repo.quarantineTotal = 101
	logs := get("?page=2&page_size=200&status=%20quarantined%20&trigger_reason=overload_503", http.StatusOK)
	require.Equal(t, service.IQDetectionQuarantineFilter{
		Page: 2, PageSize: 100, Status: "quarantined", TriggerReason: "overload_503",
	}, repo.quarantineFilter)
	require.JSONEq(t, `{
		"items": [{
			"id":7, "account_id":42, "account_name":"sample", "platform":"openai",
			"run_id":null, "benchmark_type":"candy_logic", "trigger_reason":"overload_503", "reason_detail":"503",
			"original_group_ids":[11], "original_group_names":["codex-group"],
			"quarantine_group_id":55, "quarantine_group_name":"quarantine",
			"restored_group_ids":[], "restored_group_names":[], "status":"quarantined",
			"quarantined_at":"2026-12-16T09:00:00Z", "recover_after":"2026-12-16T12:00:00Z",
			"recovered_at":null, "created_at":"2026-12-16T09:00:00Z"
		}],
		"total":101, "page":2, "page_size":100, "pages":2
	}`, string(logs))

	get("?status=unknown", http.StatusBadRequest)
	get("?trigger_reason=unknown", http.StatusBadRequest)
	repo.quarantineErr = errors.New("database unavailable")
	get("?status=recovered&trigger_reason=manual_quarantine", http.StatusInternalServerError)
}

func TestIQDetectionHandler_PerGroupBenchmarksRoundTripAndCompat(t *testing.T) {
	router, repo := setupIQDetectionTestRouter()

	put := func(body string) *httptest.ResponseRecorder {
		rec := httptest.NewRecorder()
		req := httptest.NewRequest(http.MethodPut, "/api/v1/admin/iq-detection/config", bytes.NewBufferString(body))
		req.Header.Set("Content-Type", "application/json")
		router.ServeHTTP(rec, req)
		return rec
	}

	// 1. 按分组分别配置题型
	rec := put(`{
		"version": 1,
		"enabled": false,
		"interval_minutes": 720,
		"group_ids": [11, 22],
		"group_benchmarks": {"11": ["candy_logic"], "22": ["pelican_svg"]},
		"model": "gpt-5.4",
		"reasoning_effort": "medium",
		"tests_per_group": 1
	}`)
	require.Equal(t, http.StatusOK, rec.Code)
	require.Equal(t, map[int64][]string{
		11: {service.IQBenchmarkCandyLogic},
		22: {service.IQBenchmarkPelicanSVG},
	}, repo.cfg.GroupBenchmarks)
	require.Equal(t, []string{service.IQBenchmarkCandyLogic, service.IQBenchmarkPelicanSVG}, repo.cfg.BenchmarkTypes)

	// 2. 空数组或非法题型 -> 400
	rec = put(`{"version": 2, "group_ids": [11], "group_benchmarks": {"11": []}}`)
	require.Equal(t, http.StatusBadRequest, rec.Code)
	rec = put(`{"version": 2, "group_ids": [11], "group_benchmarks": {"11": ["unknown"]}}`)
	require.Equal(t, http.StatusBadRequest, rec.Code)

	// 3. 旧客户端未携带 group_benchmarks 且未改全局题型 -> 保留既有分组题型
	rec = put(`{"version": 2, "enabled": true, "interval_minutes": 360, "group_ids": [11, 22]}`)
	require.Equal(t, http.StatusOK, rec.Code)
	require.Equal(t, map[int64][]string{
		11: {service.IQBenchmarkCandyLogic},
		22: {service.IQBenchmarkPelicanSVG},
	}, repo.cfg.GroupBenchmarks)

	// 4. 旧客户端未携带 group_benchmarks 但显式修改全局 benchmark_type -> 按新全局题型覆写
	rec = put(`{"version": 3, "enabled": true, "interval_minutes": 360, "benchmark_type": "pelican_svg", "group_ids": [11, 22]}`)
	require.Equal(t, http.StatusOK, rec.Code)
	require.Equal(t, map[int64][]string{
		11: {service.IQBenchmarkPelicanSVG},
		22: {service.IQBenchmarkPelicanSVG},
	}, repo.cfg.GroupBenchmarks)
}

func TestIQDetectionHandler_RunNowReturnsImmediatelyWhileProbeBlocks(t *testing.T) {
	release := make(chan struct{})
	prober := &handlerIQProberStub{
		fn: func(ctx context.Context, _ *service.Account, model string, _ string, _ string) (*service.IQDetectionProbeResult, error) {
			select {
			case <-release:
			case <-ctx.Done():
				return nil, ctx.Err()
			}
			return &service.IQDetectionProbeResult{
				Protocol:      "codex_oauth_responses",
				ResponseModel: model,
				AnswerText:    "21",
			}, nil
		},
	}

	router, _, svc := setupIQDetectionTestRouterWithProber(prober)

	// Configure group 11 with candy_logic
	rec := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodPut, "/api/v1/admin/iq-detection/config", bytes.NewBufferString(`{
		"version": 1,
		"group_ids": [11],
		"group_benchmarks": {"11": ["candy_logic"]}
	}`))
	req.Header.Set("Content-Type", "application/json")
	router.ServeHTTP(rec, req)
	require.Equal(t, http.StatusOK, rec.Code)

	// POST /run returns immediately without waiting for release (eliminates Cloudflare 524)
	rec = httptest.NewRecorder()
	req = httptest.NewRequest(http.MethodPost, "/api/v1/admin/iq-detection/run", bytes.NewBufferString(`{}`))
	req.Header.Set("Content-Type", "application/json")
	router.ServeHTTP(rec, req)
	require.Equal(t, http.StatusOK, rec.Code)

	var firstRun struct {
		Data service.IQDetectionRunBatchResult `json:"data"`
	}
	require.NoError(t, json.Unmarshal(rec.Body.Bytes(), &firstRun))
	require.True(t, firstRun.Data.Async)
	require.Equal(t, 1, firstRun.Data.ExecutedGroups)
	require.Empty(t, firstRun.Data.SkippedInFlightGroups)

	// Immediately calling GET /overview sees in_flight=true and in_flight_benchmarks=["candy_logic"]
	rec = httptest.NewRecorder()
	router.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/api/v1/admin/iq-detection/overview", nil))
	require.Equal(t, http.StatusOK, rec.Code)
	var ov struct {
		Data service.IQDetectionOverview `json:"data"`
	}
	require.NoError(t, json.Unmarshal(rec.Body.Bytes(), &ov))
	require.Len(t, ov.Data.Groups, 1)
	require.True(t, ov.Data.Groups[0].InFlight)
	require.Equal(t, []string{service.IQBenchmarkCandyLogic}, ov.Data.Groups[0].InFlightBenchmarks)

	// Duplicate POST /run for candy_logic skips in-flight group 11 immediately
	rec = httptest.NewRecorder()
	req = httptest.NewRequest(http.MethodPost, "/api/v1/admin/iq-detection/run", bytes.NewBufferString(`{}`))
	req.Header.Set("Content-Type", "application/json")
	router.ServeHTTP(rec, req)
	require.Equal(t, http.StatusOK, rec.Code)
	var dupRun struct {
		Data service.IQDetectionRunBatchResult `json:"data"`
	}
	require.NoError(t, json.Unmarshal(rec.Body.Bytes(), &dupRun))
	require.True(t, dupRun.Data.Async)
	require.Equal(t, 0, dupRun.Data.ExecutedGroups)
	require.Equal(t, []int64{11}, dupRun.Data.SkippedInFlightGroups)

	// Parallel POST /run overriding benchmark_type=pelican_svg claims pelican_svg alongside candy_logic
	rec = httptest.NewRecorder()
	req = httptest.NewRequest(http.MethodPost, "/api/v1/admin/iq-detection/run", bytes.NewBufferString(`{"benchmark_type":"pelican_svg"}`))
	req.Header.Set("Content-Type", "application/json")
	router.ServeHTTP(rec, req)
	require.Equal(t, http.StatusOK, rec.Code)
	var pelicanRun struct {
		Data service.IQDetectionRunBatchResult `json:"data"`
	}
	require.NoError(t, json.Unmarshal(rec.Body.Bytes(), &pelicanRun))
	require.Equal(t, 1, pelicanRun.Data.ExecutedGroups)

	rec = httptest.NewRecorder()
	router.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/api/v1/admin/iq-detection/overview", nil))
	require.NoError(t, json.Unmarshal(rec.Body.Bytes(), &ov))
	require.Equal(t, []string{service.IQBenchmarkCandyLogic, service.IQBenchmarkPelicanSVG}, ov.Data.Groups[0].InFlightBenchmarks)

	// Release blocked probes and wait for background completion
	close(release)
	waitCtx, waitCancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer waitCancel()
	require.NoError(t, svc.WaitBackground(waitCtx))

	// Overview clears in_flight and both runs are persisted
	rec = httptest.NewRecorder()
	router.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/api/v1/admin/iq-detection/overview", nil))
	var finalOv struct {
		Data service.IQDetectionOverview `json:"data"`
	}
	require.NoError(t, json.Unmarshal(rec.Body.Bytes(), &finalOv))
	require.False(t, finalOv.Data.Groups[0].InFlight)
	require.Empty(t, finalOv.Data.Groups[0].InFlightBenchmarks)
	require.NotNil(t, finalOv.Data.Groups[0].LatestRunsByBenchmark[service.IQBenchmarkCandyLogic])
	require.NotNil(t, finalOv.Data.Groups[0].LatestRunsByBenchmark[service.IQBenchmarkPelicanSVG])
}

func TestIQDetectionHandlerFingerprintConfigAndAccounts(t *testing.T) {
	router, repo, svc := setupIQDetectionTestRouterWithProber(nil)
	h := NewIQDetectionHandler(svc)
	const base = "/api/v1/admin/iq-detection"
	router.GET(base+"/groups/:group_id/accounts", h.ListGroupAccounts)
	router.POST(base+"/quarantine-logs/:id/recheck", h.RecheckQuarantineLog)
	router.POST(base+"/quarantine-logs/:id/recover", h.RecoverQuarantineLog)
	request := func(method, path, payload string, want int) []byte {
		rec := httptest.NewRecorder()
		req := httptest.NewRequest(method, base+path, bytes.NewBufferString(payload))
		req.Header.Set("Content-Type", "application/json")
		router.ServeHTTP(rec, req)
		require.Equal(t, want, rec.Code, rec.Body.String())
		return rec.Body.Bytes()
	}
	request("PUT", "/config", `{"version":1,"group_ids":[11],"interval_minutes":15,"benchmark_types":["dubias_fingerprint"],
 "group_intervals":{"11":0},"group_fingerprint_modes":{"11":"group_sample"},"group_user_visible":{"11":false},
 "auto_quarantine_enabled":true,"group_quarantine_groups":{"11":55},"fingerprint_confidence_threshold":0,
 "quarantine_keep_schedulable":true,"quarantine_recheck_enabled":true,"quarantine_recheck_required_passes":3}`, 200)
	request("PUT", "/config", `{"version":2,"group_ids":[11],"interval_minutes":5}`, 200)
	require.Equal(t, map[int64]int{11: 0}, repo.cfg.GroupIntervals)
	require.Equal(t, "group_sample", repo.cfg.GroupFingerprintModes[11])
	require.Equal(t, map[int64]bool{11: false}, repo.cfg.GroupUserVisible)
	require.EqualValues(t, 55, repo.cfg.GroupQuarantineGroups[11])
	require.Zero(t, repo.cfg.FingerprintConfidenceThreshold)
	require.True(t, repo.cfg.QuarantineKeepSchedulable)
	require.True(t, repo.cfg.QuarantineRecheckEnabled)
	require.Equal(t, 3, repo.cfg.QuarantineRecheckRequiredPasses)
	for _, field := range []string{`"group_quarantine_groups":{"11":22}`, `"group_quarantine_groups":{"11":11}`, `"group_intervals":{"11":7}`, `"fingerprint_fail_streak":0`, `"quarantine_recheck_required_passes":11`, `"fingerprint_confidence_threshold":101`} {
		request("PUT", "/config", `{"version":3,"group_ids":[11],`+field+"}", 400)
	}
	request("POST", "/quarantine-logs/0/recheck", "", 400)
	request("POST", "/quarantine-logs/bad/recover", "", 400)
	data := request("GET", "/groups/11/accounts", "", 200)
	var result struct{ Data []map[string]any }
	require.NoError(t, json.Unmarshal(data, &result))
	require.Len(t, result.Data, 1)
	require.Equal(t, map[string]any{"id": float64(1), "name": "codex-acc", "priority": float64(0), "type": service.AccountTypeOAuth}, result.Data[0])
}

func TestIQDetectionHandlerGroupModelsAndMultiModelRun(t *testing.T) {
	router, repo, svc := setupIQDetectionTestRouterWithProber(nil)
	repo.cfg.GroupIDs = []int64{11}
	h := NewIQDetectionHandler(svc)
	const base = "/api/v1/admin/iq-detection"
	router.GET(base+"/groups/:group_id/models", h.ListGroupModels)

	rec := httptest.NewRecorder()
	router.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, base+"/groups/not-an-id/models", nil))
	require.Equal(t, http.StatusBadRequest, rec.Code)

	rec = httptest.NewRecorder()
	router.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, base+"/groups/11/models", nil))
	require.Equal(t, http.StatusOK, rec.Code)
	var modelsResp struct {
		Data struct {
			DefaultModel string   `json:"default_model"`
			Models       []string `json:"models"`
		} `json:"data"`
	}
	require.NoError(t, json.Unmarshal(rec.Body.Bytes(), &modelsResp))
	require.Equal(t, service.DefaultIQDetectionModelForPlatform(service.PlatformOpenAI), modelsResp.Data.DefaultModel)
	require.NotNil(t, modelsResp.Data.Models)

	rec = httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodPost, base+"/run", bytes.NewBufferString(`{"group_ids":[11],"models":["gpt-5.4","gpt-5.5"]}`))
	req.Header.Set("Content-Type", "application/json")
	router.ServeHTTP(rec, req)
	require.Equal(t, http.StatusOK, rec.Code)
	var runResp struct {
		Data service.IQDetectionRunBatchResult `json:"data"`
	}
	require.NoError(t, json.Unmarshal(rec.Body.Bytes(), &runResp))
	require.True(t, runResp.Data.Async)
	require.Equal(t, 1, runResp.Data.ExecutedGroups)
	require.Empty(t, runResp.Data.Runs)
	waitCtx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	require.NoError(t, svc.WaitBackground(waitCtx))

	rec = httptest.NewRecorder()
	tooMany := make([]string, 21)
	for i := range tooMany {
		tooMany[i] = "model-" + strconv.Itoa(i)
	}
	payload, err := json.Marshal(service.IQDetectionRunNowInput{GroupIDs: []int64{11}, Models: tooMany})
	require.NoError(t, err)
	req = httptest.NewRequest(http.MethodPost, base+"/run", bytes.NewReader(payload))
	req.Header.Set("Content-Type", "application/json")
	router.ServeHTTP(rec, req)
	require.Equal(t, http.StatusBadRequest, rec.Code)
}

func TestIQDetectionHandler_BenchmarkSettingsRoundTripAndOmission(t *testing.T) {
	router, repo := setupIQDetectionTestRouter()
	const path = "/api/v1/admin/iq-detection/config"
	put := func(payload map[string]any) (int, map[string]any) {
		t.Helper()
		rec := doJSON(t, router, http.MethodPut, path, payload)
		var result struct {
			Data map[string]any `json:"data"`
		}
		_ = json.Unmarshal(rec.Body.Bytes(), &result)
		return rec.Code, result.Data
	}
	setting := func(data map[string]any, gid, bt string) map[string]any {
		t.Helper()
		settings, ok := data["group_benchmark_settings"].(map[string]any)
		require.True(t, ok)
		group, ok := settings[gid].(map[string]any)
		require.True(t, ok, gid)
		s, ok := group[bt].(map[string]any)
		require.True(t, ok, bt)
		return s
	}

	code, data := put(map[string]any{
		"version": 1, "group_ids": []int64{11, 22},
		"group_benchmark_settings": map[string]any{
			"11": map[string]any{
				"candy_logic":        map[string]any{"enabled": true, "models": []string{"gpt-a", "gpt-b"}, "interval_minutes": 30, "tests_per_group": 2},
				"dubias_fingerprint": map[string]any{"enabled": true, "models": []string{"gpt-a"}, "interval_minutes": 15, "run_mode": "group_sample"},
			},
			"22": map[string]any{"pelican_svg": map[string]any{"enabled": true, "models": []string{}, "interval_minutes": 0}},
		},
		"benchmark_efforts":      map[string]string{"candy_logic": "high"},
		"fingerprint_pass_ratio": 70,
	})
	require.Equal(t, http.StatusOK, code, data)
	require.Equal(t, []any{"gpt-a", "gpt-b"}, setting(data, "11", "candy_logic")["models"])
	require.Equal(t, float64(2), setting(data, "11", "candy_logic")["tests_per_group"])
	require.Equal(t, false, setting(data, "11", "pelican_svg")["enabled"])
	require.NotContains(t, setting(data, "11", "pelican_svg"), "tests_per_group")
	require.Equal(t, "group_sample", setting(data, "11", "dubias_fingerprint")["run_mode"])
	require.Equal(t, true, setting(data, "22", "pelican_svg")["enabled"])
	require.Equal(t, map[string]any{"11": []any{"candy_logic", "dubias_fingerprint"}, "22": []any{"pelican_svg"}}, data["group_benchmarks"])
	require.Equal(t, map[string]any{"11": float64(15), "22": float64(0)}, data["group_intervals"])
	groupModels, ok := data["group_models"].(map[string]any)
	require.True(t, ok)
	require.Equal(t, "gpt-a", groupModels["11"])
	require.Equal(t, map[string]any{"candy_logic": "high", "pelican_svg": "medium", "dubias_fingerprint": "medium"}, data["benchmark_efforts"])
	require.Equal(t, float64(70), data["fingerprint_pass_ratio"])
	require.Equal(t, map[string]any{}, data["group_benchmark_last_scheduled_at"])

	// 旧客户端省略新字段：保留多模型设置、题型强度与整组通过率。
	code, data = put(map[string]any{"version": 2, "enabled": true, "group_ids": []int64{11, 22}})
	require.Equal(t, http.StatusOK, code, data)
	require.Equal(t, []any{"gpt-a", "gpt-b"}, setting(data, "11", "candy_logic")["models"])
	require.Equal(t, float64(30), setting(data, "11", "candy_logic")["interval_minutes"])
	benchmarkEfforts, ok := data["benchmark_efforts"].(map[string]any)
	require.True(t, ok)
	require.Equal(t, "high", benchmarkEfforts["candy_logic"])
	require.Equal(t, float64(70), data["fingerprint_pass_ratio"])
	require.Equal(t, 70, repo.cfg.FingerprintPassRatio)

	for _, payload := range []map[string]any{
		{"version": 3, "group_ids": []int64{11}, "group_benchmark_settings": map[string]any{"11": map[string]any{
			"candy_logic": map[string]any{"enabled": false}, "pelican_svg": map[string]any{"enabled": false}, "dubias_fingerprint": map[string]any{"enabled": false},
		}}},
		{"version": 3, "group_ids": []int64{11}, "group_benchmark_settings": map[string]any{"11": map[string]any{"candy_logic": map[string]any{"enabled": true, "interval_minutes": 7}}}},
		{"version": 3, "group_ids": []int64{11}, "fingerprint_pass_ratio": 101},
		{"version": 3, "group_ids": []int64{11}, "fingerprint_pass_ratio": nil},
		{"version": 3, "group_ids": []int64{11}, "benchmark_efforts": map[string]string{"candy_logic": "ultra"}},
	} {
		code, _ := put(payload)
		require.Equal(t, http.StatusBadRequest, code, payload)
	}

	rec := httptest.NewRecorder()
	router.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/api/v1/admin/iq-detection/runs?benchmark_type=dubias_fingerprint&model=%20gpt-a%20", nil))
	require.Equal(t, http.StatusOK, rec.Code)
	require.Equal(t, "gpt-a", repo.lastRunFilter.Model)
	require.Equal(t, "dubias_fingerprint", repo.lastRunFilter.BenchmarkType)

	rec = httptest.NewRecorder()
	router.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/api/v1/admin/iq-detection/overview", nil))
	require.Equal(t, http.StatusOK, rec.Code)
	var overview struct {
		Data struct {
			Groups []map[string]any `json:"groups"`
		} `json:"data"`
	}
	require.NoError(t, json.Unmarshal(rec.Body.Bytes(), &overview))
	require.NotEmpty(t, overview.Data.Groups)
	require.Contains(t, overview.Data.Groups[0], "latest_runs_by_benchmark_model")
}
