// Package telemetry exports opt-in, best-effort Conflux release spans to
// Resonance using the GitHub Actions runner OIDC token.
package telemetry

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/binary"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"regexp"
	"strconv"
	"strings"
	"time"
)

const (
	// Endpoint is both the OIDC audience and the OTLP/HTTP trace URL.
	Endpoint = "https://ingest.caelurium.dev/github/v1/traces"
	// Audience is the exact audience requested from GitHub Actions OIDC.
	Audience       = Endpoint
	projectEnv     = "CONFLUX_RESONANCE_PROJECT"
	defaultTimeout = 5 * time.Second
	maxBody        = 64 << 10
)

var (
	aliasPattern  = regexp.MustCompile(`^[a-z0-9][a-z0-9_-]{0,63}$`)
	commitPattern = regexp.MustCompile(`^(?:[a-f0-9]{40}|[a-f0-9]{64})$`)
	stableTag     = regexp.MustCompile(`^v(0|[1-9][0-9]*)\.(0|[1-9][0-9]*)\.(0|[1-9][0-9]*)$`)
	errOIDC       = errors.New("GitHub OIDC request unavailable")
	errToken      = errors.New("GitHub OIDC token request failed")
	errUpload     = errors.New("resonance export failed")
	errStage      = errors.New("unsupported telemetry stage")
	errTiming     = errors.New("invalid telemetry span timing")
)

const (
	velaRepository   = "ch55secake/vela"
	caelumRepository = "caelurium/caelum"
)

// ValidAlias reports whether value is an allowed Resonance project alias.
func ValidAlias(value string) bool { return aliasPattern.MatchString(value) }

// Session is the stable identity shared by spans from one trusted workflow run.
type Session struct {
	Project string
	SHA     string
	Task    string
	Release string
	Trace   [16]byte
	seed    string
}

// FromEnv returns the telemetry session only for an opted-in, trusted GitHub
// Actions context: main push/workflow_dispatch, plus strict vX.Y.Z tag
// push/workflow_dispatch for the allowlisted Vela and Caelum repositories.
func FromEnv(getenv func(string) string) (Session, bool) {
	if getenv == nil {
		getenv = os.Getenv
	}
	if getenv("GITHUB_ACTIONS") != "true" {
		return Session{}, false
	}
	switch getenv("GITHUB_EVENT_NAME") {
	case "push", "workflow_dispatch":
	default:
		return Session{}, false
	}
	if !trustedRef(getenv) {
		return Session{}, false
	}
	project := getenv(projectEnv)
	if !ValidAlias(project) {
		return Session{}, false
	}
	repoID := getenv("GITHUB_REPOSITORY_ID")
	runID := getenv("GITHUB_RUN_ID")
	attempt := getenv("GITHUB_RUN_ATTEMPT")
	if !positive(repoID) || !positive(runID) || !positive(attempt) {
		return Session{}, false
	}
	sha := getenv("GITHUB_SHA")
	if !commitPattern.MatchString(sha) {
		return Session{}, false
	}
	seed := repoID + ":" + runID + ":" + attempt
	task := digest("conflux", "task", seed)
	release := digest("conflux", "release", seed)
	traceHash := digest("conflux", "trace", seed)
	var trace [16]byte
	copy(trace[:], traceHash[:16])
	if zero(trace[:]) {
		trace[len(trace)-1] = 1
	}
	return Session{
		Project: project,
		SHA:     sha,
		Task:    hex.EncodeToString(task[:16]),
		Release: hex.EncodeToString(release[:16]),
		Trace:   trace,
		seed:    seed,
	}, true
}

// SpanID returns a stable, stage-distinct span ID for the session.
func (s Session) SpanID(stage string) [8]byte {
	hash := digest("conflux", "span", s.seed, stage)
	var id [8]byte
	copy(id[:], hash[:8])
	if zero(id[:]) {
		id[len(id)-1] = 1
	}
	return id
}

func trustedRef(getenv func(string) string) bool {
	ref := getenv("GITHUB_REF")
	if ref == "refs/heads/main" {
		return true
	}
	if !strings.HasPrefix(ref, "refs/tags/") {
		return false
	}
	repository := getenv("GITHUB_REPOSITORY")
	if repository != velaRepository && repository != caelumRepository {
		return false
	}
	return stableTag.MatchString(strings.TrimPrefix(ref, "refs/tags/"))
}

func positive(value string) bool {
	if value == "" {
		return false
	}
	n, err := strconv.ParseUint(value, 10, 64)
	return err == nil && n > 0
}

func zero(value []byte) bool {
	for _, b := range value {
		if b != 0 {
			return false
		}
	}
	return true
}

func digest(parts ...string) [32]byte {
	h := sha256.New()
	for _, part := range parts {
		_, _ = h.Write([]byte(part))
		_, _ = h.Write([]byte{0})
	}
	var out [32]byte
	copy(out[:], h.Sum(nil))
	return out
}

