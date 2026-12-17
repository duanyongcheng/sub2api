package migrations

import (
	"strings"
	"testing"

	"github.com/stretchr/testify/require"
)

func TestIQDetectionQuarantineMigration(t *testing.T) {
	content, err := FS.ReadFile("258_iq_detection_quarantine.sql")
	require.NoError(t, err)
	sql := strings.Join(strings.Fields(string(content)), " ")
	for _, fragment := range []string{
		"ADD COLUMN IF NOT EXISTS auto_quarantine_enabled BOOLEAN NOT NULL DEFAULT FALSE",
		"ADD COLUMN IF NOT EXISTS quarantine_group_id BIGINT",
		"ADD COLUMN IF NOT EXISTS recovery_group_id BIGINT",
		"ADD COLUMN IF NOT EXISTS quarantine_duration_minutes INT NOT NULL DEFAULT 180",
		"ADD COLUMN IF NOT EXISTS quarantine_min_available INT NOT NULL DEFAULT 10",
		"CREATE TABLE IF NOT EXISTS iq_detection_quarantine_logs",
		"ON iq_detection_quarantine_logs (account_id) WHERE status = 'quarantined'",
		"ON iq_detection_quarantine_logs (status, recover_after)",
		"ADD COLUMN IF NOT EXISTS schedulable_disabled_at TIMESTAMPTZ",
		"BEFORE INSERT OR UPDATE OF schedulable ON accounts",
	} {
		require.Contains(t, sql, fragment)
	}
}
