// Package mailzeno is the official Go SDK for the MailZeno email API.
//
// Send transactional email with raw HTML/text or reusable templates,
// attachments, open/click tracking controls and idempotency support:
//
//	client, err := mailzeno.NewClient(os.Getenv("MAILZENO_API_KEY"))
//	if err != nil {
//		log.Fatal(err)
//	}
//	result, err := client.Emails.Send(ctx, mailzeno.SendEmailRequest{
//		From:    "Acme <hello@acme.com>",
//		To:      []string{"user@example.com"},
//		Subject: "Welcome to Acme",
//		HTML:    "<p>Thanks for signing up.</p>",
//	})
package mailzeno

import (
	"bytes"
	"context"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"io"
	"math/rand"
	"net/http"
	"strconv"
	"strings"
	"time"
)

// Version is the SDK version, also sent in the User-Agent header.
const Version = "0.1.1"

// DefaultBaseURL is the canonical MailZeno API base URL.
const DefaultBaseURL = "https://api.mailzeno.dev"

const (
	maxAttachments          = 5
	maxAttachmentTotalBytes = 3 * 1024 * 1024 // 3 MB total, decoded
	maxResponseBytes        = 1 << 20
	maxRetryAfter           = 30 * time.Second
)

// HTTPClient is the subset of *http.Client the SDK uses. Supply a custom
// implementation with WithHTTPClient, for example in tests.
type HTTPClient interface {
	Do(req *http.Request) (*http.Response, error)
}

// Client is a MailZeno API client. It is safe for concurrent use.
type Client struct {
	apiKey     string
	baseURL    string
	httpClient HTTPClient
	timeout    time.Duration
	maxRetries int
	retryDelay time.Duration

	// Emails groups email operations.
	Emails *EmailsService
}

// Option configures a Client.
type Option func(*Client)

// WithBaseURL overrides the API base URL (default DefaultBaseURL).
func WithBaseURL(baseURL string) Option {
	return func(c *Client) { c.baseURL = strings.TrimRight(baseURL, "/") }
}

// WithHTTPClient supplies a custom HTTP client.
func WithHTTPClient(h HTTPClient) Option {
	return func(c *Client) { c.httpClient = h }
}

// WithTimeout sets the per-request timeout (default 10s). Zero disables it.
func WithTimeout(timeout time.Duration) Option {
	return func(c *Client) { c.timeout = timeout }
}

// WithMaxRetries sets how many times a failed request is retried
// (default 2, so up to 3 attempts). Retries happen only on 5xx, 429 and
// network errors.
func WithMaxRetries(maxRetries int) Option {
	return func(c *Client) {
		if maxRetries < 0 {
			maxRetries = 0
		}
		c.maxRetries = maxRetries
	}
}

// WithRetryDelay sets the base delay between retries (default 500ms).
// The delay grows with each attempt and includes jitter.
func WithRetryDelay(delay time.Duration) Option {
	return func(c *Client) { c.retryDelay = delay }
}

// NewClient creates a MailZeno client with the given API key.
func NewClient(apiKey string, opts ...Option) (*Client, error) {
	if strings.TrimSpace(apiKey) == "" {
		return nil, &APIError{Message: "MailZeno API key is required"}
	}
	c := &Client{
		apiKey:     apiKey,
		baseURL:    DefaultBaseURL,
		httpClient: http.DefaultClient,
		timeout:    10 * time.Second,
		maxRetries: 2,
		retryDelay: 500 * time.Millisecond,
	}
	for _, opt := range opts {
		opt(c)
	}
	if c.baseURL == "" {
		return nil, &APIError{Message: "base URL is required"}
	}
	if c.httpClient == nil {
		return nil, &APIError{Message: "HTTP client is required"}
	}
	c.Emails = &EmailsService{client: c}
	return c, nil
}

// EmailsService groups email operations.
type EmailsService struct {
	client *Client
}

type wireAttachment struct {
	Filename    string `json:"filename"`
	Content     string `json:"content"`
	ContentType string `json:"contentType,omitempty"`
}

type wireRequest struct {
	From        string           `json:"from"`
	To          []string         `json:"to"`
	Subject     string           `json:"subject"`
	HTML        string           `json:"html,omitempty"`
	Text        string           `json:"text,omitempty"`
	TemplateID  string           `json:"templateId,omitempty"`
	TemplateKey string           `json:"templateKey,omitempty"`
	Variables   map[string]any   `json:"variables,omitempty"`
	Attachments []wireAttachment `json:"attachments,omitempty"`
	Tracking    *TrackingOptions `json:"tracking,omitempty"`
	SMTPID      string           `json:"smtpId,omitempty"`
}

