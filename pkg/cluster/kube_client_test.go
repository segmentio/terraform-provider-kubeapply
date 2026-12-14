package cluster

import (
	"context"
	"os"
	"path/filepath"
	"runtime"
	"testing"

	log "github.com/sirupsen/logrus"
	logtest "github.com/sirupsen/logrus/hooks/test"
	"github.com/stretchr/testify/require"
)

func TestKubeClientStructuredDiffOutput(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("fake kubectl requires a POSIX shell")
	}

	dir := t.TempDir()
	script := `#!/bin/sh
if [ "$KUBECTL_EXTERNAL_DIFF" != "kadiff" ]; then
  echo "unexpected diff command" >&2
  exit 2
fi
printf '%s' "$MOCK_STDERR_BEFORE" >&2
printf '%s' "$MOCK_STDOUT"
printf '%s' "$MOCK_STDERR_AFTER" >&2
exit "$MOCK_EXIT_CODE"
`
	require.NoError(t, os.WriteFile(filepath.Join(dir, "kubectl"), []byte(script), 0755))
	t.Setenv("PATH", dir)
	t.Setenv("MOCK_STDERR_BEFORE", "")
	t.Setenv("MOCK_STDERR_AFTER", "")
	t.Setenv("MOCK_EXIT_CODE", "0")

	client, err := NewKubeClient(context.Background(), &ClientConfig{
		Config: &Config{KubeConfigPath: "unused"},
	})
	require.NoError(t, err)

	hooks := log.StandardLogger().ReplaceHooks(make(log.LevelHooks))
	t.Cleanup(func() { log.StandardLogger().ReplaceHooks(hooks) })
	hook := logtest.NewGlobal()

	t.Run("no warning", func(t *testing.T) {
		t.Setenv("MOCK_STDOUT", `{"results":[{"name":"resource","rawDiff":"diff"}]}`)

		results, err := client.DiffStructured(context.Background(), []string{"unused"}, false)
		require.NoError(t, err)
		require.Len(t, results, 1)
		require.Equal(t, "resource", results[0].Name)
		require.Equal(t, "diff", results[0].RawDiff)
	})

	t.Run("warnings before and after json", func(t *testing.T) {
		t.Setenv("MOCK_STDERR_BEFORE", "Warning: missing annotation {\"example\"}\n")
		t.Setenv("MOCK_STDOUT", `{"results":[{"name":"resource","rawDiff":"diff"}]}`)
		t.Setenv("MOCK_STDERR_AFTER", "\nWarning: another {\"example\"}\n")

		results, err := client.DiffStructured(context.Background(), []string{"unused"}, false)
		require.NoError(t, err)
		require.Len(t, results, 1)
		require.Equal(t, "resource", results[0].Name)
		require.Equal(t, "diff", results[0].RawDiff)
		require.NotNil(t, hook.LastEntry())
		require.Equal(t, log.WarnLevel, hook.LastEntry().Level)
		require.Contains(t, hook.LastEntry().Message, `missing annotation {"example"}`)
		require.Contains(t, hook.LastEntry().Message, `another {"example"}`)
	})

	t.Run("command failure retains both streams", func(t *testing.T) {
		t.Setenv("MOCK_STDERR_BEFORE", "kubectl failure details")
		t.Setenv("MOCK_STDOUT", "partial output")
		t.Setenv("MOCK_EXIT_CODE", "2")

		_, err := client.DiffStructured(context.Background(), []string{"unused"}, false)
		require.ErrorContains(t, err, "exit status 2")
		require.ErrorContains(t, err, "kubectl failure details")
		require.ErrorContains(t, err, "partial output")
	})

	t.Run("nonzero exit fails even with valid json", func(t *testing.T) {
		t.Setenv("MOCK_STDERR_BEFORE", "kubectl failure")
		t.Setenv("MOCK_STDOUT", `{"results":[]}`)
		t.Setenv("MOCK_EXIT_CODE", "1")

		_, err := client.DiffStructured(context.Background(), []string{"unused"}, false)
		require.ErrorContains(t, err, "kubectl failure")
	})

	t.Run("invalid stdout remains an error", func(t *testing.T) {
		t.Setenv("MOCK_STDERR_BEFORE", "Warning: example {\"value\"}")
		t.Setenv("MOCK_STDOUT", `{"results":`)

		_, err := client.DiffStructured(context.Background(), []string{"unused"}, false)
		require.Error(t, err)
	})

	t.Run("json on stderr is not a successful diff", func(t *testing.T) {
		t.Setenv("MOCK_STDERR_BEFORE", `{"results":[]}`)
		t.Setenv("MOCK_STDOUT", "")

		_, err := client.DiffStructured(context.Background(), []string{"unused"}, false)
		require.Error(t, err)
	})

	t.Run("canceled context remains an error", func(t *testing.T) {
		ctx, cancel := context.WithCancel(context.Background())
		cancel()

		_, err := client.DiffStructured(ctx, []string{"unused"}, false)
		require.ErrorContains(t, err, "context canceled")
	})

	t.Run("missing kubectl remains an error", func(t *testing.T) {
		t.Setenv("PATH", t.TempDir())

		_, err := client.DiffStructured(context.Background(), []string{"unused"}, false)
		require.ErrorContains(t, err, "kubectl")
	})
}
