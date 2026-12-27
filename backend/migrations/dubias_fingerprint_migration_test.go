package migrations

import (
	"testing"

	"github.com/stretchr/testify/require"
)

func TestDubiasFingerprintMigration(t *testing.T) {
	sql, err := FS.ReadFile("259_dubias_fingerprint_detection.sql")
	require.NoError(t, err)
	text := string(sql)
	for _, fragment := range []string{
		"group_intervals JSONB NOT NULL DEFAULT '{}'::jsonb",
		"group_last_scheduled_at JSONB NOT NULL DEFAULT '{}'::jsonb",
		"group_fingerprint_modes JSONB NOT NULL DEFAULT '{}'::jsonb",
		"group_user_visible JSONB NOT NULL DEFAULT '{}'::jsonb",
		"group_quarantine_groups JSONB NOT NULL DEFAULT '{}'::jsonb",
		"CHECK (interval_minutes IN (5, 15, 30, 60, 360, 720, 1440))",
		"benchmark_type IN ('candy_logic', 'pelican_svg', 'dubias_fingerprint')",
		"benchmark_types <@ ARRAY['candy_logic', 'pelican_svg', 'dubias_fingerprint']::TEXT[]",
		"DROP CONSTRAINT IF EXISTS iq_detection_quarantine_logs_trigger_reason_check",
		"DROP CONSTRAINT IF EXISTS chk_iq_detection_quarantine_logs_trigger_reason",
		"fingerprint_match_mode IN ('exact', 'family')",
		"fingerprint_confidence_threshold BETWEEN 0 AND 100",
		"fingerprint_fail_streak BETWEEN 1 AND 10",
		"quarantine_recheck_interval_minutes BETWEEN 5 AND 1440",
		"quarantine_recheck_required_passes BETWEEN 1 AND 10",
		"keep_schedulable BOOLEAN NOT NULL DEFAULT FALSE",
		"requested_model VARCHAR(128) NOT NULL DEFAULT ''",
		"recheck_pass_count INT NOT NULL DEFAULT 0",
		"recheck_required_passes INT NOT NULL DEFAULT 0",
		"last_rechecked_at TIMESTAMPTZ",
		"fingerprint_mismatch",
		"quarantine_keep_schedulable",
		"quarantine_recheck_enabled",
		"run_mode VARCHAR(32) NOT NULL DEFAULT ''",
	} {
		require.Contains(t, text, fragment)
	}
}
