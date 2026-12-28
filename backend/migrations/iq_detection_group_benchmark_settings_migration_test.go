package migrations

import (
	"strings"
	"testing"

	"github.com/stretchr/testify/require"
)

func TestIQDetectionGroupBenchmarkSettingsMigration(t *testing.T) {
	content, err := FS.ReadFile("260_iq_detection_group_benchmark_settings.sql")
	require.NoError(t, err)
	sql := strings.Join(strings.Fields(string(content)), " ")
	for _, fragment := range []string{
		"ADD COLUMN IF NOT EXISTS group_benchmark_settings JSONB NOT NULL DEFAULT '{}'::jsonb",
		"ADD COLUMN IF NOT EXISTS group_benchmark_last_scheduled_at JSONB NOT NULL DEFAULT '{}'::jsonb",
		"ADD COLUMN IF NOT EXISTS benchmark_efforts JSONB NOT NULL DEFAULT '{}'::jsonb",
		"ADD COLUMN IF NOT EXISTS fingerprint_pass_ratio INT NOT NULL DEFAULT 80",
		"DROP CONSTRAINT IF EXISTS chk_iq_detection_config_fingerprint_pass_ratio",
		"CHECK (fingerprint_pass_ratio BETWEEN 0 AND 100)",
	} {
		require.Contains(t, sql, fragment)
	}
	// 只加列：不做回填、不删列。
	require.NotContains(t, sql, "UPDATE iq_detection_config")
	require.NotContains(t, sql, "DROP COLUMN")
}
