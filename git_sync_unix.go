//go:build !windows

package main

import (
	"os/exec"
	"syscall"
	"time"
)

// detachFromTerminal starts git in a session of its own. Without a
// controlling terminal, ssh and git cannot open /dev/tty to ask for a
// passphrase behind the null stdin — which they would do when the app was
// launched from a terminal. It also makes git and everything it started one
// process group, so the timeout kills ssh along with git instead of leaving it
// holding the connection open.
func detachFromTerminal(cmd *exec.Cmd) {
	cmd.SysProcAttr = &syscall.SysProcAttr{Setsid: true}
	cmd.Cancel = func() error {
		return syscall.Kill(-cmd.Process.Pid, syscall.SIGKILL)
	}
}

// stopGitOpGently is detachFromTerminal for the operations on the local
// repository, with a gentler stop. SIGKILL gives git no chance to clean up: a
// commit killed in its pre-commit hook left .git/index.lock behind, and every
// git command after it failed until the file was removed by hand. So the
// whole group — git, the hook, whatever the hook started — is sent SIGTERM,
// on which git removes its locks; what is still there after grace is killed.
func stopGitOpGently(cmd *exec.Cmd, grace time.Duration) {
	cmd.SysProcAttr = &syscall.SysProcAttr{Setsid: true}
	cmd.Cancel = func() error {
		group := -cmd.Process.Pid
		time.AfterFunc(grace, func() { _ = syscall.Kill(group, syscall.SIGKILL) })
		return syscall.Kill(group, syscall.SIGTERM)
	}
	// Past it, Wait stops waiting for the leader and for a pipe a straggler
	// still holds open.
	cmd.WaitDelay = grace
}
