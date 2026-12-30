package mailzeno_test

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/Mailzeno/sdks/go"
)

func newTestClient(t *testing.T, url string, opts ...mailzeno.Option) *mailzeno.Client {
	t.Helper()
	opts = append([]mailzeno.Option{
		mailzeno.WithBaseURL(url),
		mailzeno.WithRetryDelay(time.Millisecond),
	}, opts...)
	client, err := mailzeno.NewClient("test-api-key", opts...)
	if err != nil {
		t.Fatalf("NewClient: %v", err)
	}
	return client
}

func rawRequest() mailzeno.SendEmailRequest {
	return mailzeno.SendEmailRequest{
		From:    "Acme <hello@acme.com>",
		To:      []string{"user@example.com"},
		Subject: "Welcome to Acme",
		HTML:    "<p>Thanks for signing up.</p>",
		Text:    "Thanks for signing up.",
	}
}

func TestSendRaw(t *testing.T) {
	var gotHeaders http.Header
	var gotBody map[string]any
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotHeaders = r.Header.Clone()
		if r.URL.Path != "/v1/emails" {
			t.Errorf("path = %s", r.URL.Path)
		}
		body, _ := io.ReadAll(r.Body)
		if err := json.Unmarshal(body, &gotBody); err != nil {
			t.Errorf("decode body: %v", err)
		}
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"success":true,"messageId":"msg_01JEXAMPLE","accepted":["user@example.com"],"rejected":[],"response":"250 OK"}`))
	}))
	defer server.Close()

	req := rawRequest()
	req.IdempotencyKey = "send-123"
	result, err := newTestClient(t, server.URL).Emails.Send(context.Background(), req)
	if err != nil {
		t.Fatalf("Send: %v", err)
	}
	if !result.Success || result.MessageID != "msg_01JEXAMPLE" || len(result.Accepted) != 1 {
		t.Fatalf("unexpected result: %+v", result)
	}
	if len(result.Raw) == 0 {
		t.Fatal("Raw body not preserved")
	}
	if got := gotHeaders.Get("Authorization"); got != "Bearer test-api-key" {
		t.Errorf("Authorization = %q", got)
	}
	if got := gotHeaders.Get("Idempotency-Key"); got != "send-123" {
		t.Errorf("Idempotency-Key = %q", got)
	}
	if got := gotHeaders.Get("User-Agent"); got != "mailzeno-go/"+mailzeno.Version {
		t.Errorf("User-Agent = %q", got)
	}
	if gotBody["from"] != "Acme <hello@acme.com>" || gotBody["html"] != "<p>Thanks for signing up.</p>" {
		t.Errorf("unexpected payload: %v", gotBody)
	}
}

func TestSendTemplateWithAttachmentAndTrackingOff(t *testing.T) {
	var gotBody map[string]any
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		body, _ := io.ReadAll(r.Body)
		_ = json.Unmarshal(body, &gotBody)
		_, _ = w.Write([]byte(`{"success":true,"messageId":"msg_2"}`))
	}))
	defer server.Close()

	_, err := newTestClient(t, server.URL).Emails.Send(context.Background(), mailzeno.SendEmailRequest{
		From:        "Acme <hello@acme.com>",
		To:          []string{"user@example.com"},
		Subject:     "Your receipt",
		TemplateKey: "receipt",
		Variables:   map[string]any{"name": "Sam", "total": "$42.00"},
		Tracking:    mailzeno.DisableTracking(),
		Attachments: []mailzeno.Attachment{
			{Filename: "receipt.txt", Content: []byte("hello"), ContentType: "text/plain"},
			{Filename: "note.txt", ContentBase64: base64.StdEncoding.EncodeToString([]byte("note"))},
		},
	})
	if err != nil {
		t.Fatalf("Send: %v", err)
	}
	if gotBody["templateKey"] != "receipt" || gotBody["tracking"] != false {
		t.Errorf("unexpected payload: %v", gotBody)
	}
	attachments, ok := gotBody["attachments"].([]any)
	if !ok || len(attachments) != 2 {
		t.Fatalf("attachments = %v", gotBody["attachments"])
	}
	first := attachments[0].(map[string]any)
	if first["content"] != base64.StdEncoding.EncodeToString([]byte("hello")) || first["contentType"] != "text/plain" {
		t.Errorf("first attachment = %v", first)
	}
}

func TestSendTrackingOptionsObject(t *testing.T) {
	var raw string
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		body, _ := io.ReadAll(r.Body)
		raw = string(body)
		_, _ = w.Write([]byte(`{"success":true}`))
	}))
	defer server.Close()

	req := rawRequest()
	req.Tracking = &mailzeno.TrackingOptions{Opens: mailzeno.Bool(false), Clicks: mailzeno.Bool(true)}
	if _, err := newTestClient(t, server.URL).Emails.Send(context.Background(), req); err != nil {
		t.Fatalf("Send: %v", err)
	}
	if !strings.Contains(raw, `"tracking":{"clicks":true,"opens":false}`) {
		t.Errorf("payload = %s", raw)
	}
}

func TestValidation(t *testing.T) {
	var calls atomic.Int32
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		calls.Add(1)
		_, _ = w.Write([]byte(`{"success":true}`))
	}))
	defer server.Close()
	client := newTestClient(t, server.URL)

	cases := map[string]func(*mailzeno.SendEmailRequest){
		"missing from":    func(r *mailzeno.SendEmailRequest) { r.From = "" },
		"missing to":      func(r *mailzeno.SendEmailRequest) { r.To = nil },
		"missing subject": func(r *mailzeno.SendEmailRequest) { r.Subject = "" },
		"no body":         func(r *mailzeno.SendEmailRequest) { r.HTML, r.Text = "", "" },
		"template with html": func(r *mailzeno.SendEmailRequest) {
			r.TemplateKey = "receipt"
		},
		"both template selectors": func(r *mailzeno.SendEmailRequest) {
			r.HTML, r.Text = "", ""
			r.TemplateID, r.TemplateKey = "id", "key"
		},
		"variables without template": func(r *mailzeno.SendEmailRequest) {
			r.Variables = map[string]any{"name": "Sam"}
		},
		"too many attachments": func(r *mailzeno.SendEmailRequest) {
			for i := 0; i < 6; i++ {
				r.Attachments = append(r.Attachments, mailzeno.Attachment{Filename: "a.txt", Content: []byte("x")})
			}
		},
		"invalid base64": func(r *mailzeno.SendEmailRequest) {
			r.Attachments = []mailzeno.Attachment{{Filename: "a.txt", ContentBase64: "!!!"}}
		},
		"attachments over total limit": func(r *mailzeno.SendEmailRequest) {
			twoMB := make([]byte, 2*1024*1024)
			r.Attachments = []mailzeno.Attachment{
				{Filename: "a.bin", Content: twoMB},
				{Filename: "b.bin", Content: twoMB},
			}
		},
	}
	for name, mutate := range cases {
		req := rawRequest()
		mutate(&req)
		if _, err := client.Emails.Send(context.Background(), req); err == nil {
			t.Errorf("%s: expected validation error", name)
		}
	}
	if calls.Load() != 0 {
		t.Fatalf("validation failures must not call the API, got %d calls", calls.Load())
	}
}

func TestAttachmentsWithinTotalLimit(t *testing.T) {
	var calls atomic.Int32
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		calls.Add(1)
		_, _ = w.Write([]byte(`{"success":true}`))
	}))
	defer server.Close()
	client := newTestClient(t, server.URL)
	oneMB := make([]byte, 1024*1024)
	req := rawRequest()
	req.Attachments = []mailzeno.Attachment{
		{Filename: "a.bin", Content: oneMB},
		{Filename: "b.bin", Content: oneMB},
	}
	if _, err := client.Emails.Send(context.Background(), req); err != nil {
		t.Fatalf("attachments within the total limit should pass: %v", err)
	}
	if calls.Load() != 1 {
		t.Fatalf("expected one API call, got %d", calls.Load())
	}
}

func TestAPIErrorNoRetryOn4xx(t *testing.T) {
	var calls atomic.Int32
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		calls.Add(1)
		w.Header().Set("x-request-id", "req_123")
		w.WriteHeader(http.StatusUnauthorized)
		_, _ = w.Write([]byte(`{"error":"Invalid API key","code":"unauthorized"}`))
	}))
	defer server.Close()

	_, err := newTestClient(t, server.URL).Emails.Send(context.Background(), rawRequest())
	var apiErr *mailzeno.APIError
	if !errors.As(err, &apiErr) {
		t.Fatalf("expected *APIError, got %T: %v", err, err)
	}
	if apiErr.StatusCode != 401 || apiErr.Code != "unauthorized" || apiErr.RequestID != "req_123" || apiErr.Message != "Invalid API key" {
		t.Fatalf("unexpected APIError: %+v", apiErr)
	}
	if calls.Load() != 1 {
		t.Fatalf("4xx must not retry, got %d calls", calls.Load())
	}
}

func TestRetryOn5xxThenSuccess(t *testing.T) {
	var calls atomic.Int32
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if calls.Add(1) < 3 {
			w.WriteHeader(http.StatusInternalServerError)
			_, _ = w.Write([]byte(`{"error":"boom"}`))
			return
		}
		_, _ = w.Write([]byte(`{"success":true,"messageId":"msg_retry"}`))
	}))
	defer server.Close()

	result, err := newTestClient(t, server.URL).Emails.Send(context.Background(), rawRequest())
	if err != nil {
		t.Fatalf("Send: %v", err)
	}
	if result.MessageID != "msg_retry" || calls.Load() != 3 {
		t.Fatalf("result=%+v calls=%d", result, calls.Load())
	}
}

func TestRetryOn429RespectsRetryAfter(t *testing.T) {
	var calls atomic.Int32
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if calls.Add(1) == 1 {
			w.Header().Set("Retry-After", "1")
			w.WriteHeader(http.StatusTooManyRequests)
			_, _ = w.Write([]byte(`{"error":"slow down","code":"rate_limited"}`))
			return
		}
		_, _ = w.Write([]byte(`{"success":true}`))
	}))
	defer server.Close()

	start := time.Now()
	if _, err := newTestClient(t, server.URL).Emails.Send(context.Background(), rawRequest()); err != nil {
		t.Fatalf("Send: %v", err)
	}
	if elapsed := time.Since(start); elapsed < time.Second {
		t.Fatalf("Retry-After not respected, waited %v", elapsed)
	}
	if calls.Load() != 2 {
		t.Fatalf("calls = %d", calls.Load())
	}
}

type flakyTransport struct {
	calls atomic.Int32
}

func (f *flakyTransport) RoundTrip(req *http.Request) (*http.Response, error) {
	if f.calls.Add(1) == 1 {
		return nil, errors.New("connection reset")
	}
	return &http.Response{
		StatusCode: http.StatusOK,
		Header:     make(http.Header),
		Body:       io.NopCloser(strings.NewReader(`{"success":true,"messageId":"msg_net"}`)),
		Request:    req,
	}, nil
}

func TestRetryOnNetworkError(t *testing.T) {
	transport := &flakyTransport{}
	client := newTestClient(t, "https://api.mailzeno.dev",
		mailzeno.WithHTTPClient(&http.Client{Transport: transport}))
	result, err := client.Emails.Send(context.Background(), rawRequest())
	if err != nil {
		t.Fatalf("Send: %v", err)
	}
	if result.MessageID != "msg_net" || transport.calls.Load() != 2 {
		t.Fatalf("result=%+v calls=%d", result, transport.calls.Load())
	}
}

func TestContextCancel(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		<-r.Context().Done()
	}))
	defer server.Close()

	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	_, err := newTestClient(t, server.URL).Emails.Send(ctx, rawRequest())
	if !errors.Is(err, context.Canceled) {
		t.Fatalf("expected context.Canceled, got %v", err)
	}
}

func TestNewClientRequiresAPIKey(t *testing.T) {
	if _, err := mailzeno.NewClient(""); err == nil {
		t.Fatal("expected error for empty API key")
	}
}
