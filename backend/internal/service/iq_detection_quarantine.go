package service

import (
	"context"
	"fmt"
	"strings"
	"time"

	"github.com/Wei-Shaw/sub2api/internal/pkg/logger"
)

const (
	IQQuarantineCandyFailed = "candy_failed"
	IQQuarantineOverload    = "overload_503"
	IQQuarantineManual      = "manual_quarantine"

	IQQuarantined         = "quarantined"
	IQRecovered           = "recovered"
	IQSkippedLowCapacity  = "skipped_low_capacity"
	IQQuarantineCancelled = "cancelled"
)

// IQDetectionQuarantineLog 仅在管理端返回。分组名取自操作时的快照。
type IQDetectionQuarantineLog struct {
	ID                  int64      `json:"id"`
	AccountID           int64      `json:"account_id"`
	AccountName         string     `json:"account_name"`
	Platform            string     `json:"platform"`
	RunID               *int64     `json:"run_id"`
	BenchmarkType       string     `json:"benchmark_type"`
	TriggerReason       string     `json:"trigger_reason"`
	ReasonDetail        string     `json:"reason_detail"`
	OriginalGroupIDs    []int64    `json:"original_group_ids"`
	OriginalGroupNames  []string   `json:"original_group_names"`
	QuarantineGroupID   int64      `json:"quarantine_group_id"`
	QuarantineGroupName string     `json:"quarantine_group_name"`
	RestoredGroupIDs    []int64    `json:"restored_group_ids"`
	RestoredGroupNames  []string   `json:"restored_group_names"`
	Status              string     `json:"status"`
	QuarantinedAt       time.Time  `json:"quarantined_at"`
	RecoverAfter        *time.Time `json:"recover_after"`
	RecoveredAt         *time.Time `json:"recovered_at"`
	CreatedAt           time.Time  `json:"created_at"`
}

type IQDetectionQuarantineFilter struct {
	Status        string
	TriggerReason string
	Page          int
	PageSize      int
}

type IQDetectionQuarantineInput struct {
	AccountID            int64
	GroupID              int64
	Platform             string
	BenchmarkType        string
	TriggerReason        string
	ReasonDetail         string
	ConfigVersion        int64
	SchedulingThresholds map[string]int
}

type IQDetectionQuarantineRepository interface {
	QuarantineIQAccount(ctx context.Context, input IQDetectionQuarantineInput) (logID int64, moved bool, err error)
	ListIQRecoveryCandidates(ctx context.Context) ([]int64, error)
	RecoverIQAccount(ctx context.Context, accountID int64, validate func(*Account) error) (moved bool, err error)
	CountQuarantinedAccounts(ctx context.Context) (int64, error)
	ListQuarantineLogs(ctx context.Context, filter IQDetectionQuarantineFilter) ([]IQDetectionQuarantineLog, int64, error)
}

// IQDetectionAccountAvailable 抽检和移组保底共用账号级调度及分组准入条件。
// 抽检另行检查指定模型，分组保底覆盖整个可用池。
func IQDetectionAccountAvailable(ctx context.Context, account *Account, group *Group, thresholds map[string]int) bool {
	if !account.IsSchedulable() || (group.RequireOAuthOnly && strings.EqualFold(account.Type, AccountTypeAPIKey)) ||
		(group.RequirePrivacySet && !account.IsPrivacySet()) {
		return false
	}
	if paused, _ := evaluateOpenAIQuotaAutoPause(ctx, account); paused {
		return false
	}
	if EvaluateAccountSchedulingThreshold(account, thresholds, time.Now()).ShouldPause {
		return false
	}
	paused, _ := shouldAutoPauseGrokAccountByQuota(account)
	return !paused
}

// IQDetectionParentAvailable 使用调度器的凭据健康规则。母账号的独立额度不影响影子。
func IQDetectionParentAvailable(account, parent *Account) bool {
	return parentHealthyForShadow(account, func(int64) *Account { return parent })
}

