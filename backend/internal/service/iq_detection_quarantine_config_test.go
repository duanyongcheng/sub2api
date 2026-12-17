package service

import (
	"context"
	"testing"

	"github.com/stretchr/testify/require"
)

func TestIQDetection_QuarantineConfigDefaultsAndBounds(t *testing.T) {
	legacy, err := NormalizeAndValidateIQDetectionConfig(IQDetectionConfig{})
	require.NoError(t, err)
	for _, cfg := range []IQDetectionConfig{DefaultIQDetectionConfig(), legacy} {
		require.False(t, cfg.AutoQuarantineEnabled)
		require.Nil(t, cfg.QuarantineGroupID)
		require.Nil(t, cfg.RecoveryGroupID)
		require.Equal(t, 180, cfg.QuarantineDurationMinutes)
		require.Equal(t, 10, cfg.QuarantineMinAvailable)
	}

	for _, tc := range []struct {
		duration, minimum int
		valid             bool
	}{
		{15, 0, true},
		{1440, 1000, true},
		{0, 10, false},
		{14, 10, false},
		{1441, 10, false},
		{180, -1, false},
		{180, 1001, false},
	} {
		cfg := DefaultIQDetectionConfig()
		cfg.QuarantineDurationMinutes = tc.duration
		cfg.QuarantineMinAvailable = tc.minimum
		normalized, err := NormalizeAndValidateIQDetectionConfig(cfg)
		if !tc.valid {
			require.ErrorIs(t, err, ErrIQDetectionInvalidConfig, "duration=%d minimum=%d", tc.duration, tc.minimum)
			continue
		}
		require.NoError(t, err)
		require.Equal(t, tc.duration, normalized.QuarantineDurationMinutes)
		require.Equal(t, tc.minimum, normalized.QuarantineMinAvailable)
	}
}

func TestIQDetection_QuarantineGroupValidation(t *testing.T) {
	ctx := context.Background()
	repo := newIQDetectionRepoMemoryStub()
	groups := &iqDetectionGroupRepoStub{groups: map[int64]*Group{
		1: {ID: 1, Platform: PlatformOpenAI, Status: StatusActive},
		2: {ID: 2, Platform: PlatformOpenAI, Status: StatusDisabled},
		3: {ID: 3, Platform: PlatformGemini, Status: StatusActive},
		4: {ID: 4, Platform: PlatformComposite, Status: StatusActive},
		5: {ID: 5, Platform: PlatformTypeSafe, Status: StatusActive},
		6: {ID: 6, Platform: PlatformOpenAI, Status: StatusDisabled},
	}}
	svc := NewIQDetectionService(repo, groups, nil, nil)
	for _, tc := range []struct {
		name       string
		enabled    bool
		quarantine *int64
		recovery   *int64
	}{
		{"missing quarantine", true, nil, nil},
		{"recovery without quarantine", false, nil, int64Ptr(1)},
		{"zero quarantine", false, int64Ptr(0), nil},
		{"negative quarantine", true, int64Ptr(-1), nil},
		{"unknown quarantine", true, int64Ptr(99), nil},
		{"target group", true, int64Ptr(1), nil},
		{"composite group", true, int64Ptr(4), nil},
		{"typesafe group", false, int64Ptr(5), nil},
		{"zero recovery", true, int64Ptr(2), int64Ptr(0)},
		{"negative recovery", true, int64Ptr(2), int64Ptr(-1)},
		{"unknown recovery", true, int64Ptr(2), int64Ptr(99)},
		{"same group", true, int64Ptr(2), int64Ptr(2)},
		{"different platform", true, int64Ptr(2), int64Ptr(3)},
		{"inactive recovery", true, int64Ptr(2), int64Ptr(6)},
	} {
		t.Run(tc.name, func(t *testing.T) {
			cfg := DefaultIQDetectionConfig()
			cfg.GroupIDs = []int64{1}
			cfg.AutoQuarantineEnabled = tc.enabled
			cfg.QuarantineGroupID = tc.quarantine
			cfg.RecoveryGroupID = tc.recovery
			_, err := svc.UpdateConfig(ctx, cfg, cfg.Version, 42)
			require.ErrorIs(t, err, ErrIQDetectionInvalidConfig)
			require.Equal(t, int64(1), repo.cfg.Version)
		})
	}

	cfg := DefaultIQDetectionConfig()
	cfg.GroupIDs = []int64{1, 3}
	cfg.AutoQuarantineEnabled = true
	cfg.QuarantineGroupID = int64Ptr(2)
	cfg.QuarantineMinAvailable = 0
	saved, err := svc.UpdateConfig(ctx, cfg, cfg.Version, 42)
	require.NoError(t, err)
	require.True(t, saved.AutoQuarantineEnabled)
	require.Equal(t, cfg.QuarantineGroupID, saved.QuarantineGroupID)
	require.Nil(t, saved.RecoveryGroupID)
	require.Zero(t, saved.QuarantineMinAvailable)

	saved.RecoveryGroupID = int64Ptr(1)
	updated, err := svc.UpdateConfig(ctx, *saved, saved.Version, 42)
	require.NoError(t, err)
	require.Equal(t, saved.RecoveryGroupID, updated.RecoveryGroupID)
}
