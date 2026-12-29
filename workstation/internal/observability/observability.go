// Package observability records durable phase, step and child spans for e2e runs.
package observability

import (
	"bufio"
	"context"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"net/url"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"time"
)

type spanContextKey struct{}

type spanScope struct {
	rec    *Recorder
	spanID string
}

// Recorder writes durable span and run metadata records when OBSERVABILITY_RECORD_DIR is set.
type Recorder struct {
	enabled bool
	dir     string
	label   string
	runID   string
	traceID string
	phase   string
	mu      sync.Mutex
	spans   *os.File
}

// New creates a Recorder for the given phase label. Recording is a no-op when
// OBSERVABILITY_RECORD_DIR is unset.
func New(label string) *Recorder {
	dir := os.Getenv("OBSERVABILITY_RECORD_DIR")
	if dir == "" {
		return &Recorder{}
	}
	// #nosec G301,G703 -- observability records are owned by the e2e harness
	if err := os.MkdirAll(filepath.Join(dir, "logs"), 0o755); err != nil {
		return &Recorder{}
	}
	path := filepath.Join(dir, "spans.jsonl")
	// #nosec G302,G304,G703 -- span records are readable by the e2e collector
	file, err := os.OpenFile(path, os.O_CREATE|os.O_APPEND|os.O_WRONLY, 0o644)
	if err != nil {
		return &Recorder{}
	}
	r := &Recorder{
		enabled: true,
		dir:     dir,
		label:   label,
		runID:   os.Getenv("OBSERVABILITY_RUN_ID"),
		traceID: RandomHex(16),
		phase:   strings.TrimSuffix(filepath.Base(label), ".sh"),
		spans:   file,
	}
	r.writeRun()
	return r
}

// Close flushes and closes the underlying span file.
func (r *Recorder) Close() {
	if r == nil || r.spans == nil {
		return
	}
	_ = r.spans.Close()
}

func (r *Recorder) writeRun() {
	meta := map[string]string{
		"run_id":       r.runID,
		"timestamp":    time.Now().UTC().Format(time.RFC3339),
		"git_sha":      os.Getenv("OBSERVABILITY_GIT_SHA"),
		"git_branch":   os.Getenv("OBSERVABILITY_GIT_BRANCH"),
		"vm_name":      os.Getenv("OBSERVABILITY_VM_NAME"),
		"ubuntu_image": os.Getenv("OBSERVABILITY_IMAGE"),
	}
	data, err := json.Marshal(meta)
	if err == nil {
		// #nosec G306 -- run metadata is read by the e2e collector
		_ = os.WriteFile(filepath.Join(r.dir, "run.json"), append(data, '\n'), 0o644)
	}
}

// PhaseBegin captures the phase start timestamp.
func (r *Recorder) PhaseBegin() time.Time {
	return time.Now()
}

// PhaseEnd emits the root phase span.
func (r *Recorder) PhaseEnd(start time.Time, status int) {
	if !r.active() {
		return
	}
	r.emit(spanParams{
		spanID: RandomHex(8),
		kind:   "phase",
		name:   r.label,
		start:  start,
		end:    time.Now(),
		status: status,
		attrs:  []attribute{},
	})
}

// StepBegin prepares a step's log file and returns a context carrying the step span ID.
func (r *Recorder) StepBegin(ctx context.Context, _ string) (context.Context, string) {
	if !r.active() {
		return ctx, ""
	}
	stepID := RandomHex(8)
	logPath := filepath.Join(r.dir, "logs", stepID+".log")
	// #nosec G304 -- logPath is under the harness-owned record directory
	if file, err := os.Create(logPath); err == nil {
		_ = file.Close()
	}
	return context.WithValue(ctx, spanContextKey{}, spanScope{rec: r, spanID: stepID}), stepID
}

