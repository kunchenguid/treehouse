// Package hooks runs user-configured shell commands at worktree lifecycle
// points. Commands run sequentially in a given working directory. Run logs a
// failing command and carries on; RunStrict stops there and returns it.
package hooks

import (
	"fmt"
	"io"
	"os/exec"
)

// Run executes each command in commands sequentially in workDir. Each command
// is passed to the OS shell (/bin/sh -c on Unix, %COMSPEC% /d /s /c on Windows).
// Stdout and stderr from the commands are streamed to the given writers.
// Failures are logged to stderr and do not stop subsequent commands.
func Run(commands []string, workDir string, stdout, stderr io.Writer) {
	for _, command := range commands {
		runOne(command, workDir, stdout, stderr)
	}
}

// RunStrict runs commands like Run, but stops at the first failure and returns
// an error naming the failed command.
func RunStrict(commands []string, workDir string, stdout, stderr io.Writer) error {
	for _, command := range commands {
		if err := runOne(command, workDir, stdout, stderr); err != nil {
			return fmt.Errorf("%q failed: %w", command, err)
		}
	}
	return nil
}

func runOne(command, workDir string, stdout, stderr io.Writer) error {
	cmd := newHookCommand(command)
	cmd.Dir = workDir
	cmd.Stdout = stdout
	cmd.Stderr = stderr

	if err := cmd.Run(); err != nil {
		exitCode := -1
		if exitErr, ok := err.(*exec.ExitError); ok {
			exitCode = exitErr.ExitCode()
		}
		fmt.Fprintf(stderr, "🌳 hook command failed: %q (exit %d): %v\n", command, exitCode, err)
		return err
	}
	return nil
}

func windowsShellCommandLine(shell, command string) string {
	return `"` + shell + `" /d /s /c "` + command + `"`
}
