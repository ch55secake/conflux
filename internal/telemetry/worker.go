package telemetry

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"time"
)

const WorkerCommand = "__deliver-stage"

// A single pipe message, never a manifest, operation error or user-supplied
// commit. The worker gets its identity from the same trusted Actions context.
type completion struct {
	Stage, Result string
	Start, End    int64
	MatchesSHA    bool
}

// Begin overlaps local process startup with the stage. Finish waits only for
// local launch and writes once to an empty pipe. The worker cannot start OIDC
// until the pipe closes. It does not inherit the runner's output streams.
func Begin(stage string, start time.Time) func(string, time.Time, error) {
	session, ok := FromEnv(nil)
	if !ok {
		return func(string, time.Time, error) {}
	}
	if os.Getenv("ACTIONS_ID_TOKEN_REQUEST_URL") == "" || os.Getenv("ACTIONS_ID_TOKEN_REQUEST_TOKEN") == "" {
		fmt.Fprintln(os.Stderr, "conflux: telemetry:", errOIDC)
		return func(string, time.Time, error) {}
	}
	ready := make(chan io.WriteCloser, 1)
	go func() { ready <- launch() }()
	return func(commit string, end time.Time, err error) {
		pipe := <-ready
		if pipe != nil {
			msg := completion{stage, outcome(err), start.UnixNano(), end.UnixNano(), commit == session.SHA}
			writeErr := json.NewEncoder(pipe).Encode(msg)
			if closeErr := pipe.Close(); writeErr == nil && closeErr == nil {
				fmt.Fprintf(os.Stderr, "conflux: handed off %s span (release %.8s)\n", stage, session.Release)
				return
			}
		}
		fmt.Fprintln(os.Stderr, "conflux: telemetry: stage handoff failed")
	}
}

func launch() io.WriteCloser {
	exe, err := os.Executable()
	if err != nil {
		return nil
	}
	cmd := exec.Command(exe, WorkerCommand)
	cmd.Dir = filepath.Dir(exe)
	// Keep Actions' job cleanup tracking, but never forward GH_TOKEN, arbitrary
	// workflow variables, command arguments or credentials in the pipe.
	cmd.Env = []string{}
	for _, key := range []string{
		projectEnv, "GITHUB_ACTIONS", "GITHUB_EVENT_NAME", "GITHUB_REF", "GITHUB_REPOSITORY",
		"GITHUB_REPOSITORY_ID", "GITHUB_RUN_ID", "GITHUB_RUN_ATTEMPT", "GITHUB_SHA",
		"ACTIONS_ID_TOKEN_REQUEST_URL", "ACTIONS_ID_TOKEN_REQUEST_TOKEN",
		"RUNNER_TRACKING_ID", "RUNNER_TEMP", "HTTPS_PROXY", "https_proxy", "NO_PROXY", "no_proxy",
		"SSL_CERT_FILE", "SSL_CERT_DIR",
	} {
		if value, ok := os.LookupEnv(key); ok {
			cmd.Env = append(cmd.Env, key+"="+value)
		}
	}
	pipe, err := cmd.StdinPipe()
	if err != nil {
		return nil
	}
	if err := cmd.Start(); err != nil {
		_ = pipe.Close()
		return nil
	}
	go func() { _ = cmd.Wait() }()
	return pipe
}

// Deliver is the private child entry point. Empty input (including a parent
// that exited mid-stage) must never trigger a token request.
func Deliver(input io.Reader) {
	session, ok := FromEnv(nil)
	if !ok {
		return
	}
	var msg completion
	data, err := io.ReadAll(io.LimitReader(input, 513))
	if err != nil || len(data) > 512 || json.Unmarshal(data, &msg) != nil {
		return
	}
	switch msg.Result {
	case "success", "failure", "timeout", "cancelled":
	default:
		return
	}
	var commit string
	if msg.MatchesSHA {
		commit = session.SHA
	}
	err = (Emitter{}).emit(context.Background(), session, msg.Stage, commit,
		time.Unix(0, msg.Start), time.Unix(0, msg.End), msg.Result)
	if err == errStage || err == errTiming {
		return
	}
	if dir := os.Getenv("RUNNER_TEMP"); filepath.IsAbs(dir) {
		// An existing later step can read the result without polling or
		// waiting. The runner owns cleanup of its job-scoped temp directory.
		f, openErr := os.CreateTemp(dir, "conflux-delivery-*.log")
		if openErr == nil {
			if err != nil {
				_, _ = fmt.Fprintln(f, "conflux: telemetry:", err)
			} else {
				_, _ = fmt.Fprintf(f, "conflux: Resonance accepted %s span (release %.8s)\n", msg.Stage, session.Release)
			}
			_ = f.Close()
		}
	}
}
