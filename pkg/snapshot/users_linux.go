//go:build linux

package snapshot

import (
	"context"
	"fmt"
	"os"

	"github.com/shirou/gopsutil/v4/host"
)

const (
	utmpPath          = "/var/run/utmp"
	logindSessionsDir = "/run/systemd/sessions"
)

// GetUsers collects logged in users.
// Prefer utmp when the host still provides a regular file. Ubuntu 26 and
// similar releases dropped utmp, so fall back to logind session files.
func (s *Snapshot) GetUsers(ctx context.Context) error {
	if isRegularFile(utmpPath) {
		users, err := host.UsersWithContext(ctx)
		if err != nil {
			return fmt.Errorf("getting userlist: %w", err)
		}

		s.System.Users = len(users)

		return nil
	}

	count, err := countLogindUserSessions(ctx, logindSessionsDir)
	if err != nil {
		return fmt.Errorf("getting userlist: %w", err)
	}

	s.System.Users = count

	return nil
}

func isRegularFile(path string) bool {
	info, err := os.Stat(path)
	return err == nil && info.Mode().IsRegular()
}
