//go:build !windows

package snapshot

import (
	"errors"
	"os/exec"
	"syscall"
)

func SysCallSettings(_ *exec.Cmd) {}

func isDirectoryError(err error) bool {
	return errors.Is(err, syscall.EISDIR)
}
