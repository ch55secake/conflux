package main

import (
	"bytes"
	"crypto/sha256"
	"fmt"
	"io"
	"net/http"
	"os"
	"os/exec"
	"strings"
	"testing"
	"time"

	"github.com/ch55secake/conflux/internal/ledger"
)

type roundTripFunc func(*http.Request) (*http.Response, error)

func (f roundTripFunc) RoundTrip(request *http.Request) (*http.Response, error) {
	return f(request)
}

type telemetryCall struct {
	stage, commit string
	start, end    time.Time
	err           error
}

func captureTelemetry(t *testing.T) *[]telemetryCall {
	t.Helper()
	var calls []telemetryCall
	original := beginStageTelemetry
	beginStageTelemetry = func(stage string, start time.Time) func(string, time.Time, error) {
		return func(commit string, end time.Time, err error) {
			calls = append(calls, telemetryCall{stage, commit, start, end, err})
		}
	}
	t.Cleanup(func() { beginStageTelemetry = original })
	return &calls
}

func testRepository(t *testing.T) string {
	t.Helper()
	t.Chdir(t.TempDir())
	for _, args := range [][]string{
		{"init", "-b", "main"},
		{"-c", "user.name=test", "-c", "user.email=test@example.com", "-c", "commit.gpgsign=false", "commit", "--allow-empty", "-m", "initial"},
	} {
		if err := exec.Command("git", args...).Run(); err != nil {
			t.Fatal(err)
		}
	}
	out, err := exec.Command("git", "rev-parse", "HEAD").Output()
	if err != nil {
		t.Fatal(err)
	}
	return strings.TrimSpace(string(out))
}

func writeConfig(t *testing.T, packageScript string) {
	t.Helper()
	cfg := `repository = "a/b"
[artifacts]
archive = "app"
checksums = "checksums.txt"
targets = ["linux/amd64"]
[release]
build = ["true"]
package = ["sh","-ec","` + packageScript + `"]
verify = ["true"]`
	if err := os.WriteFile("conflux.toml", []byte(cfg), 0600); err != nil {
		t.Fatal(err)
	}
}

func TestReleasePackageTelemetryHook(t *testing.T) {
	t.Run("success", func(t *testing.T) {
		sha := testRepository(t)
		writeConfig(t, "mkdir -p dist; printf x > dist/app; printf '2d711642b726b04401627ca9fbac32f5c8530fb1903cc4db02258717921a4881  app' > dist/checksums.txt")
		calls := captureTelemetry(t)
		var out, progress bytes.Buffer
		if err := orchestrate(t.Context(), []string{"release", "--latest", "1.0.0", "--apply"}, &out, &progress); err != nil {
			t.Fatal(err)
		}
		if len(*calls) != 1 {
			t.Fatalf("calls=%v", *calls)
		}
		call := (*calls)[0]
		if call.stage != "package" || call.commit != sha || call.err != nil ||
			call.start.UnixNano() <= 0 || call.end.Before(call.start) {
			t.Fatalf("call=%+v", call)
		}
	})
	t.Run("failure", func(t *testing.T) {
		sha := testRepository(t)
		writeConfig(t, "exit 1")
		calls := captureTelemetry(t)
		var out, progress bytes.Buffer
		if err := orchestrate(t.Context(), []string{"release", "--latest", "1.0.0", "--apply"}, &out, &progress); err == nil {
			t.Fatal("expected package failure")
		}
		if len(*calls) != 1 || (*calls)[0].stage != "package" || (*calls)[0].commit != sha || (*calls)[0].err == nil {
			t.Fatalf("calls=%v", *calls)
		}
	})
}

