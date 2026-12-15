package ai

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"strings"
	"testing"

	"github.com/mmuhlariholdings/tun3s/internal/app"
)

// fakeAPI answers requests in memory and records them.
type fakeAPI struct {
	status int
	body   string
	reqs   []*http.Request
	bodies []string
}

func (f *fakeAPI) RoundTrip(r *http.Request) (*http.Response, error) {
	var b []byte
	if r.Body != nil {
		b, _ = io.ReadAll(r.Body)
	}
	f.reqs = append(f.reqs, r)
	f.bodies = append(f.bodies, string(b))
	return &http.Response{
		StatusCode: f.status,
		Header:     http.Header{"Content-Type": {"application/json"}},
		Body:       io.NopCloser(bytes.NewBufferString(f.body)),
		Request:    r,
	}, nil
}

func client(t *testing.T, f *fakeAPI, model string) *Claude {
	t.Helper()
	c, err := New(Options{Model: model, Key: "sk-test", HTTPClient: &http.Client{Transport: f}, BaseURL: "http://api.invalid"})
	if err != nil {
		t.Fatal(err)
	}
	return c
}

const okBody = `{"id":"msg_1","type":"message","role":"assistant","model":"claude-opus-5-5","content":[{"type":"text","text":"It raises boost."}],"stop_reason":"end_turn","usage":{"input_tokens":1,"output_tokens":1}}`

func TestExplainSendsExactlyThePreview(t *testing.T) {
	f := &fakeAPI{status: 200, body: okBody}
	c := client(t, f, "claude-opus-5-5")
	req := app.AIRequest{Title: "not sent", System: "You explain.", Prompt: "Parameter: Boost limit\nStock: 300 hPa"}
	ans, err := c.Explain(context.Background(), req)
	if err != nil {
		t.Fatal(err)
	}
	if ans.Text != "It raises boost." || ans.Model != "claude-opus-5-5" {
		t.Errorf("answer = %+v", ans)
	}
	if len(f.reqs) != 1 {
		t.Fatalf("%d requests", len(f.reqs))
	}
	r := f.reqs[0]
	if r.URL.Path != "/v1/messages" || r.Header.Get("Authorization") != "Bearer sk-test" {
		t.Errorf("request %s, key header %q", r.URL.Path, r.Header.Get("Authorization"))
	}
	if !strings.Contains(r.Header.Get("Anthropic-Beta"), "server-side-fallback-2026-07-01") {
		t.Errorf("beta = %q", r.Header.Get("Anthropic-Beta"))
	}
	var sent struct {
		Model     string `json:"model"`
		Fallbacks any    `json:"fallbacks"`
		System    []struct {
			Text string `json:"text"`
		} `json:"system"`
		Messages []struct {
			Role    string `json:"role"`
			Content []struct {
				Text string `json:"text"`
			} `json:"content"`
		} `json:"messages"`
	}
	if err := json.Unmarshal([]byte(f.bodies[0]), &sent); err != nil {
		t.Fatal(err)
	}
	if len(sent.System) != 1 || sent.System[0].Text != req.System {
		t.Errorf("system = %+v", sent.System)
	}
	if len(sent.Messages) != 1 || sent.Messages[0].Role != "user" || len(sent.Messages[0].Content) != 1 || sent.Messages[0].Content[0].Text != req.Prompt {
		t.Errorf("messages = %+v", sent.Messages)
	}
	if sent.Fallbacks != "default" || sent.Model != "claude-opus-5-5" {
		t.Errorf("model %q, fallbacks %v", sent.Model, sent.Fallbacks)
	}
	if strings.Contains(f.bodies[0], "not sent") {
		t.Error("the title was sent")
	}
	// Both texts of the preview are what went out, and nothing else.
	if !strings.Contains(req.Preview(), sent.System[0].Text) || !strings.Contains(req.Preview(), sent.Messages[0].Content[0].Text) {
		t.Error("the preview differs from what was sent")
	}

	if strings.Contains(f.bodies[0], "output_config") {
		t.Error("an output format was sent without a schema")
	}
	// A schema goes out as the output format.
	fs := &fakeAPI{status: 200, body: okBody}
	sreq := req
	sreq.Schema = `{"type":"object","properties":{"a":{"type":"string"}},"required":["a"],"additionalProperties":false}`
	if _, err := client(t, fs, "claude-opus-5-5").Explain(context.Background(), sreq); err != nil {
		t.Fatal(err)
	}
	var withSchema struct {
		OutputConfig struct {
			Format struct {
				Type   string          `json:"type"`
				Schema json.RawMessage `json:"schema"`
			} `json:"format"`
		} `json:"output_config"`
	}
	if err := json.Unmarshal([]byte(fs.bodies[0]), &withSchema); err != nil {
		t.Fatal(err)
	}
	if withSchema.OutputConfig.Format.Type != "json_schema" || !strings.Contains(string(withSchema.OutputConfig.Format.Schema), `"required":["a"]`) {
		t.Errorf("output format: %s", fs.bodies[0])
	}
	if !strings.Contains(sreq.Preview(), "answer format (JSON schema)") || !strings.Contains(sreq.Clipboard(), "Answer with JSON only") {
		t.Error("the schema isn't shown")
	}

	// Another model gets no fallback.
	f2 := &fakeAPI{status: 200, body: okBody}
	if _, err := client(t, f2, "claude-haiku-5-5").Explain(context.Background(), req); err != nil {
		t.Fatal(err)
	}
	if strings.Contains(f2.bodies[0], "fallbacks") || f2.reqs[0].Header.Get("Anthropic-Beta") != "" {
		t.Errorf("fallback sent for haiku: %s", f2.bodies[0])
	}
}

