// Package ai implements app.Explainer for Claude (ADR-0018). It is the only
// package allowed to reach the network (internal/archtest), and cmd/tun3s
// builds it only when AI is enabled and a key is available.
package ai

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"strings"

	"github.com/anthropics/anthropic-sdk-go/v2"
	"github.com/anthropics/anthropic-sdk-go/v2/option"

	"github.com/mmuhlariholdings/tun3s/internal/app"
)

// maxTokens bounds an answer; explanations are short, so this is room, not
// a target.
const maxTokens = 16000

// fallbackModels accept the server-side refusal fallback: when the model's
// safety classifiers decline a request, the API retries it on a model
// suited to the refusal category inside the same call.
var fallbackModels = map[string]bool{
	"claude-fable-5-2":  true,
	"claude-fable-5-1":  true,
	"claude-opus-5-5":   true,
	"claude-opus-5":     true,
	"claude-sonnet-5-5": true,
}

// Options configure a client. HTTPClient and BaseURL are for tests.
type Options struct {
	Model      string
	Key        string
	HTTPClient *http.Client
	BaseURL    string
}

// Claude explains through the Claude API.
type Claude struct {
	client anthropic.Client
	model  string
}

var _ app.Explainer = (*Claude)(nil)

// New builds a client. It opens no connection; requests happen only in
// Explain and Test.
func New(o Options) (*Claude, error) {
	if strings.TrimSpace(o.Key) == "" {
		return nil, app.ErrNoAIKey
	}
	if o.Model == "" {
		o.Model = app.DefaultAIModel
	}
	// tun3s finds the key itself (ADR-0018 §4), so the SDK's own lookup of
	// environment variables and profiles is turned off.
	opts := []option.RequestOption{option.WithoutEnvironmentDefaults(), option.WithAPIKey(o.Key)}
	if o.HTTPClient != nil {
		opts = append(opts, option.WithHTTPClient(o.HTTPClient))
	}
	if o.BaseURL != "" {
		opts = append(opts, option.WithBaseURL(o.BaseURL))
	}
	return &Claude{client: anthropic.NewClient(opts...), model: o.Model}, nil
}

// NewFor adapts New to app.AI.New.
func NewFor(cfg app.AIConfig, key string) (app.Explainer, error) {
	if cfg.Provider != "" && cfg.Provider != "claude" {
		return nil, fmt.Errorf("unknown AI provider %q", cfg.Provider)
	}
	return New(Options{Model: cfg.Model, Key: key})
}

// Explain sends the request's system prompt and message, and nothing else.
func (c *Claude) Explain(ctx context.Context, r app.AIRequest) (app.AIAnswer, error) {
	params := anthropic.BetaMessageNewParams{
		Model:     c.model,
		MaxTokens: maxTokens,
		System:    []anthropic.BetaTextBlockParam{{Text: r.System}},
		Messages:  []anthropic.BetaMessageParam{anthropic.NewBetaUserMessage(anthropic.NewBetaTextBlock(r.Prompt))},
	}
	if r.Schema != "" {
		params.OutputConfig.Format = anthropic.BetaJSONOutputFormatParam{Schema: json.RawMessage(r.Schema)}
	}
	if fallbackModels[c.model] {
		params.Betas = []anthropic.AnthropicBeta{anthropic.AnthropicBetaServerSideFallback2026_07_01}
		params.Fallbacks = anthropic.BetaFallbacksParamOfDefault()
	}
	msg, err := c.client.Beta.Messages.New(ctx, params)
	if err != nil {
		return app.AIAnswer{}, c.explainErr(err)
	}
	if msg.StopReason == anthropic.BetaStopReasonRefusal {
		why := "the model declined to answer this request"
		if e := strings.TrimSpace(msg.StopDetails.Explanation); e != "" {
			why += ": " + e
		}
		return app.AIAnswer{}, errors.New(why)
	}
	var b strings.Builder
	for _, block := range msg.Content {
		if t, ok := block.AsAny().(anthropic.BetaTextBlock); ok {
			b.WriteString(t.Text)
		}
	}
	text := strings.TrimSpace(b.String())
	if msg.StopReason == anthropic.BetaStopReasonMaxTokens {
		text += "\n\n(The answer was cut off at the length limit.)"
	}
	if text == "" {
		return app.AIAnswer{}, errors.New("the model returned no text")
	}
	model := msg.Model
	if model == "" {
		model = c.model
	}
	return app.AIAnswer{Text: text, Model: model}, nil
}

// Test looks the model up, which checks the key and the model name without
// sending any tune data.
func (c *Claude) Test(ctx context.Context) error {
	if _, err := c.client.Models.Get(ctx, c.model, anthropic.ModelGetParams{}); err != nil {
		return c.explainErr(err)
	}
	return nil
}

// explainErr turns API errors into sentences. The key is never part of
// them.
func (c *Claude) explainErr(err error) error {
	var apiErr *anthropic.Error
	if errors.As(err, &apiErr) {
		switch apiErr.StatusCode {
		case http.StatusUnauthorized:
			return errors.New("the key was refused (401): check ANTHROPIC_API_KEY or run tun3s ai key")
		case http.StatusForbidden:
			return errors.New("the key isn't allowed to do this (403)")
		case http.StatusNotFound:
			return fmt.Errorf("model %q wasn't found, or this key can't use it (404): set another with tun3s ai enable --model", c.model)
		case http.StatusTooManyRequests:
			return errors.New("rate limited by the API (429): try again in a minute")
		case http.StatusBadRequest:
			return fmt.Errorf("the API refused the request (400): %s", apiErr.Message)
		}
		return fmt.Errorf("the API answered %d: try again later", apiErr.StatusCode)
	}
	if errors.Is(err, context.Canceled) {
		return errors.New("cancelled")
	}
	return fmt.Errorf("couldn't reach the API: %w", err)
}