// Emitter sends one span per release stage. Zero values use the production
// endpoint, audience, timeout and process environment.
type Emitter struct {
	Getenv   func(string) string
	Client   *http.Client
	Endpoint string
	Audience string
	Timeout  time.Duration
}

// EmitStage reports delivery separately from the release outcome.
func EmitStage(ctx context.Context, stage, commit string, start, end time.Time, operationErr error) {
	defer func() { _ = recover() }()
	session, ok := FromEnv(nil)
	if !ok {
		return
	}
	if err := (Emitter{}).emit(ctx, session, stage, commit, start, end, operationErr); err != nil {
		// Only fixed diagnostics and HTTP status codes are returned.
		fmt.Fprintln(os.Stderr, "conflux: telemetry:", err)
		return
	}
	fmt.Fprintf(os.Stderr, "conflux: Resonance accepted %s span (release %.8s)\n", stage, session.Release)
}

// Emit exports one span when telemetry is enabled. It never follows redirects
// and never prints or returns credentials.
func (e Emitter) Emit(ctx context.Context, stage, commit string, start, end time.Time, operationErr error) error {
	session, ok := FromEnv(e.getenv)
	if !ok {
		return nil
	}
	return e.emit(ctx, session, stage, commit, start, end, operationErr)
}

func (e Emitter) emit(ctx context.Context, session Session, stage, commit string, start, end time.Time, operationErr error) error {
	switch stage {
	case "package", "publish", "promote":
	default:
		return errStage
	}
	if start.UnixNano() <= 0 || end.UnixNano() < start.UnixNano() {
		return errTiming
	}
	rawURL := e.getenv("ACTIONS_ID_TOKEN_REQUEST_URL")
	requestToken := e.getenv("ACTIONS_ID_TOKEN_REQUEST_TOKEN")
	if rawURL == "" || requestToken == "" || strings.ContainsAny(requestToken, " \t\r\n") {
		return errOIDC
	}
	if ctx == nil {
		ctx = context.Background()
	}
	ctx, cancel := context.WithTimeout(context.WithoutCancel(ctx), e.timeout())
	defer cancel()
	client := e.client()
	token, err := e.token(ctx, client, rawURL, requestToken)
	if err != nil {
		return err
	}
	since := time.Now()
	attrs := []attribute{
		textAttr("resonance.project", session.Project),
		textAttr("resonance.task", session.Task),
		textAttr("resonance.release", session.Release),
		textAttr("resonance.outcome", outcome(operationErr)),
	}
	if commit != "" && commit == session.SHA && commitPattern.MatchString(commit) {
		attrs = append(attrs, textAttr("resonance.commit", commit))
	}
	payload := encode(session, stage, start.UnixNano(), end.UnixNano(), attrs)
	return e.upload(ctx, client, token, payload, healthHeader(since, time.Now(), len(payload)))
}

// Each stage prepares one span, so its sole observation is also its p95.
func healthHeader(since, at time.Time, size int) string {
	const maxSafe = 1<<53 - 1
	start, end := since.UnixMilli(), at.UnixMilli()
	us := at.Sub(since).Microseconds()
	if start < 0 || end < start || end > maxSafe || us < 0 || us > maxSafe || size < 0 || int64(size) > maxSafe {
		return ""
	}
	// Fixed ASCII keys and four numbers of at most 16 digits fit in 160 bytes.
	var buf [160]byte
	b := append(buf[:0], `{"v":1,"at_ms":`...)
	b = strconv.AppendInt(b, end, 10)
	b = append(b, `,"since_ms":`...)
	b = strconv.AppendInt(b, start, 10)
	b = append(b, `,"samples":1,"p95_us":`...)
	b = strconv.AppendInt(b, us, 10)
	b = append(b, `,"bytes":`...)
	b = strconv.AppendInt(b, int64(size), 10)
	return string(append(b, '}'))
}

func (e Emitter) getenv(key string) string {
	if e.Getenv != nil {
		return e.Getenv(key)
	}
	return os.Getenv(key)
}

func (e Emitter) endpoint() string {
	if e.Endpoint != "" {
		return e.Endpoint
	}
	return Endpoint
}

func (e Emitter) audience() string {
	if e.Audience != "" {
		return e.Audience
	}
	return Audience
}

func (e Emitter) timeout() time.Duration {
	if e.Timeout > 0 {
		return e.Timeout
	}
	return defaultTimeout
}

func (e Emitter) client() *http.Client {
	base := e.Client
	if base == nil {
		base = &http.Client{}
	}
	client := *base
	client.Timeout = e.timeout()
	client.CheckRedirect = func(*http.Request, []*http.Request) error {
		return http.ErrUseLastResponse
	}
	return &client
}

