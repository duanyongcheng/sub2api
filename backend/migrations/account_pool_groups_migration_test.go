package migrations

import (
	"strings"
	"testing"

	"github.com/stretchr/testify/require"
)

func TestAccountPoolGroupsMigration(t *testing.T) {
	content, err := FS.ReadFile("261_account_pool_groups.sql")
	require.NoError(t, err)
	sql := strings.Join(strings.Fields(string(content)), " ")
	for _, fragment := range []string{
		"ADD COLUMN IF NOT EXISTS kind VARCHAR(20) NOT NULL DEFAULT 'user'",
		"CHECK (kind IN ('user', 'pool'))",
		"CREATE TABLE IF NOT EXISTS group_pool_refs",
		"CONSTRAINT chk_group_pool_refs_no_self CHECK (group_id <> pool_group_id)",
		"CONSTRAINT uq_group_pool_refs_pair UNIQUE (group_id, pool_group_id)",
		"ON group_pool_refs (group_id, sort_order, id)",
		"ON group_pool_refs (pool_group_id)",
		"ADD COLUMN IF NOT EXISTS blocking_error_code INT",
		"SET blocking_error_code = 401",
	} {
		require.Contains(t, sql, fragment)
	}
}
