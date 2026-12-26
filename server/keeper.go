package main

import (
	"errors"
	"fmt"
	"log"
	"os"
	"os/exec"
	"os/signal"
	"path/filepath"
	"strings"
	"syscall"
)

// The server's window runs a small keeper: it starts the server as a process
// of its own and, when the server asks (Restart from the app, or after it
// installed an update), starts a brand-new one from the program on disk, in
// the same window. So a restart is a real one: a fresh process running the
// program as it is now, started the way this version starts it, never the
// old process carrying a new version (README.md, "Updates"). Stopping the server, or closing the
// window, ends the keeper too.
const (
	childEnv    = "ERIS_SERVER_PROCESS" // set in the server the keeper starts
	restartCode = 75                    // the server's exit code for "start me again"
)

// runKeeper keeps the server going (it doesn't return). It's skipped, and the
// server runs in this process, when the program can't be found.
func runKeeper() {
	exe, err := thisProgram()
	if err != nil {
		return
	}
	sigs := make(chan os.Signal, 1)
	signal.Notify(sigs, os.Interrupt, syscall.SIGTERM, syscall.SIGHUP)
	env := append(os.Environ(), childEnv+"=1")
	for {
		cmd := exec.Command(exe, os.Args[1:]...)
		cmd.Env = env
		cmd.Stdin, cmd.Stdout, cmd.Stderr = os.Stdin, os.Stdout, os.Stderr
		cmd.SysProcAttr = childProcAttr() // it goes when we go (Linux)
		if err := cmd.Start(); err != nil {
			fmt.Fprintf(os.Stderr, "couldn't start the server (%s): %v\n", exe, err)
			os.Exit(1)
		}
		done := make(chan error, 1)
		go func() { done <- cmd.Wait() }()
		var werr error
	wait:
		for {
			select {
			case s := <-sigs:
				// The server stops itself on these; pass them on (in a window
				// both get the hang-up anyway).
				if cmd.Process.Signal(s) != nil {
					cmd.Process.Kill()
				}
			case werr = <-done:
				break wait
			}
		}
		code := 0
		var ee *exec.ExitError
		if errors.As(werr, &ee) {
			code = ee.ExitCode()
		} else if werr != nil {
			code = 1
		}
		if code == restartCode {
			// Only what the first start had: a restart doesn't pass on
			// anything the server set for itself.
			env = withoutEnv(env, "ERIS_UPDATED_FROM")
			continue
		}
		if code < 0 {
			code = 1 // killed by a signal
		}
		os.Exit(code)
	}
}

func withoutEnv(env []string, name string) []string {
	out := env[:0:0]
	for _, kv := range env {
		if !strings.HasPrefix(kv, name+"=") {
			out = append(out, kv)
		}
	}
	return out
}

// restartSelf ends this server so its keeper starts a fresh one. After an
// update, the version being left is written down for the new server's "now
// running X (was Y)" and its no-loop check.
func restartSelf(dir string, updating bool) error {
	if os.Getenv(childEnv) == "" {
		return errors.New("not started by a keeper")
	}
	f := filepath.Join(dir, "updated-from")
	if updating {
		if err := os.WriteFile(f, []byte(version), 0o600); err != nil {
			log.Printf("update: %v", err)
		}
	} else {
		os.Remove(f)
	}
	os.Exit(restartCode)
	return nil
}

// updatedFrom is the version a restart after an update came from, if any
// (the file restartSelf wrote, or ERIS_UPDATED_FROM from older servers,
// which ran the new program in their own process).
func updatedFrom(dir string) string {
	f := filepath.Join(dir, "updated-from")
	if b, err := os.ReadFile(f); err == nil {
		os.Remove(f)
		return strings.TrimSpace(string(b))
	}
	v := os.Getenv("ERIS_UPDATED_FROM")
	os.Unsetenv("ERIS_UPDATED_FROM")
	return v
}
