//go:build unix

package snapshot //nolint:testpackage

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestCountLogindUserSessions(t *testing.T) {
	t.Parallel()

	dir := t.TempDir()
	writeSession(t, dir, "1", "CLASS=user\nUSER=alice\n")
	writeSession(t, dir, "2", "CLASS=user-light\nUSER=bob\n")
	writeSession(t, dir, "3", "CLASS=manager\nUSER=root\n")
	writeSession(t, dir, "4", "CLASS=greeter\nUSER=gdm\n")
	writeSession(t, dir, "1.ref", "CLASS=user\n")
	require.NoError(t, os.Mkdir(filepath.Join(dir, "nested"), 0o755))

	count, err := countLogindUserSessions(dir)
	require.NoError(t, err)
	assert.Equal(t, 2, count)
}

func TestCountLogindUserSessionsMissingDir(t *testing.T) {
	t.Parallel()

	_, err := countLogindUserSessions(filepath.Join(t.TempDir(), "missing"))
	require.Error(t, err)
	assert.ErrorIs(t, err, os.ErrNotExist)
}

func TestLogindSessionIsUser(t *testing.T) {
	t.Parallel()

	dir := t.TempDir()
	path := filepath.Join(dir, "9")
	require.NoError(t, os.WriteFile(path, []byte("# comment\nUSER=alice\nCLASS=user\n"), 0o644))

	ok, err := logindSessionIsUser(path)
	require.NoError(t, err)
	assert.True(t, ok)
}

func writeSession(t *testing.T, dir, name, body string) {
	t.Helper()
	content := []byte("# This is private data. Do not parse.\n" + body)
	require.NoError(t, os.WriteFile(filepath.Join(dir, name), content, 0o644))
}
