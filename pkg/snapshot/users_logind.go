//go:build unix

package snapshot

import (
	"bufio"
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"github.com/Notifiarr/notifiarr/pkg/mnd"
)

const logindUserClassPref = "user"

// countLogindUserSessions counts CLASS=user* sessions from logind state files.
// Session files are named by id. Files with a suffix, such as "*.ref", are skipped.
// A session that disappears between directory listing and open is ignored.
// Other read errors are logged. If every session file fails to read, the last
// error is returned so the snapshot can keep the unknown user count.
func countLogindUserSessions(ctx context.Context, dir string) (int, error) {
	entries, err := os.ReadDir(dir)
	if err != nil {
		return 0, fmt.Errorf("reading logind sessions: %w", err)
	}

	var (
		count   int
		readOK  int
		lastErr error
	)

	for _, entry := range entries {
		if skipLogindSessionEntry(entry) {
			continue
		}

		userSession, err := logindSessionIsUser(filepath.Join(dir, entry.Name()))
		if err != nil {
			if errors.Is(err, os.ErrNotExist) {
				continue
			}

			lastErr = err
			logLogindSessionError(ctx, entry.Name(), err)

			continue
		}

		readOK++
		if userSession {
			count++
		}
	}

	if readOK == 0 && lastErr != nil {
		if mnd.Log != nil {
			mnd.Log.Errorf(mnd.GetID(ctx), "Snapshot: reading logind sessions: %v", lastErr)
		}

		return 0, fmt.Errorf("reading logind sessions: %w", lastErr)
	}

	return count, nil
}

func skipLogindSessionEntry(entry os.DirEntry) bool {
	return entry.IsDir() || strings.Contains(entry.Name(), ".")
}

func logindSessionIsUser(path string) (bool, error) {
	file, err := os.Open(path)
	if err != nil {
		return false, fmt.Errorf("opening logind session: %w", err)
	}
	defer file.Close()

	scanner := bufio.NewScanner(file)
	for scanner.Scan() {
		line := strings.TrimSpace(scanner.Text())
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}

		key, value, found := strings.Cut(line, "=")
		if !found || key != "CLASS" {
			continue
		}

		return strings.HasPrefix(value, logindUserClassPref), nil
	}

	if err := scanner.Err(); err != nil {
		return false, fmt.Errorf("reading logind session: %w", err)
	}

	return false, nil
}

func logLogindSessionError(ctx context.Context, name string, err error) {
	if mnd.Log == nil {
		return
	}

	mnd.Log.Debugf(mnd.GetID(ctx), "Snapshot: reading logind session %s: %v", name, err)
}