func TestPublishTelemetryHook(t *testing.T) {
	sha := testRepository(t)
	if err := os.Mkdir("dist", 0700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile("dist/app", []byte("x"), 0600); err != nil {
		t.Fatal(err)
	}
	digest := fmt.Sprintf("%x", sha256.Sum256([]byte("x")))
	m := ledger.Manifest{
		Schema: ledger.Schema, Repository: "a/b", Tag: "v1.0.0", Commit: sha,
		Channel: "stable", Builder: "local", Assets: map[string]string{"app": digest},
	}
	now := time.Now().UTC()
	for _, stage := range []string{"prepare", "build", "package", "verify"} {
		m.Events = append(m.Events, ledger.Event{At: now, Stage: stage, State: "ok"})
	}
	if err := m.Save("release.json"); err != nil {
		t.Fatal(err)
	}
	for _, args := range [][]string{
		{"update-ref", "refs/tags/v1.0.0", sha},
		{"update-ref", "refs/conflux/releases/v1.0.0", sha},
	} {
		if err := exec.Command("git", args...).Run(); err != nil {
			t.Fatal(err)
		}
	}
	t.Setenv("GH_TOKEN", "")
	calls := captureTelemetry(t)
	if err := stageCommand(t.Context(), []string{"publish", "--github", "--manifest", "release.json", "--assets", "dist", "--checkout", "."}, io.Discard); err == nil {
		t.Fatal("expected publication failure")
	}
	if len(*calls) != 1 || (*calls)[0].stage != "publish" || (*calls)[0].commit != sha || (*calls)[0].err == nil {
		t.Fatalf("calls=%v", *calls)
	}
}

func TestPublishCommandTelemetry(t *testing.T) {
	sha := strings.Repeat("a", 40)
	args := []string{"--source-only", "--repo", "a/b", "--tag", "v1.0.0", "--commit", sha}
	response := func(body string) *http.Response {
		return &http.Response{StatusCode: http.StatusOK, Body: io.NopCloser(strings.NewReader(body)), Header: make(http.Header)}
	}
	successTransport := roundTripFunc(func(request *http.Request) (*http.Response, error) {
		switch {
		case request.Method == http.MethodGet && request.URL.Path == "/repos/a/b/git/ref/tags/v1.0.0":
			return response(fmt.Sprintf(`{"object":{"sha":%q,"type":"commit"}}`, sha)), nil
		case request.Method == http.MethodGet && request.URL.Path == "/repos/a/b/releases":
			return response(`[]`), nil
		case request.Method == http.MethodPost && request.URL.Path == "/repos/a/b/releases":
			return response(fmt.Sprintf(`{"id":1,"tag_name":"v1.0.0","draft":true,"target_commitish":%q}`, sha)), nil
		case request.Method == http.MethodGet && request.URL.Path == "/repos/a/b/releases/1":
			return response(fmt.Sprintf(`{"id":1,"tag_name":"v1.0.0","draft":true,"target_commitish":%q}`, sha)), nil
		case request.Method == http.MethodPatch && request.URL.Path == "/repos/a/b/releases/1":
			return response(`{"id":1,"tag_name":"v1.0.0","draft":false}`), nil
		default:
			return nil, fmt.Errorf("unexpected %s %s", request.Method, request.URL)
		}
	})
	t.Run("success and no dry run emission", func(t *testing.T) {
		t.Setenv("GH_TOKEN", "fixture")
		original := http.DefaultClient
		http.DefaultClient = &http.Client{Transport: successTransport}
		t.Cleanup(func() { http.DefaultClient = original })
		calls := captureTelemetry(t)
		if err := publish(t.Context(), args, io.Discard); err != nil {
			t.Fatal(err)
		}
		if len(*calls) != 0 {
			t.Fatalf("dry run emitted %v", *calls)
		}
		if err := publish(t.Context(), append(args, "--apply"), io.Discard); err != nil {
			t.Fatal(err)
		}
		if len(*calls) != 1 || (*calls)[0].stage != "publish" || (*calls)[0].commit != sha || (*calls)[0].err != nil {
			t.Fatalf("calls=%v", *calls)
		}
	})
	t.Run("failure", func(t *testing.T) {
		t.Setenv("GH_TOKEN", "")
		calls := captureTelemetry(t)
		if err := publish(t.Context(), append(args, "--apply"), io.Discard); err == nil {
			t.Fatal("expected publication failure")
		}
		if len(*calls) != 1 || (*calls)[0].stage != "publish" || (*calls)[0].commit != sha || (*calls)[0].err == nil {
			t.Fatalf("calls=%v", *calls)
		}
	})
	t.Run("validation failure with apply", func(t *testing.T) {
		calls := captureTelemetry(t)
		if err := publish(t.Context(), []string{"--apply"}, io.Discard); err == nil {
			t.Fatal("expected validation failure")
		}
		if len(*calls) != 1 || (*calls)[0].stage != "publish" || (*calls)[0].err == nil {
			t.Fatalf("calls=%v", *calls)
		}
	})
	t.Run("dry run failure", func(t *testing.T) {
		calls := captureTelemetry(t)
		if err := publish(t.Context(), []string{}, io.Discard); err == nil {
			t.Fatal("expected validation failure")
		}
		if len(*calls) != 0 {
			t.Fatalf("dry run emitted %v", *calls)
		}
	})
}

func TestPromoteTelemetryHook(t *testing.T) {
	t.Run("release", func(t *testing.T) {
		sha := testRepository(t)
		writeConfig(t, "mkdir -p dist; printf x > dist/app; printf '2d711642b726b04401627ca9fbac32f5c8530fb1903cc4db02258717921a4881  app' > dist/checksums.txt")
		if err := os.Mkdir("dist", 0700); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile("dist/app", []byte("x"), 0600); err != nil {
			t.Fatal(err)
		}
		source := ledger.Manifest{
			Schema: ledger.Schema, Repository: "a/b", Tag: "v1.0.0-beta.1", Commit: sha,
			Channel: "beta", Builder: "local", Assets: map[string]string{"app": fmt.Sprintf("%x", sha256.Sum256([]byte("x")))},
			Events: []ledger.Event{{At: time.Now().UTC(), Stage: "verify", State: "ok"}},
		}
		if err := source.Save("source.json"); err != nil {
			t.Fatal(err)
		}
		calls := captureTelemetry(t)
		var out, progress bytes.Buffer
		if err := orchestrate(t.Context(), []string{"release", "--version", "1.0.0", "--promote", "source.json", "--apply"}, &out, &progress); err != nil {
			t.Fatal(err)
		}
		found := false
		for _, call := range *calls {
			if call.stage == "promote" && call.commit == sha && call.err == nil {
				found = true
			}
		}
		if !found {
			t.Fatalf("calls=%v", *calls)
		}
	})
	t.Run("oci", func(t *testing.T) {
		calls := captureTelemetry(t)
		if err := packageCommand(t.Context(), []string{"oci", "--source", "invalid", "--tag", "v1.0.0", "--apply"}, io.Discard, io.Discard); err == nil {
			t.Fatal("expected invalid source")
		}
		if len(*calls) != 1 || (*calls)[0].stage != "promote" || (*calls)[0].err == nil {
			t.Fatalf("calls=%v", *calls)
		}
	})
}