func buildPayload(req SendEmailRequest) (wireRequest, error) {
	if strings.TrimSpace(req.From) == "" {
		return wireRequest{}, fmt.Errorf("mailzeno: from is required")
	}
	if len(req.To) == 0 {
		return wireRequest{}, fmt.Errorf("mailzeno: to is required")
	}
	for _, to := range req.To {
		if strings.TrimSpace(to) == "" {
			return wireRequest{}, fmt.Errorf("mailzeno: to must not contain empty recipients")
		}
	}
	if strings.TrimSpace(req.Subject) == "" {
		return wireRequest{}, fmt.Errorf("mailzeno: subject is required")
	}
	if req.TemplateID != "" && req.TemplateKey != "" {
		return wireRequest{}, fmt.Errorf("mailzeno: pass only one of templateId and templateKey")
	}
	templateMode := req.TemplateID != "" || req.TemplateKey != ""
	if templateMode && (req.HTML != "" || req.Text != "") {
		return wireRequest{}, fmt.Errorf("mailzeno: html/text cannot be combined with a template")
	}
	if !templateMode && req.HTML == "" && req.Text == "" {
		return wireRequest{}, fmt.Errorf("mailzeno: one of html, text, templateId or templateKey is required")
	}
	if req.Variables != nil && !templateMode {
		return wireRequest{}, fmt.Errorf("mailzeno: variables can only be used with a template")
	}
	if req.Tracking != nil && req.Tracking.Disabled &&
		(req.Tracking.Opens != nil || req.Tracking.Clicks != nil) {
		return wireRequest{}, fmt.Errorf("mailzeno: tracking cannot be both disabled and configured")
	}

	payload := wireRequest{
		From:        req.From,
		To:          req.To,
		Subject:     req.Subject,
		HTML:        req.HTML,
		Text:        req.Text,
		TemplateID:  req.TemplateID,
		TemplateKey: req.TemplateKey,
		Variables:   req.Variables,
		Tracking:    req.Tracking,
		SMTPID:      req.SMTPID,
	}
	if len(req.Attachments) > 0 {
		attachments, err := buildAttachments(req.Attachments)
		if err != nil {
			return wireRequest{}, err
		}
		payload.Attachments = attachments
	}
	return payload, nil
}

func buildAttachments(attachments []Attachment) ([]wireAttachment, error) {
	if len(attachments) > maxAttachments {
		return nil, fmt.Errorf("mailzeno: at most %d attachments are allowed", maxAttachments)
	}
	built := make([]wireAttachment, 0, len(attachments))
	totalBytes := 0
	for _, attachment := range attachments {
		if strings.TrimSpace(attachment.Filename) == "" {
			return nil, fmt.Errorf("mailzeno: each attachment needs a filename")
		}
		if attachment.Content != nil && attachment.ContentBase64 != "" {
			return nil, fmt.Errorf("mailzeno: attachment %q: pass only one of content and contentBase64", attachment.Filename)
		}
		var encoded string
		var size int
		switch {
		case attachment.Content != nil:
			size = len(attachment.Content)
			encoded = base64.StdEncoding.EncodeToString(attachment.Content)
		case attachment.ContentBase64 != "":
			raw, err := base64.StdEncoding.DecodeString(attachment.ContentBase64)
			if err != nil {
				return nil, fmt.Errorf("mailzeno: attachment %q content is not valid base64", attachment.Filename)
			}
			size = len(raw)
			encoded = attachment.ContentBase64
		default:
			return nil, fmt.Errorf("mailzeno: attachment %q needs content", attachment.Filename)
		}
		totalBytes += size
		if totalBytes > maxAttachmentTotalBytes {
			return nil, fmt.Errorf("mailzeno: attachments exceed the 3 MB total limit")
		}
		built = append(built, wireAttachment{
			Filename:    attachment.Filename,
			Content:     encoded,
			ContentType: attachment.ContentType,
		})
	}
	return built, nil
}

// Send sends one email.
func (s *EmailsService) Send(ctx context.Context, req SendEmailRequest) (*SendEmailResponse, error) {
	payload, err := buildPayload(req)
	if err != nil {
		return nil, err
	}
	body, err := json.Marshal(payload)
	if err != nil {
		return nil, fmt.Errorf("mailzeno: encode request: %w", err)
	}
	return s.client.do(ctx, body, req.IdempotencyKey)
}