func TestExplainErrors(t *testing.T) {
	req := app.AIRequest{System: "s", Prompt: "p"}
	refusal := `{"id":"m","type":"message","role":"assistant","model":"claude-opus-5-5","content":[],"stop_reason":"refusal","stop_details":{"type":"refusal","category":null,"explanation":"not this"},"usage":{"input_tokens":1,"output_tokens":0}}`
	cut := strings.Replace(okBody, `"end_turn"`, `"max_tokens"`, 1)
	empty := strings.Replace(okBody, `[{"type":"text","text":"It raises boost."}]`, `[]`, 1)
	for name, tc := range map[string]struct {
		status int
		body   string
		want   string
	}{
		"refusal":   {200, refusal, "declined to answer this request: not this"},
		"empty":     {200, empty, "no text"},
		"401":       {401, `{"type":"error","error":{"type":"authentication_error","message":"bad key"}}`, "key was refused"},
		"403":       {403, `{"type":"error","error":{"type":"permission_error","message":"no"}}`, "isn't allowed"},
		"404":       {404, `{"type":"error","error":{"type":"not_found_error","message":"no model"}}`, "wasn't found"},
		"400":       {400, `{"type":"error","error":{"type":"invalid_request_error","message":"bad thing"}}`, "bad thing"},
		"429 later": {418, `{"type":"error","error":{"type":"x","message":"x"}}`, "answered 418"},
	} {
		f := &fakeAPI{status: tc.status, body: tc.body}
		_, err := client(t, f, "claude-opus-5-5").Explain(context.Background(), req)
		if err == nil || !strings.Contains(err.Error(), tc.want) {
			t.Errorf("%s: %v, want %q", name, err, tc.want)
		}
		if err != nil && strings.Contains(err.Error(), "sk-test") {
			t.Errorf("%s: the key leaked: %v", name, err)
		}
	}
	f := &fakeAPI{status: 200, body: cut}
	ans, err := client(t, f, "claude-opus-5-5").Explain(context.Background(), req)
	if err != nil || !strings.Contains(ans.Text, "cut off") {
		t.Errorf("max tokens: %+v %v", ans, err)
	}
}

func TestTestConnection(t *testing.T) {
	f := &fakeAPI{status: 200, body: `{"id":"claude-opus-5-5","type":"model","display_name":"Claude Opus 5.5","created_at":"2026-01-01T00:00:00Z"}`}
	if err := client(t, f, "claude-opus-5-5").Test(context.Background()); err != nil {
		t.Fatal(err)
	}
	if len(f.reqs) != 1 || f.reqs[0].URL.Path != "/v1/models/claude-opus-5-5" || f.reqs[0].Method != http.MethodGet {
		t.Errorf("requests: %v", f.reqs)
	}
	f = &fakeAPI{status: 404, body: `{"type":"error","error":{"type":"not_found_error","message":"no"}}`}
	if err := client(t, f, "nope").Test(context.Background()); err == nil || !strings.Contains(err.Error(), `"nope"`) {
		t.Errorf("unknown model: %v", err)
	}
}

// failing fails the test on any request.
type failing struct{ t *testing.T }

func (f failing) RoundTrip(r *http.Request) (*http.Response, error) {
	f.t.Errorf("a connection was attempted: %s %s", r.Method, r.URL)
	return nil, errors.New("no network in this test")
}

func TestNoKeyNoClient(t *testing.T) {
	saved := http.DefaultTransport
	http.DefaultTransport = failing{t}
	defer func() { http.DefaultTransport = saved }()
	t.Setenv("ANTHROPIC_API_KEY", "sk-from-env")
	if _, err := New(Options{}); !errors.Is(err, app.ErrNoAIKey) {
		t.Errorf("no key: %v", err)
	}
	if _, err := NewFor(app.AIConfig{Provider: "other"}, "k"); err == nil {
		t.Error("unknown provider accepted")
	}
	// Building a client opens no connection.
	if _, err := NewFor(app.AIConfig{Model: "m"}, "k"); err != nil {
		t.Fatal(err)
	}
}

func TestNetworkErrors(t *testing.T) {
	c, _ := New(Options{Key: "sk-test", HTTPClient: &http.Client{Transport: roundTripFunc(func(*http.Request) (*http.Response, error) {
		return nil, errors.New("dial refused")
	})}, BaseURL: "http://api.invalid"})
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if err := c.Test(ctx); err == nil || !strings.Contains(err.Error(), "cancelled") {
		t.Errorf("cancelled: %v", err)
	}
}

type roundTripFunc func(*http.Request) (*http.Response, error)

func (f roundTripFunc) RoundTrip(r *http.Request) (*http.Response, error) { return f(r) }
