package telemetry

import (
	"context"
	"encoding/binary"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

const syntheticSHA = "0123456789abcdef0123456789abcdef01234567"

func baseEnv() map[string]string {
	return map[string]string{
		"GITHUB_ACTIONS":            "true",
		"GITHUB_EVENT_NAME":         "push",
		"GITHUB_REF":                "refs/heads/main",
		"CONFLUX_RESONANCE_PROJECT": "nova",
		"GITHUB_REPOSITORY_ID":      "1494257202",
		"GITHUB_RUN_ID":             "987654321",
		"GITHUB_RUN_ATTEMPT":        "1",
		"GITHUB_SHA":                syntheticSHA,
	}
}

func lookup(env map[string]string) func(string) string {
	return func(key string) string { return env[key] }
}

func TestUploadRequiresFullAcknowledgement(t *testing.T) {
	for _, tc := range []struct{ mime, body string }{
		{"text/html", ""},
		{"application/x-protobuf", "partial"},
	} {
		server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
			w.Header().Set("Content-Type", tc.mime)
			_, _ = w.Write([]byte(tc.body))
		}))
		defer server.Close()
		e := Emitter{Endpoint: server.URL}
		if err := e.upload(context.Background(), server.Client(), "test", nil, ""); err == nil {
			t.Fatalf("accepted %q with body %q", tc.mime, tc.body)
		}
	}
}

func TestFromEnvGating(t *testing.T) {
	cases := []struct {
		name   string
		change func(map[string]string)
		want   bool
	}{
		{"push", func(map[string]string) {}, true},
		{"workflow_dispatch", func(env map[string]string) { env["GITHUB_EVENT_NAME"] = "workflow_dispatch" }, true},
		{"pull request", func(env map[string]string) { env["GITHUB_EVENT_NAME"] = "pull_request" }, false},
		{"workflow_call", func(env map[string]string) { env["GITHUB_EVENT_NAME"] = "workflow_call" }, false},
		{"feature branch", func(env map[string]string) { env["GITHUB_REF"] = "refs/heads/feature" }, false},
		{"tag without repository", func(env map[string]string) { env["GITHUB_REF"] = "refs/tags/v1.0.0" }, false},
		{"vela tag push", func(env map[string]string) {
			env["GITHUB_REPOSITORY"] = "ch55secake/vela"
			env["GITHUB_REF"] = "refs/tags/v1.2.3"
		}, true},
		{"caelum tag dispatch", func(env map[string]string) {
			env["GITHUB_REPOSITORY"] = "caelurium/caelum"
			env["GITHUB_EVENT_NAME"] = "workflow_dispatch"
			env["GITHUB_REF"] = "refs/tags/v0.1.325"
		}, true},
		{"caelum tag zero components", func(env map[string]string) {
			env["GITHUB_REPOSITORY"] = "caelurium/caelum"
			env["GITHUB_REF"] = "refs/tags/v0.0.0"
		}, true},
		{"vela main", func(env map[string]string) {
			env["GITHUB_REPOSITORY"] = "ch55secake/vela"
		}, true},
		{"other repository tag push", func(env map[string]string) {
			env["GITHUB_REPOSITORY"] = "ch55secake/nova"
			env["GITHUB_REF"] = "refs/tags/v1.2.3"
		}, false},
		{"other repository tag dispatch", func(env map[string]string) {
			env["GITHUB_REPOSITORY"] = "ch55secake/conflux"
			env["GITHUB_EVENT_NAME"] = "workflow_dispatch"
			env["GITHUB_REF"] = "refs/tags/v1.2.3"
		}, false},
		{"tag on pull request", func(env map[string]string) {
			env["GITHUB_REPOSITORY"] = "ch55secake/vela"
			env["GITHUB_EVENT_NAME"] = "pull_request"
			env["GITHUB_REF"] = "refs/tags/v1.2.3"
		}, false},
		{"vela prerelease tag", func(env map[string]string) {
			env["GITHUB_REPOSITORY"] = "ch55secake/vela"
			env["GITHUB_REF"] = "refs/tags/v1.2.3-rc.1"
		}, false},
		{"vela build metadata tag", func(env map[string]string) {
			env["GITHUB_REPOSITORY"] = "ch55secake/vela"
			env["GITHUB_REF"] = "refs/tags/v1.2.3+build.1"
		}, false},
		{"vela short tag", func(env map[string]string) {
			env["GITHUB_REPOSITORY"] = "ch55secake/vela"
			env["GITHUB_REF"] = "refs/tags/v1.2"
		}, false},
		{"vela four part tag", func(env map[string]string) {
			env["GITHUB_REPOSITORY"] = "ch55secake/vela"
			env["GITHUB_REF"] = "refs/tags/v1.2.3.4"
		}, false},
		{"vela leading zero major", func(env map[string]string) {
			env["GITHUB_REPOSITORY"] = "ch55secake/vela"
			env["GITHUB_REF"] = "refs/tags/v01.2.3"
		}, false},
		{"vela leading zero minor", func(env map[string]string) {
			env["GITHUB_REPOSITORY"] = "ch55secake/vela"
			env["GITHUB_REF"] = "refs/tags/v1.02.3"
		}, false},
		{"vela leading zero patch", func(env map[string]string) {
			env["GITHUB_REPOSITORY"] = "ch55secake/vela"
			env["GITHUB_REF"] = "refs/tags/v1.2.03"
		}, false},
		{"vela missing v prefix", func(env map[string]string) {
			env["GITHUB_REPOSITORY"] = "ch55secake/vela"
			env["GITHUB_REF"] = "refs/tags/1.2.3"
		}, false},
		{"vela prefixed tag", func(env map[string]string) {
			env["GITHUB_REPOSITORY"] = "ch55secake/vela"
			env["GITHUB_REF"] = "refs/tags/release-v1.2.3"
		}, false},
		{"not actions", func(env map[string]string) { env["GITHUB_ACTIONS"] = "" }, false},
		{"no project", func(env map[string]string) { delete(env, "CONFLUX_RESONANCE_PROJECT") }, false},
		{"bad project", func(env map[string]string) { env["CONFLUX_RESONANCE_PROJECT"] = "Nova" }, false},
		{"long project", func(env map[string]string) { env["CONFLUX_RESONANCE_PROJECT"] = strings.Repeat("a", 65) }, false},
		{"zero run", func(env map[string]string) { env["GITHUB_RUN_ID"] = "0" }, false},
		{"bad attempt", func(env map[string]string) { env["GITHUB_RUN_ATTEMPT"] = "x" }, false},
		{"missing repository id", func(env map[string]string) { delete(env, "GITHUB_REPOSITORY_ID") }, false},
		{"uppercase sha", func(env map[string]string) { env["GITHUB_SHA"] = strings.ToUpper(syntheticSHA) }, false},
		{"short sha", func(env map[string]string) { env["GITHUB_SHA"] = "abc" }, false},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			env := baseEnv()
			tc.change(env)
			if _, ok := FromEnv(lookup(env)); ok != tc.want {
				t.Fatalf("enabled=%v, want %v", ok, tc.want)
			}
		})
	}
}

