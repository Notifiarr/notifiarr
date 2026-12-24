//go:build !windows

package snapshot //nolint:testpackage

import (
	"fmt"
	"os"
	"syscall"
	"testing"

	"github.com/stretchr/testify/assert"
)

func TestUsersCountUnavailableDirectory(t *testing.T) {
	t.Parallel()

	err := &os.PathError{Op: "read", Path: "/var/run/utmp", Err: syscall.EISDIR}
	assert.True(t, usersCountUnavailable(err))
	assert.True(t, usersCountUnavailable(fmt.Errorf("getting userlist: %w", err)))
}
