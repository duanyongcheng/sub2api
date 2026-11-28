package migrations

import (
	"strings"
	"testing"

	"github.com/stretchr/testify/require"
)

func TestIQDetectionGroupModelsMigration(t *testing.T) {
	content, err := FS.ReadFile("256_iq_detection_group_models.sql")
	require.NoError(t, err)

	sql := strings.Join(strings.Fields(string(content)), " ")
	require.Contains(t, sql, "ALTER TABLE iq_detection_config")
	require.Contains(t, sql, "ADD COLUMN IF NOT EXISTS group_models JSONB NOT NULL DEFAULT '{}'::jsonb")
}