func TestStableIDs(t *testing.T) {
	first, ok := FromEnv(lookup(baseEnv()))
	if !ok {
		t.Fatal("disabled")
	}
	second, _ := FromEnv(lookup(baseEnv()))
	if first.Task != second.Task || first.Release != second.Release || first.Trace != second.Trace {
		t.Fatal("unstable identity")
	}
	if !ValidAlias(first.Task) || !ValidAlias(first.Release) {
		t.Fatalf("invalid IDs %q %q", first.Task, first.Release)
	}
	if zero(first.Trace[:]) {
		t.Fatal("zero trace")
	}
	seen := map[[8]byte]bool{}
	for _, stage := range []string{"package", "publish", "promote"} {
		id := first.SpanID(stage)
		if zero(id[:]) || seen[id] {
			t.Fatalf("bad span id for %s: %x", stage, id)
		}
		seen[id] = true
		if again := second.SpanID(stage); again != id {
			t.Fatal("unstable span id")
		}
	}
	for _, change := range []func(map[string]string){
		func(env map[string]string) { env["GITHUB_RUN_ATTEMPT"] = "2" },
		func(env map[string]string) { env["GITHUB_RUN_ID"] = "111" },
		func(env map[string]string) { env["GITHUB_REPOSITORY_ID"] = "222" },
	} {
		env := baseEnv()
		change(env)
		other, _ := FromEnv(lookup(env))
		if other.Task == first.Task || other.Release == first.Release || other.Trace == first.Trace {
			t.Fatal("run identity did not change")
		}
		if other.SpanID("package") == first.SpanID("package") {
			t.Fatal("span id did not change")
		}
	}
	env := baseEnv()
	env["GITHUB_SHA"] = strings.Repeat("b", 40)
	other, _ := FromEnv(lookup(env))
	if other.Task != first.Task || other.Release != first.Release || other.Trace != first.Trace {
		t.Fatal("commit changed run identity")
	}
}