func (e Emitter) token(ctx context.Context, client *http.Client, rawURL, requestToken string) (string, error) {
	u, err := url.Parse(rawURL)
	if err != nil || u.Scheme == "" || u.Host == "" {
		return "", errOIDC
	}
	query := u.Query()
	query.Set("audience", e.audience())
	u.RawQuery = query.Encode()
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, u.String(), nil)
	if err != nil {
		return "", errOIDC
	}
	req.Header.Set("Authorization", "Bearer "+requestToken)
	req.Header.Set("Accept", "application/json")
	res, err := client.Do(req)
	if err != nil {
		return "", errToken
	}
	defer func() { _ = res.Body.Close() }()
	if res.StatusCode != http.StatusOK {
		_, _ = io.Copy(io.Discard, io.LimitReader(res.Body, maxBody))
		return "", fmt.Errorf("%w: HTTP %d", errToken, res.StatusCode)
	}
	var body struct {
		Value string `json:"value"`
	}
	if err := json.NewDecoder(io.LimitReader(res.Body, maxBody)).Decode(&body); err != nil {
		return "", errToken
	}
	if body.Value == "" || strings.ContainsAny(body.Value, " \t\r\n") {
		return "", errToken
	}
	return body.Value, nil
}

func (e Emitter) upload(ctx context.Context, client *http.Client, token string, payload []byte, health string) error {
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, e.endpoint(), bytes.NewReader(payload))
	if err != nil {
		return errUpload
	}
	req.Header.Set("Authorization", "Bearer "+token)
	req.Header.Set("Content-Type", "application/x-protobuf")
	if health != "" {
		req.Header.Set("X-Resonance-Health", health)
	}
	res, err := client.Do(req)
	if err != nil {
		return errUpload
	}
	defer func() { _ = res.Body.Close() }()
	if res.StatusCode != http.StatusOK {
		return fmt.Errorf("%w: HTTP %d", errUpload, res.StatusCode)
	}
	// Resonance acknowledges committed batches with an empty protobuf.
	n, err := io.Copy(io.Discard, io.LimitReader(res.Body, 1))
	if err != nil || n != 0 || res.Header.Get("Content-Type") != "application/x-protobuf" {
		return errUpload
	}
	return nil
}

func outcome(err error) string {
	if err == nil {
		return "success"
	}
	if errors.Is(err, context.DeadlineExceeded) {
		return "timeout"
	}
	if errors.Is(err, context.Canceled) {
		return "cancelled"
	}
	return "failure"
}

type attribute struct {
	key   string
	text  string
	value int64
	isInt bool
}

func textAttr(key, value string) attribute { return attribute{key: key, text: value} }
func intAttr(key string, value int64) attribute {
	return attribute{key: key, value: value, isInt: true}
}

func encode(session Session, name string, start, end int64, attrs []attribute) []byte {
	span := appendBytes(nil, 1, session.Trace[:])
	spanID := session.SpanID(name)
	span = appendBytes(span, 2, spanID[:])
	span = appendString(span, 5, name)
	span = appendFixed64(span, 7, uint64(start))
	span = appendFixed64(span, 8, uint64(end))
	for _, attr := range attrs {
		span = appendBytes(span, 9, encodeKV(attr))
	}
	scope := appendBytes(nil, 2, span)
	resource := appendBytes(nil, 1, encodeKV(textAttr("service.name", "conflux")))
	resource = appendBytes(resource, 1, encodeKV(intAttr("resonance.version", 1)))
	resourceSpans := appendBytes(nil, 1, resource)
	resourceSpans = appendBytes(resourceSpans, 2, scope)
	return appendBytes(nil, 1, resourceSpans)
}

func encodeKV(attr attribute) []byte {
	out := appendString(nil, 1, attr.key)
	if attr.isInt {
		value := appendTag(nil, 3, 0)
		value = appendUvarint(value, uint64(attr.value))
		return appendBytes(out, 2, value)
	}
	value := appendString(nil, 1, attr.text)
	return appendBytes(out, 2, value)
}

func appendTag(out []byte, field, wire int) []byte {
	return appendUvarint(out, uint64(field<<3|wire))
}

func appendUvarint(out []byte, value uint64) []byte {
	for value >= 0x80 {
		out = append(out, byte(value)|0x80)
		value >>= 7
	}
	return append(out, byte(value))
}

func appendBytes(out []byte, field int, value []byte) []byte {
	out = appendTag(out, field, 2)
	out = appendUvarint(out, uint64(len(value)))
	return append(out, value...)
}

func appendString(out []byte, field int, value string) []byte {
	return appendBytes(out, field, []byte(value))
}

func appendFixed64(out []byte, field int, value uint64) []byte {
	out = appendTag(out, field, 1)
	var buf [8]byte
	binary.LittleEndian.PutUint64(buf[:], value)
	return append(out, buf[:]...)
}
