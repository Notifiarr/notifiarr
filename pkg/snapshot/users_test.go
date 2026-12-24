package snapshot //nolint:testpackage

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestUsersCountUnavailable(t *testing.T) {
	t.Parallel()

	assert.True(t, usersCountUnavailable(os.ErrNotExist))
	assert.True(t, usersCountUnavailable(fmt.Errorf("getting userlist: %w", os.ErrNotExist)))
	assert.True(t, usersCountUnavailable(os.ErrPermission))
	assert.True(t, usersCountUnavailable(fmt.Errorf("getting userlist: %w", os.ErrPermission)))
	assert.False(t, usersCountUnavailable(errors.New("boom")))
	assert.False(t, usersCountUnavailable(nil))
}

func TestSnapshotUnknownUsers(t *testing.T) {
	t.Parallel()

	snap := &Snapshot{}
	snap.System.Users = unknownUserCount
	encoded, err := json.Marshal(snap)
	require.NoError(t, err)
	assert.Contains(t, string(encoded), `"users":-1`)

	snap.System.Users = 0
	encoded, err = json.Marshal(snap)
	require.NoError(t, err)
	assert.Contains(t, string(encoded), `"users":0`)
}