type fixture struct {
	tokenHits, uploadHits int
	tokenAuth, uploadAuth string
	tokenAudience         string
	tokenVersion          string
	contentType           string
	payload               []byte
	token                 string
}

func (f *fixture) emitter(t *testing.T, env map[string]string, timeout time.Duration) Emitter {
	t.Helper()
	token := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		f.tokenHits++
		if r.Header.Values("X-Resonance-Health") != nil {
			t.Error("health sent to OIDC endpoint")
		}
		f.tokenAuth = r.Header.Get("Authorization")
		f.tokenAudience = r.URL.Query().Get("audience")
		f.tokenVersion = r.URL.Query().Get("api-version")
		if r.Method != http.MethodGet {
			t.Errorf("token method %s", r.Method)
		}
		_, _ = io.WriteString(w, `{"value":"`+f.token+`"}`)
	}))
	t.Cleanup(token.Close)
	ingest := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		f.uploadHits++
		f.uploadAuth = r.Header.Get("Authorization")
		f.contentType = r.Header.Get("Content-Type")
		body, err := io.ReadAll(r.Body)
		if err != nil {
			t.Error(err)
		}
		f.payload = body
		values := r.Header.Values("X-Resonance-Health")
		var h map[string]int64
		if len(values) != 1 || len(values[0]) > 512 || json.Unmarshal([]byte(values[0]), &h) != nil ||
			len(h) != 6 || h["v"] != 1 || h["samples"] != 1 || h["bytes"] != int64(len(body)) ||
			h["since_ms"] <= 0 || h["at_ms"] < h["since_ms"] || h["p95_us"] < 0 {
			t.Errorf("invalid upload health: %q", values)
		}
		w.Header().Set("Content-Type", "application/x-protobuf")
		w.WriteHeader(http.StatusOK)
	}))
	t.Cleanup(ingest.Close)
	env["ACTIONS_ID_TOKEN_REQUEST_URL"] = token.URL + "?api-version=2.0"
	env["ACTIONS_ID_TOKEN_REQUEST_TOKEN"] = "request-secret"
	return Emitter{Getenv: lookup(env), Endpoint: ingest.URL, Timeout: timeout}
}

func TestHealthHeader(t *testing.T) {
	start := time.UnixMilli(1767225600000)
	got := healthHeader(start, start.Add(1234567*time.Nanosecond), 321)
	const want = `{"v":1,"at_ms":1767225600001,"since_ms":1767225600000,"samples":1,"p95_us":1234,"bytes":321}`
	if got != want {
		t.Fatalf("got %q, want %q", got, want)
	}
	for _, at := range []time.Time{start.Add(-time.Millisecond), time.UnixMilli(1 << 53), start.Add(1<<63 - 1)} {
		if got := healthHeader(start, at, 321); got != "" {
			t.Errorf("unexpected health for invalid window: %q", got)
		}
	}
}

func BenchmarkSpanEncoding(b *testing.B) {
	session, _ := FromEnv(lookup(baseEnv()))
	attrs := []attribute{
		textAttr("resonance.project", session.Project),
		textAttr("resonance.task", session.Task),
		textAttr("resonance.release", session.Release),
		textAttr("resonance.outcome", "success"),
		textAttr("resonance.commit", syntheticSHA),
	}
	for _, name := range []string{"baseline", "health"} {
		b.Run(name, func(b *testing.B) {
			health := name == "health"
			headers := make(http.Header)
			for b.Loop() {
				var since time.Time
				if health {
					since = time.Now()
				}
				payload := encode(session, "package", 1, 2, attrs)
				if health {
					headers.Set("X-Resonance-Health", healthHeader(since, time.Now(), len(payload)))
				}
			}
		})
	}
}