// StepEnd emits the step span with spanID matching StepBegin's child parent_span_id.
func (r *Recorder) StepEnd(label, spanID string, start time.Time, status int, netBefore int64) {
	if !r.active() {
		return
	}
	if spanID == "" {
		spanID = RandomHex(8)
	}
	r.emit(spanParams{
		spanID: spanID,
		kind:   "step",
		name:   label,
		start:  start,
		end:    time.Now(),
		status: status,
		logRef: "logs/" + spanID + ".log",
		attrs: []attribute{
			strAttr("app", label),
			strAttr("phase", r.phase),
			strAttr("run_id", r.runID),
			intAttr("exit_code", int64(status)),
			intAttr("bytes_net_approx", r.NetBytes()-netBefore),
			intAttr("bytes_disk_approx", 0),
		},
	})
}

// ObserveFetch runs fn and records a download child span when ctx carries an active Recorder.
func ObserveFetch(ctx context.Context, name, rawURL string, fn func() ([]byte, error)) ([]byte, error) {
	scope, ok := ctx.Value(spanContextKey{}).(spanScope)
	if !ok || !scope.rec.active() {
		return fn()
	}
	start := time.Now()
	data, err := fn()
	end := time.Now()
	status := 0
	if err != nil {
		status = 1
	}
	host := urlHost(rawURL)
	scope.rec.emit(spanParams{
		spanID:       RandomHex(8),
		parentSpanID: scope.spanID,
		kind:         "download",
		name:         name,
		start:        start,
		end:          end,
		status:       status,
		urlHost:      host,
		attrs:        childAttrs(host, int64(len(data)), "direct"),
	})
	return data, err
}

// ObserveCommand runs fn and records a download or package-manager child span when
// args matches an observed command and ctx carries an active Recorder.
func ObserveCommand(ctx context.Context, args []string, fn func() error) error {
	scope, ok := ctx.Value(spanContextKey{}).(spanScope)
	kind, name, mode, tracked := classifyCommand(args)
	if !ok || !scope.rec.active() || !tracked {
		return fn()
	}
	start := time.Now()
	netBefore := scope.rec.NetBytes()
	err := fn()
	end := time.Now()
	netAfter := scope.rec.NetBytes()
	status := 0
	if err != nil {
		status = 1
	}
	host := firstURLHost(args)
	scope.rec.emit(spanParams{
		spanID:       RandomHex(8),
		parentSpanID: scope.spanID,
		kind:         kind,
		name:         name,
		start:        start,
		end:          end,
		status:       status,
		urlHost:      host,
		attrs:        childAttrs(host, netAfter-netBefore, mode),
	})
	return err
}

func (r *Recorder) active() bool {
	return r != nil && r.enabled && r.spans != nil
}

type attribute struct {
	Key   string         `json:"key"`
	Value attributeValue `json:"value"`
}

type attributeValue struct {
	StringValue *string `json:"stringValue,omitempty"`
	IntValue    *int64  `json:"intValue,omitempty"`
}

func strAttr(key, val string) attribute {
	return attribute{Key: key, Value: attributeValue{StringValue: &val}}
}

func intAttr(key string, val int64) attribute {
	return attribute{Key: key, Value: attributeValue{IntValue: &val}}
}

func childAttrs(host string, netBytes int64, mode string) []attribute {
	return []attribute{
		strAttr("url_host", host),
		intAttr("bytes_net_approx", netBytes),
		strAttr("download_and_install", mode),
	}
}

type spanParams struct {
	spanID       string
	parentSpanID string
	kind         string
	name         string
	start        time.Time
	end          time.Time
	status       int
	logRef       string
	urlHost      string
	attrs        []attribute
}

