package migrations

import (
	"strings"
	"testing"

	"github.com/stretchr/testify/require"
)

func TestForkMonitorProvidersPreserveTypeSafeBeforeOllamaCloud(test *testing.T) {
	const migration = "243_fork_monitor_providers.sql"
	require.Less(test, "240_add_typesafe_platform.sql", migration)
	require.Less(test, migration, ollamaCloudMonitorProviderMigrationFile)
	content, err := FS.ReadFile(migration)
	require.NoError(test, err)
	statements := strings.Split(strings.TrimSuffix(executableSQL(content), ";"), ";")
	require.Len(test, statements, 2)
	for index, table := range []string{"channel_monitors", "channel_monitor_request_templates"} {
		statement := strings.TrimSpace(statements[index])
		require.Contains(test, statement, "ALTER TABLE "+table+" ")
		require.Contains(test, statement, "ADD CONSTRAINT "+table+"_provider_check CHECK (provider IN (")
		for _, provider := range []string{"openai", "anthropic", "gemini", "grok", "antigravity", "kimi", "zhipu", "deepseek", "minimax", "opencode_go", "typesafe", "ollama_cloud"} {
			require.Contains(test, statement, "'"+provider+"'")
		}
		require.NotRegexp(test, dmlStatementPattern, statement)
	}
}