func (s *IQDetectionService) ListQuarantineLogs(ctx context.Context, filter IQDetectionQuarantineFilter) ([]IQDetectionQuarantineLog, int64, error) {
	if filter.Page < 1 {
		filter.Page = 1
	}
	if filter.PageSize < 1 {
		filter.PageSize = 20
	}
	filter.PageSize = min(filter.PageSize, 100)
	filter.Status = strings.ToLower(strings.TrimSpace(filter.Status))
	filter.TriggerReason = strings.ToLower(strings.TrimSpace(filter.TriggerReason))
	switch filter.Status {
	case "", IQQuarantined, IQRecovered, IQSkippedLowCapacity, IQQuarantineCancelled:
	default:
		return nil, 0, fmt.Errorf("%w: invalid status filter %q", ErrIQDetectionInvalidConfig, filter.Status)
	}
	switch filter.TriggerReason {
	case "", IQQuarantineCandyFailed, IQQuarantineOverload, IQQuarantineManual:
	default:
		return nil, 0, fmt.Errorf("%w: invalid trigger_reason filter %q", ErrIQDetectionInvalidConfig, filter.TriggerReason)
	}
	items, total, err := s.repo.ListQuarantineLogs(ctx, filter)
	if err != nil {
		return nil, 0, err
	}
	if items == nil {
		items = []IQDetectionQuarantineLog{}
	}
	return items, total, nil
}

func (s *IQDetectionService) quarantineIQSample(ctx context.Context, cfg *IQDetectionConfig, run *IQDetectionRun, sample IQDetectionSample, probeErr error) bool {
	if !cfg.AutoQuarantineEnabled || cfg.QuarantineGroupID == nil || run.GroupID == *cfg.QuarantineGroupID || s.isShuttingDown() {
		return false
	}
	input := IQDetectionQuarantineInput{
		AccountID: sample.AccountID, GroupID: run.GroupID, Platform: run.Platform,
		BenchmarkType: run.BenchmarkType, ConfigVersion: cfg.Version,
	}
	switch {
	case probeErr != nil && isIQProbeOverload(probeErr):
		input.TriggerReason = IQQuarantineOverload
		input.ReasonDetail = sample.ErrorMessage
	case run.BenchmarkType == IQBenchmarkCandyLogic && sample.Graded && !sample.OK:
		input.TriggerReason = IQQuarantineCandyFailed
		input.ReasonDetail = sample.AnswerText
	default:
		return false
	}

	input.ReasonDetail = truncateRunes(input.ReasonDetail, IQDetectionMaxAnswerPreviewRune)
	input.SchedulingThresholds = s.settings.GetAccountSchedulingThresholds(ctx)
	ctx = withOpenAIQuotaAutoPauseSettings(ctx, s.settings.GetOpenAIQuotaAutoPauseSettings(ctx))
	writeCtx, cancel := context.WithTimeout(ctx, 10*time.Second)
	defer cancel()
	logID, moved, err := s.repo.QuarantineIQAccount(writeCtx, input)
	if err != nil {
		logger.LegacyPrintf("service.iq_detection", "quarantine account=%d group=%d: %v", sample.AccountID, run.GroupID, err)
		return false
	}
	if logID != 0 {
		run.QuarantineLogIDs = append(run.QuarantineLogIDs, logID)
	}
	if moved {
		s.syncIQAccountSnapshot(writeCtx, sample.AccountID)
	}
	return moved
}

// 移组及停调已在同一个事务内写入 outbox。提交后同步单账号缓存，让粘性会话及时感知变更。
func (s *IQDetectionService) syncIQAccountSnapshot(ctx context.Context, accountID int64) {
	if repo, ok := s.accountRepo.(interface {
		ScopedAdminCommitted(context.Context, int64, bool)
	}); ok {
		repo.ScopedAdminCommitted(ctx, accountID, false)
	}
}

func (s *IQDetectionService) recoverIQAccounts(ctx context.Context) {
	ids, err := s.repo.ListIQRecoveryCandidates(ctx)
	if err != nil {
		logger.LegacyPrintf("service.iq_detection", "list quarantine recovery candidates: %v", err)
		return
	}
	for _, id := range ids {
		if ctx.Err() != nil {
			return
		}
		accountCtx, cancel := context.WithTimeout(ctx, 5*time.Second)
		moved, err := s.repo.RecoverIQAccount(accountCtx, id, func(account *Account) error {
			return validateOllamaCloudAccountModelPricingGate(s.pricing, account)
		})
		if err != nil {
			logger.LegacyPrintf("service.iq_detection", "recover quarantined account=%d: %v", id, err)
		} else if moved {
			s.syncIQAccountSnapshot(accountCtx, id)
		}
		cancel()
	}
}