func (r *Recorder) emit(p spanParams) {
	state := "ok"
	if p.status != 0 {
		state = "error"
	}
	span := struct {
		TraceID      string      `json:"trace_id"`
		SpanID       string      `json:"span_id"`
		ParentSpanID string      `json:"parent_span_id"`
		Name         string      `json:"name"`
		Kind         string      `json:"kind"`
		Phase        string      `json:"phase"`
		StartNS      int64       `json:"start_ns"`
		EndNS        int64       `json:"end_ns"`
		DurationMS   int64       `json:"duration_ms"`
		Status       string      `json:"status"`
		ExitCode     int         `json:"exit_code"`
		LogRef       string      `json:"log_ref"`
		RunID        string      `json:"run_id"`
		Attributes   []attribute `json:"attributes"`
		URLHost      string      `json:"url_host,omitempty"`
	}{
		TraceID:      r.traceID,
		SpanID:       p.spanID,
		ParentSpanID: p.parentSpanID,
		Name:         p.name,
		Kind:         p.kind,
		Phase:        r.phase,
		StartNS:      p.start.UnixNano(),
		EndNS:        p.end.UnixNano(),
		DurationMS:   p.end.Sub(p.start).Milliseconds(),
		Status:       state,
		ExitCode:     p.status,
		LogRef:       p.logRef,
		RunID:        r.runID,
		Attributes:   p.attrs,
		URLHost:      p.urlHost,
	}
	data, err := json.Marshal(span)
	if err != nil {
		return
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	_, _ = r.spans.Write(append(data, '\n'))
}

// CommandResource returns the serialized machine resource required by args, or
// an empty string when the command needs no exclusive facility.
func CommandResource(args []string) string {
	kind, name, _, ok := classifyCommand(args)
	if !ok || kind != "package-manager" {
		return ""
	}
	// apt and apt-get share the same package database lock.
	if name == "apt-get" {
		return "apt"
	}
	return name
}

func classifyCommand(args []string) (kind, name, mode string, ok bool) {
	if len(args) == 0 {
		return "", "", "", false
	}
	if args[0] == "sudo" {
		if len(args) < 2 {
			return "", "", "", false
		}
		switch args[1] {
		case "apt", "apt-get", "snap", "flatpak":
			return "package-manager", args[1], "bundled", true
		case "curl", "wget", "git":
			return "download", args[1], "direct", true
		default:
			return "", "", "", false
		}
	}
	switch args[0] {
	case "curl", "wget", "git":
		return "download", args[0], "direct", true
	default:
		return "", "", "", false
	}
}

func firstURLHost(args []string) string {
	for _, arg := range args {
		if strings.HasPrefix(arg, "http://") || strings.HasPrefix(arg, "https://") {
			return urlHost(arg)
		}
	}
	return ""
}

func urlHost(rawURL string) string {
	u, err := url.Parse(rawURL)
	if err != nil {
		return ""
	}
	return u.Hostname()
}

// RandomHex returns a hex string from n random bytes, falling back to zeros.
func RandomHex(n int) string {
	b := make([]byte, n)
	if _, err := rand.Read(b); err == nil {
		return hex.EncodeToString(b)
	}
	return strings.Repeat("0", n*2)
}

// NetBytes returns the sum of receive and transmit bytes across network interfaces.
//
//nolint:revive // the /proc/net/dev format needs these guards
func (r *Recorder) NetBytes() int64 {
	path := os.Getenv("OBSERVABILITY_E2E_NET_DEV")
	if path == "" {
		path = "/proc/net/dev"
	}
	// #nosec G304,G703 -- path is /proc/net/dev or the test harness override
	file, err := os.Open(path)
	if err != nil {
		return 0
	}
	defer func() { _ = file.Close() }()
	var total int64
	scanner := bufio.NewScanner(file)
	for scanner.Scan() {
		fields := strings.Fields(scanner.Text())
		if len(fields) < 10 || !strings.Contains(fields[0], ":") {
			continue
		}
		receive, err1 := strconv.ParseInt(fields[1], 10, 64)
		transmit, err2 := strconv.ParseInt(fields[9], 10, 64)
		if err1 == nil && err2 == nil {
			total += receive + transmit
		}
	}
	return total
}
