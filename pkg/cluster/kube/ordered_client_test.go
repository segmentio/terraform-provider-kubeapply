package kube

import (
	"context"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"testing"

	"github.com/stretchr/testify/require"
)

func TestUnstructuredOutputIncludesStdoutAndStderr(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("fake kubectl requires a POSIX shell")
	}

	dir := t.TempDir()
	script := "#!/bin/sh\nprintf 'warning\\n' >&2\nprintf 'output\\n'\n"
	require.NoError(t, os.WriteFile(filepath.Join(dir, "kubectl"), []byte(script), 0755))
	t.Setenv("PATH", dir)

	client := NewOrderedClient("unused", false, nil, false, false)

	t.Run("apply", func(t *testing.T) {
		output, err := client.Apply(context.Background(), []string{t.TempDir()}, true, "", false)
		require.NoError(t, err)
		require.Equal(t, "warning\noutput\n", string(output))
	})

	t.Run("raw diff", func(t *testing.T) {
		output, err := client.Diff(context.Background(), []string{"unused"}, false)
		require.NoError(t, err)
		require.Equal(t, "warning\noutput\n", string(output))
	})
}

func TestStructuredOutputPreservesCommandError(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("fake kubectl requires a POSIX shell")
	}

	dir := t.TempDir()
	script := "#!/bin/sh\nprintf 'partial output\\n'\nprintf 'failure details\\n' >&2\nexit 2\n"
	require.NoError(t, os.WriteFile(filepath.Join(dir, "kubectl"), []byte(script), 0755))
	t.Setenv("PATH", dir)

	output, err := runKubectlOutput(context.Background(), nil, nil, true)
	var exitErr *exec.ExitError
	require.True(t, errors.As(err, &exitErr))
	require.Equal(t, 2, exitErr.ExitCode())
	require.Equal(t, "partial output\nfailure details\n", string(output))
}
