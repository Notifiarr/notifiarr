//go:build unix

package snapshot

import (
	"bufio"
	"fmt"
	"os"
	"path/filepath"
	"strings"
)

const logindUserClassPref = "user"

// countLogindUserSessions counts CLASS=user* sessions from logind state files.
// Session files are named by id. Files with a suffix, such as "*.ref", are skipped.
func countLogindUserSessions(dir string) (int, error) {
	entries, err := os.ReadDir(dir)
	if err != nil {
		return 0, fmt.Errorf("reading logind sessions: %w", err)
	}

	count := 0

	for _, entry := range entries {
		if entry.IsDir() || strings.Contains(entry.Name(), ".") {
			continue
		}

		ok, err := logindSessionIsUser(filepath.Join(dir, entry.Name()))
		if err != nil || !ok {
			continue
		}

		count++
	}

	return count, nil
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
