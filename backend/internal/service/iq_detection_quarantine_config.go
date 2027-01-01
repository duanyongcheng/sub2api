package service

import (
	"context"
	"fmt"
)

const (
	IQDetectionDefaultQuarantineDurationMinutes = 180
	IQDetectionDefaultQuarantineMinAvailable    = 10
)

func normalizeIQQuarantineConfig(cfg *IQDetectionConfig) error {
	// 旧 Go 调用方没有隔离字段。完整配置中的 0 保底表示不限制。
	if cfg.QuarantineDurationMinutes == 0 && cfg.QuarantineMinAvailable == 0 &&
		!cfg.AutoQuarantineEnabled && cfg.QuarantineGroupID == nil && cfg.RecoveryGroupID == nil {
		cfg.QuarantineDurationMinutes = IQDetectionDefaultQuarantineDurationMinutes
		cfg.QuarantineMinAvailable = IQDetectionDefaultQuarantineMinAvailable
	}
	if cfg.QuarantineDurationMinutes < 15 || cfg.QuarantineDurationMinutes > 1440 {
		return fmt.Errorf("%w: quarantine_duration_minutes must be between 15 and 1440", ErrIQDetectionInvalidConfig)
	}
	if cfg.QuarantineMinAvailable < 0 || cfg.QuarantineMinAvailable > 1000 {
		return fmt.Errorf("%w: quarantine_min_available must be between 0 and 1000", ErrIQDetectionInvalidConfig)
	}
	if cfg.QuarantineGroupID == nil {
		if len(cfg.GroupQuarantineGroups) > 0 {
			if cfg.AutoQuarantineEnabled {
				for _, id := range cfg.GroupIDs {
					if cfg.GroupQuarantineGroups[id] <= 0 {
						return fmt.Errorf("%w: missing quarantine target for group %d", ErrIQDetectionInvalidConfig, id)
					}
				}
			}
			return nil
		}
		if cfg.AutoQuarantineEnabled || cfg.RecoveryGroupID != nil {
			return fmt.Errorf("%w: quarantine_group_id is required when automatic quarantine or a recovery group is configured", ErrIQDetectionInvalidConfig)
		}
		return nil
	}
	if *cfg.QuarantineGroupID <= 0 {
		return fmt.Errorf("%w: quarantine_group_id must be positive", ErrIQDetectionInvalidConfig)
	}
	if containsInt64(cfg.GroupIDs, *cfg.QuarantineGroupID) {
		return fmt.Errorf("%w: quarantine_group_id cannot be in group_ids", ErrIQDetectionInvalidConfig)
	}
	if cfg.RecoveryGroupID != nil {
		if *cfg.RecoveryGroupID <= 0 {
			return fmt.Errorf("%w: recovery_group_id must be positive", ErrIQDetectionInvalidConfig)
		}
		if *cfg.RecoveryGroupID == *cfg.QuarantineGroupID {
			return fmt.Errorf("%w: recovery_group_id must differ from quarantine_group_id", ErrIQDetectionInvalidConfig)
		}
	}
	return nil
}

func (s *IQDetectionService) validateIQQuarantineGroups(ctx context.Context, cfg *IQDetectionConfig) error {
	if len(cfg.GroupQuarantineGroups) > 0 {
		if s.groupRepo == nil {
			return fmt.Errorf("%w: cannot validate group_quarantine_groups", ErrIQDetectionInvalidConfig)
		}
		configured := make(map[int64]struct{}, len(cfg.GroupIDs))
		for _, gid := range cfg.GroupIDs {
			configured[gid] = struct{}{}
		}
		for sourceID, targetID := range cfg.GroupQuarantineGroups {
			if sourceID <= 0 || targetID <= 0 || sourceID == targetID {
				return fmt.Errorf("%w: group_quarantine_groups contains an invalid source/target pair", ErrIQDetectionInvalidConfig)
			}
			if _, ok := configured[sourceID]; !ok {
				return fmt.Errorf("%w: group_quarantine_groups source group %d is not configured", ErrIQDetectionInvalidConfig, sourceID)
			}
			source, sourceErr := s.groupRepo.GetByIDLite(ctx, sourceID)
			target, targetErr := s.groupRepo.GetByIDLite(ctx, targetID)
			if sourceErr != nil || source == nil || targetErr != nil || target == nil {
				return fmt.Errorf("%w: group_quarantine_groups references a missing group", ErrIQDetectionInvalidConfig)
			}
			if source.IsPool() || target.IsPool() {
				return ErrPoolGroupNotBindable
			}
			if cfg.RecoveryGroupID != nil && *cfg.RecoveryGroupID == targetID {
				return fmt.Errorf("%w: recovery group must differ from quarantine target", ErrIQDetectionInvalidConfig)
			}
			if cfg.QuarantineGroupID == nil && cfg.RecoveryGroupID != nil {
				recovery, err := s.groupRepo.GetByIDLite(ctx, *cfg.RecoveryGroupID)
				if err != nil || recovery == nil {
					return fmt.Errorf("%w: invalid recovery group", ErrIQDetectionInvalidConfig)
				}
				if recovery.IsPool() {
					return ErrPoolGroupNotBindable
				}
				if !recovery.IsActive() || recovery.Platform != target.Platform {
					return fmt.Errorf("%w: invalid recovery group", ErrIQDetectionInvalidConfig)
				}
			}
			if !IsIQDetectionSupportedPlatform(target.Platform) || target.Platform != source.Platform {
				return fmt.Errorf("%w: group_quarantine_groups target %d must use the same supported platform as source %d", ErrIQDetectionInvalidConfig, targetID, sourceID)
			}
		}
	}
	if cfg.QuarantineGroupID == nil {
		return nil
	}
	if s.groupRepo == nil {
		return fmt.Errorf("%w: cannot validate quarantine_group_id", ErrIQDetectionInvalidConfig)
	}
	quarantine, err := s.groupRepo.GetByIDLite(ctx, *cfg.QuarantineGroupID)
	if err != nil || quarantine == nil {
		return fmt.Errorf("%w: quarantine_group_id %d does not exist", ErrIQDetectionInvalidConfig, *cfg.QuarantineGroupID)
	}
	if quarantine.IsPool() {
		return ErrPoolGroupNotBindable
	}
	if !IsIQDetectionSupportedPlatform(quarantine.Platform) {
		return fmt.Errorf("%w: quarantine_group_id has unsupported platform %q", ErrIQDetectionInvalidConfig, quarantine.Platform)
	}
	if cfg.RecoveryGroupID == nil {
		return nil
	}
	recovery, err := s.groupRepo.GetByIDLite(ctx, *cfg.RecoveryGroupID)
	if err != nil || recovery == nil {
		return fmt.Errorf("%w: recovery_group_id %d does not exist", ErrIQDetectionInvalidConfig, *cfg.RecoveryGroupID)
	}
	if recovery.IsPool() {
		return ErrPoolGroupNotBindable
	}
	if !recovery.IsActive() || recovery.Platform != quarantine.Platform {
		return fmt.Errorf("%w: recovery_group_id must be active and on the same platform as quarantine_group_id", ErrIQDetectionInvalidConfig)
	}
	return nil
}