func (c *Client) do(ctx context.Context, body []byte, idempotencyKey string) (*SendEmailResponse, error) {
	url := c.baseURL + "/v1/emails"
	var lastErr error
	for attempt := 0; attempt <= c.maxRetries; attempt++ {
		result, retryAfter, retryable, err := c.attempt(ctx, url, body, idempotencyKey)
		if err == nil {
			return result, nil
		}
		lastErr = err
		if !retryable || attempt == c.maxRetries {
			return nil, err
		}
		if err := sleep(ctx, c.retryWait(retryAfter, attempt)); err != nil {
			return nil, err
		}
	}
	return nil, lastErr
}

// attempt performs one HTTP request. It reports whether a failure is
// retryable and any Retry-After hint from a 429 response.
func (c *Client) attempt(ctx context.Context, url string, body []byte, idempotencyKey string) (*SendEmailResponse, time.Duration, bool, error) {
	reqCtx := ctx
	cancel := func() {}
	if c.timeout > 0 {
		reqCtx, cancel = context.WithTimeout(ctx, c.timeout)
	}
	defer cancel()

	httpReq, err := http.NewRequestWithContext(reqCtx, http.MethodPost, url, bytes.NewReader(body))
	if err != nil {
		return nil, 0, false, fmt.Errorf("mailzeno: build request: %w", err)
	}
	httpReq.Header.Set("Authorization", "Bearer "+c.apiKey)
	httpReq.Header.Set("Content-Type", "application/json")
	httpReq.Header.Set("User-Agent", "mailzeno-go/"+Version)
	if idempotencyKey != "" {
		httpReq.Header.Set("Idempotency-Key", idempotencyKey)
	}

	resp, err := c.httpClient.Do(httpReq)
	if err != nil {
		if ctx.Err() != nil {
			return nil, 0, false, ctx.Err()
		}
		return nil, 0, true, fmt.Errorf("mailzeno: network error: %w", err)
	}
	defer resp.Body.Close()

	raw, err := io.ReadAll(io.LimitReader(resp.Body, maxResponseBytes))
	if err != nil {
		return nil, 0, true, fmt.Errorf("mailzeno: read response: %w", err)
	}

	if resp.StatusCode >= 200 && resp.StatusCode < 300 {
		result := &SendEmailResponse{Success: true, Raw: json.RawMessage(raw)}
		// Best effort: a 2xx with an unexpected body still counts as sent,
		// and Raw preserves whatever the API returned.
		_ = json.Unmarshal(raw, result)
		result.Raw = json.RawMessage(raw)
		return result, 0, false, nil
	}

	apiErr := &APIError{
		Message:    "MailZeno API request failed",
		StatusCode: resp.StatusCode,
		RequestID:  resp.Header.Get("x-request-id"),
	}
	var errBody struct {
		Error string `json:"error"`
		Code  string `json:"code"`
	}
	if json.Unmarshal(raw, &errBody) == nil {
		if errBody.Error != "" {
			apiErr.Message = errBody.Error
		}
		apiErr.Code = errBody.Code
	}
	retryable := resp.StatusCode >= 500 || resp.StatusCode == http.StatusTooManyRequests
	var retryAfter time.Duration
	if resp.StatusCode == http.StatusTooManyRequests {
		retryAfter = parseRetryAfter(resp.Header.Get("Retry-After"), time.Now())
	}
	return nil, retryAfter, retryable, apiErr
}

func (c *Client) retryWait(retryAfter time.Duration, attempt int) time.Duration {
	if retryAfter > 0 {
		if retryAfter > maxRetryAfter {
			return maxRetryAfter
		}
		return retryAfter
	}
	wait := c.retryDelay * time.Duration(attempt+1)
	wait += time.Duration(rand.Intn(200)) * time.Millisecond
	return wait
}

func parseRetryAfter(value string, now time.Time) time.Duration {
	value = strings.TrimSpace(value)
	if value == "" {
		return 0
	}
	if seconds, err := strconv.Atoi(value); err == nil {
		if seconds < 0 {
			return 0
		}
		return time.Duration(seconds) * time.Second
	}
	if when, err := http.ParseTime(value); err == nil {
		if d := when.Sub(now); d > 0 {
			return d
		}
	}
	return 0
}

func sleep(ctx context.Context, d time.Duration) error {
	if d <= 0 {
		select {
		case <-ctx.Done():
			return ctx.Err()
		default:
			return nil
		}
	}
	timer := time.NewTimer(d)
	defer timer.Stop()
	select {
	case <-ctx.Done():
		return ctx.Err()
	case <-timer.C:
		return nil
	}
}
