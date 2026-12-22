package telemetry

import (
	"bytes"
	"context"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"os/exec"
	"strings"
	"testing"
	"time"
)

// Route both requests from the real child process to the test server only.
type localOnly struct{ server *url.URL }

func (l localOnly) RoundTrip(r *http.Request) (*http.Response, error) {
	req := r.Clone(r.Context())
	req.URL.Scheme, req.URL.Host = l.server.Scheme, l.server.Host
	return (&http.Transport{}).RoundTrip(req)
}

func TestMain(m *testing.M) {
	if len(os.Args) == 2 && os.Args[1] == WorkerCommand {
		u, err := url.Parse(os.Getenv("ACTIONS_ID_TOKEN_REQUEST_URL"))
		if err != nil || u.Hostname() != "127.0.0.1" || os.Getenv("GH_TOKEN") != "" ||
			os.Getenv("RUNNER_TRACKING_ID") != "tracked" {
			os.Exit(2)
		}
		http.DefaultTransport = localOnly{u}
		Deliver(os.Stdin)
		return
	}
	os.Exit(m.Run())
}

func TestHandoffSurvivesParentExit(t *testing.T) {
	if os.Getenv("CONFLUX_TEST_PARENT") == "1" {
		finish := Begin("publish", time.Unix(100, 0))
		finish(syntheticSHA, time.Unix(101, 0), context.DeadlineExceeded)
		return
	}
	for k, v := range baseEnv() {
		t.Setenv(k, v)
	}
	release := make(chan struct{})
	uploaded := make(chan []byte, 1)
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/token":
			if r.URL.Query().Get("audience") != Audience || r.Header.Get("Authorization") != "Bearer request-secret" {
				t.Error("wrong token request")
			}
			// Neither the parent nor its captured output can wait for OIDC.
			<-release
			_, _ = io.WriteString(w, `{"value":"synthetic-token"}`)
		case "/github/v1/traces":
			if r.Header.Get("Authorization") != "Bearer synthetic-token" || r.Header.Get("X-Resonance-Health") == "" {
				t.Error("missing upload headers")
			}
			data, _ := io.ReadAll(r.Body)
			uploaded <- data
			w.Header().Set("Content-Type", "application/x-protobuf")
		default:
			t.Error("unexpected request")
		}
	}))
	defer server.Close()
	t.Setenv("CONFLUX_TEST_PARENT", "1")
	t.Setenv("GH_TOKEN", "unrelated-secret")
	t.Setenv("RUNNER_TRACKING_ID", "tracked")
	t.Setenv("RUNNER_TEMP", "")
	t.Setenv("ACTIONS_ID_TOKEN_REQUEST_TOKEN", "request-secret")
	t.Setenv("ACTIONS_ID_TOKEN_REQUEST_URL", server.URL+"/token")
	ctx, cancel := context.WithTimeout(t.Context(), 4*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, os.Args[0], "-test.run=^TestHandoffSurvivesParentExit$")
	cmd.WaitDelay = time.Second
	out, err := cmd.CombinedOutput()
	close(release)
	if err != nil || !bytes.Contains(out, []byte("handed off publish")) ||
		bytes.Contains(out, []byte("accepted")) || bytes.Contains(out, []byte("secret")) {
		t.Fatalf("unexpected parent result: %v %s", err, out)
	}
	select {
	case data := <-uploaded:
		_, spans := decodeBatch(t, data)
		if len(spans) != 1 || spans[0].attrs["outcome"] != "timeout" ||
			spans[0].attrs["commit"] != syntheticSHA || spans[0].name != "publish" ||
			spans[0].start != 100e9 || spans[0].end != 101e9 {
			t.Fatal("incorrect stage after handoff")
		}
	case <-ctx.Done():
		t.Fatal("no delivery after parent exit")
	}
}

func TestIncompleteHandoffNeverRequestsOIDC(t *testing.T) {
	for k, v := range baseEnv() {
		t.Setenv(k, v)
	}
	server := httptest.NewServer(http.HandlerFunc(func(http.ResponseWriter, *http.Request) {
		t.Error("unexpected token request")
	}))
	defer server.Close()
	t.Setenv("ACTIONS_ID_TOKEN_REQUEST_TOKEN", "fixture")
	t.Setenv("ACTIONS_ID_TOKEN_REQUEST_URL", server.URL)
	valid := `{"Stage":"package","Result":"failure","Start":1,"End":2}`
	for _, input := range []string{"", valid[:20], valid + strings.Repeat(" ", 513),
		strings.Replace(valid, "failure", "other", 1), strings.Replace(valid, "package", "other", 1)} {
		Deliver(strings.NewReader(input))
	}
	t.Setenv("GITHUB_EVENT_NAME", "pull_request")
	Deliver(strings.NewReader(valid))
}