func TestEmitPackage(t *testing.T) {
	env := baseEnv()
	f := &fixture{token: "synthetic.jwt.token"}
	e := f.emitter(t, env, time.Second)
	session, _ := FromEnv(lookup(env))
	start := time.Unix(1767225600, 123)
	end := start.Add(25 * time.Millisecond)
	if err := e.Emit(context.Background(), "package", syntheticSHA, start, end, nil); err != nil {
		t.Fatal(err)
	}
	if f.tokenHits != 1 || f.uploadHits != 1 {
		t.Fatal(f.tokenHits, f.uploadHits)
	}
	if f.tokenAuth != "Bearer request-secret" || f.uploadAuth != "Bearer synthetic.jwt.token" {
		t.Fatal(f.tokenAuth, f.uploadAuth)
	}
	if f.tokenAudience != Audience || f.tokenVersion != "2.0" {
		t.Fatal(f.tokenAudience, f.tokenVersion)
	}
	if f.contentType != "application/x-protobuf" {
		t.Fatal(f.contentType)
	}
	resource, spans := decodeBatch(t, f.payload)
	if len(resource) != 2 || resource["service.name"] != "conflux" || resource["resonance.version"] != int64(1) {
		t.Fatal(resource)
	}
	if len(spans) != 1 {
		t.Fatal(len(spans))
	}
	span := spans[0]
	if span.name != "package" || span.trace != session.Trace || span.spanID != session.SpanID("package") {
		t.Fatal(span.name, span.trace, span.spanID)
	}
	if span.start != uint64(start.UnixNano()) || span.end != uint64(end.UnixNano()) {
		t.Fatal(span.start, span.end)
	}
	if len(span.attrs) != 5 || span.attrs["project"] != "nova" || span.attrs["task"] != session.Task ||
		span.attrs["release"] != session.Release || span.attrs["outcome"] != "success" ||
		span.attrs["commit"] != syntheticSHA {
		t.Fatal(span.attrs)
	}
}

func TestEmitOutcomesAndCommit(t *testing.T) {
	env := baseEnv()
	f := &fixture{token: "synthetic.jwt.token"}
	e := f.emitter(t, env, time.Second)
	start := time.Unix(1767225600, 0)
	end := start.Add(time.Millisecond)
	cases := []struct {
		name   string
		stage  string
		commit string
		err    error
		want   string
	}{
		{"failure mismatch commit", "publish", strings.Repeat("b", 40), errors.New("boom"), "failure"},
		{"timeout", "promote", syntheticSHA, context.DeadlineExceeded, "timeout"},
		{"cancelled", "package", syntheticSHA, context.Canceled, "cancelled"},
	}
	for _, tc := range cases {
		f.uploadHits = 0
		f.payload = nil
		if err := e.Emit(context.Background(), tc.stage, tc.commit, start, end, tc.err); err != nil {
			t.Fatal(err)
		}
		if f.uploadHits != 1 {
			t.Fatal(tc.name, f.uploadHits)
		}
		_, spans := decodeBatch(t, f.payload)
		if len(spans) != 1 || spans[0].name != tc.stage || spans[0].attrs["outcome"] != tc.want {
			t.Fatal(tc.name, spans)
		}
		if tc.commit != syntheticSHA {
			if _, ok := spans[0].attrs["commit"]; ok {
				t.Fatal("mismatched commit sent")
			}
		}
	}
}

func TestEmitDisabledAndMissingOIDC(t *testing.T) {
	env := baseEnv()
	f := &fixture{token: "synthetic.jwt.token"}
	e := f.emitter(t, env, time.Second)
	start := time.Unix(1767225600, 0)
	end := start.Add(time.Millisecond)
	env["GITHUB_EVENT_NAME"] = "pull_request"
	if err := e.Emit(context.Background(), "package", syntheticSHA, start, end, nil); err != nil {
		t.Fatal(err)
	}
	if f.tokenHits != 0 || f.uploadHits != 0 {
		t.Fatal("disabled request sent")
	}
	env["GITHUB_EVENT_NAME"] = "push"
	env["ACTIONS_ID_TOKEN_REQUEST_TOKEN"] = ""
	if err := e.Emit(context.Background(), "package", syntheticSHA, start, end, nil); err == nil {
		t.Fatal("expected missing OIDC error")
	}
	if f.tokenHits != 0 || f.uploadHits != 0 {
		t.Fatal("missing OIDC request sent")
	}
	env["ACTIONS_ID_TOKEN_REQUEST_TOKEN"] = "request-secret"
	if err := e.Emit(context.Background(), "unknown", syntheticSHA, start, end, nil); err == nil {
		t.Fatal("expected invalid stage error")
	}
	if err := e.Emit(context.Background(), "package", syntheticSHA, end, start, nil); err == nil {
		t.Fatal("expected invalid timing error")
	}
}

