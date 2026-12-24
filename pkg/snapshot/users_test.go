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

func TestSnapshotOmitsUnknownUsers(t *testing.T) {
	t.Parallel()

	snap := &Snapshot{}
	encoded, err := json.Marshal(snap)
	require.NoError(t, err)
	assert.NotContains(t, string(encoded), `"users"`)

	count := 0
	snap.System.Users = &count
	encoded, err = json.Marshal(snap)
	require.NoError(t, err)
	assert.Contains(t, string(encoded), `"users":0`)
}