func TestEmitRejectsRedirects(t *testing.T) {
	env := baseEnv()
	var leaked string
	target := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		leaked = r.Header.Get("Authorization")
		w.WriteHeader(http.StatusOK)
	}))
	defer target.Close()
	token := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		http.Redirect(w, r, target.URL, http.StatusFound)
	}))
	defer token.Close()
	env["ACTIONS_ID_TOKEN_REQUEST_URL"] = token.URL
	env["ACTIONS_ID_TOKEN_REQUEST_TOKEN"] = "request-secret"
	e := Emitter{Getenv: lookup(env), Endpoint: target.URL, Timeout: time.Second}
	start := time.Unix(1767225600, 0)
	if err := e.Emit(context.Background(), "package", syntheticSHA, start, start.Add(time.Millisecond), nil); err == nil {
		t.Fatal("token redirect accepted")
	}
	if leaked != "" {
		t.Fatal("redirect leaked authorization")
	}
	// Token succeeds, upload redirects and must not be followed.
	okToken := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = io.WriteString(w, `{"value":"synthetic.jwt.token"}`)
	}))
	defer okToken.Close()
	redirectUpload := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		http.Redirect(w, r, target.URL, http.StatusTemporaryRedirect)
	}))
	defer redirectUpload.Close()
	env["ACTIONS_ID_TOKEN_REQUEST_URL"] = okToken.URL
	e = Emitter{Getenv: lookup(env), Endpoint: redirectUpload.URL, Timeout: time.Second}
	if err := e.Emit(context.Background(), "package", syntheticSHA, start, start.Add(time.Millisecond), nil); err == nil {
		t.Fatal("upload redirect accepted")
	}
	if leaked != "" {
		t.Fatal("upload redirect leaked authorization")
	}
}

func TestEmitTimeoutAndSecrets(t *testing.T) {
	env := baseEnv()
	slow := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		<-r.Context().Done()
	}))
	defer slow.Close()
	env["ACTIONS_ID_TOKEN_REQUEST_URL"] = slow.URL
	env["ACTIONS_ID_TOKEN_REQUEST_TOKEN"] = "request-secret"
	e := Emitter{Getenv: lookup(env), Endpoint: "https://example.invalid/", Timeout: 50 * time.Millisecond}
	start := time.Unix(1767225600, 0)
	begin := time.Now()
	err := e.Emit(context.Background(), "package", syntheticSHA, start, start.Add(time.Millisecond), nil)
	if err == nil || time.Since(begin) > time.Second {
		t.Fatal(err, time.Since(begin))
	}
	if strings.Contains(err.Error(), "request-secret") {
		t.Fatal("error leaked request token")
	}
	failingToken := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		http.Error(w, "request-secret", http.StatusInternalServerError)
	}))
	defer failingToken.Close()
	env["ACTIONS_ID_TOKEN_REQUEST_URL"] = failingToken.URL
	e = Emitter{Getenv: lookup(env), Timeout: time.Second}
	err = e.Emit(context.Background(), "package", syntheticSHA, start, start.Add(time.Millisecond), nil)
	if err == nil || strings.Contains(err.Error(), "request-secret") {
		t.Fatal(err)
	}
}

type decodedSpan struct {
	name   string
	trace  [16]byte
	spanID [8]byte
	start  uint64
	end    uint64
	attrs  map[string]any
}

type rawField struct {
	num    int
	wire   int
	bytes  []byte
	varint uint64
	fixed  uint64
}

func parseFields(t *testing.T, data []byte) []rawField {
	t.Helper()
	var out []rawField
	for len(data) > 0 {
		tag, n := binary.Uvarint(data)
		if n <= 0 {
			t.Fatal("bad tag")
		}
		data = data[n:]
		field := rawField{num: int(tag >> 3), wire: int(tag & 7)}
		switch field.wire {
		case 0:
			v, n := binary.Uvarint(data)
			if n <= 0 {
				t.Fatal("bad varint")
			}
			field.varint = v
			data = data[n:]
		case 1:
			if len(data) < 8 {
				t.Fatal("short fixed64")
			}
			field.fixed = binary.LittleEndian.Uint64(data[:8])
			data = data[8:]
		case 2:
			l, n := binary.Uvarint(data)
			if n <= 0 || l > uint64(len(data)-n) {
				t.Fatal("bad bytes")
			}
			field.bytes = data[n : n+int(l)]
			data = data[n+int(l):]
		default:
			t.Fatalf("unexpected wire %d", field.wire)
		}
		out = append(out, field)
	}
	return out
}

func onlyBytes(t *testing.T, fields []rawField, num int) []byte {
	t.Helper()
	var found []byte
	for _, f := range fields {
		if f.num == num && f.wire == 2 {
			if found != nil {
				t.Fatal("duplicate field", num)
			}
			found = f.bytes
		}
	}
	if found == nil {
		t.Fatal("missing field", num)
	}
	return found
}

func decodeKV(t *testing.T, data []byte) (string, any) {
	t.Helper()
	fields := parseFields(t, data)
	var key string
	var value any
	for _, f := range fields {
		switch {
		case f.num == 1 && f.wire == 2:
			key = string(f.bytes)
		case f.num == 2 && f.wire == 2:
			anyFields := parseFields(t, f.bytes)
			for _, v := range anyFields {
				switch {
				case v.num == 1 && v.wire == 2:
					value = string(v.bytes)
				case v.num == 3 && v.wire == 0:
					value = int64(v.varint)
				default:
					t.Fatal("unexpected any field", v.num)
				}
			}
		default:
			t.Fatal("unexpected kv field", f.num)
		}
	}
	if key == "" || value == nil {
		t.Fatal("incomplete kv")
	}
	return key, value
}

func decodeBatch(t *testing.T, data []byte) (map[string]any, []decodedSpan) {
	t.Helper()
	request := parseFields(t, data)
	resourceSpans := parseFields(t, onlyBytes(t, request, 1))
	resource := parseFields(t, onlyBytes(t, resourceSpans, 1))
	attrs := map[string]any{}
	for _, f := range resource {
		if f.num != 1 || f.wire != 2 {
			t.Fatal("unexpected resource field", f.num)
		}
		k, v := decodeKV(t, f.bytes)
		if _, exists := attrs[k]; exists {
			t.Fatal("duplicate resource attr", k)
		}
		attrs[k] = v
	}
	scope := parseFields(t, onlyBytes(t, resourceSpans, 2))
	if len(parseFields(t, onlyBytes(t, scope, 2))) == 0 {
		t.Fatal("empty span")
	}
	var spans []decodedSpan
	for _, f := range scope {
		if f.num != 2 || f.wire != 2 {
			t.Fatal("unexpected scope field", f.num)
		}
		fields := parseFields(t, f.bytes)
		span := decodedSpan{attrs: map[string]any{}}
		for _, sf := range fields {
			switch {
			case sf.num == 1 && sf.wire == 2 && len(sf.bytes) == 16:
				copy(span.trace[:], sf.bytes)
			case sf.num == 2 && sf.wire == 2 && len(sf.bytes) == 8:
				copy(span.spanID[:], sf.bytes)
			case sf.num == 5 && sf.wire == 2:
				span.name = string(sf.bytes)
			case sf.num == 7 && sf.wire == 1:
				span.start = sf.fixed
			case sf.num == 8 && sf.wire == 1:
				span.end = sf.fixed
			case sf.num == 9 && sf.wire == 2:
				k, v := decodeKV(t, sf.bytes)
				if !strings.HasPrefix(k, "resonance.") {
					t.Fatal("unprefixed span attr", k)
				}
				k = strings.TrimPrefix(k, "resonance.")
				if _, exists := span.attrs[k]; exists {
					t.Fatal("duplicate span attr", k)
				}
				span.attrs[k] = v
			default:
				t.Fatal("unexpected span field", sf.num, sf.wire)
			}
		}
		spans = append(spans, span)
	}
	return attrs, spans
}
