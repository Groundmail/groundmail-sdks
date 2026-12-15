package groundmail_test

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	groundmail "github.com/Groundmail/groundmail-sdks/go"
)

func TestNewRequiresStxPrefix(t *testing.T) {
	if _, err := groundmail.New("bad"); err == nil {
		t.Fatal("expected error for invalid api key prefix")
	}
}

func TestSendsItsUserAgent(t *testing.T) {
	var got string
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		got = r.Header.Get("User-Agent")
		_ = json.NewEncoder(w).Encode(map[string]any{})
	}))
	defer server.Close()

	client, err := groundmail.NewClient("gm_test", server.URL, server.Client())
	if err != nil {
		t.Fatal(err)
	}

	if _, err := client.Request(http.MethodGet, "/domains", nil, nil); err != nil {
		t.Fatal(err)
	}
	if want := "groundmail-go/" + groundmail.Version + " go/"; !strings.HasPrefix(got, want) {
		t.Fatalf("User-Agent = %q, want prefix %q", got, want)
	}

	if _, err := client.Request(http.MethodGet, "/domains", nil, map[string]string{"User-Agent": "my-app/1.0"}); err != nil {
		t.Fatal(err)
	}
	if got != "my-app/1.0" {
		t.Fatalf("a caller's User-Agent should win, got %q", got)
	}
}

func TestEmailsSend(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/emails" || r.Method != http.MethodPost {
			t.Fatalf("unexpected request: %s %s", r.Method, r.URL.Path)
		}
		if got := r.Header.Get("Authorization"); got != "Bearer gm_test" {
			t.Fatalf("unexpected auth header: %q", got)
		}
		_ = json.NewEncoder(w).Encode(map[string]any{"id": "msg_1", "status": "sent"})
	}))
	defer server.Close()

	client, err := groundmail.NewClient("gm_test", server.URL, server.Client())
	if err != nil {
		t.Fatal(err)
	}

	result, err := client.Emails.Send(map[string]any{
		"from":    "a@example.com",
		"to":      "b@example.com",
		"subject": "Hi",
		"html":    "<p>Hi</p>",
	})
	if err != nil {
		t.Fatal(err)
	}
	if result["id"] != "msg_1" {
		t.Fatalf("unexpected result: %#v", result)
	}
}

func TestErrorResponse(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusUnauthorized)
		_ = json.NewEncoder(w).Encode(map[string]any{"error": map[string]any{"message": "Invalid API key"}})
	}))
	defer server.Close()

	client, err := groundmail.NewClient("gm_test", server.URL, server.Client())
	if err != nil {
		t.Fatal(err)
	}

	_, err = client.Emails.Send(map[string]any{
		"from":    "a@example.com",
		"to":      "b@example.com",
		"subject": "Hi",
		"html":    "<p>Hi</p>",
	})
	if err == nil {
		t.Fatal("expected error")
	}
	apiErr, ok := err.(*groundmail.Error)
	if !ok {
		t.Fatalf("expected *groundmail.Error, got %T", err)
	}
	if apiErr.Status != 401 || apiErr.Message != "Invalid API key" {
		t.Fatalf("unexpected error: %#v", apiErr)
	}
}

func TestValidate(t *testing.T) {
	var got map[string]any
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/validate" || r.Method != http.MethodPost {
			t.Fatalf("unexpected request: %s %s", r.Method, r.URL.Path)
		}
		if err := json.NewDecoder(r.Body).Decode(&got); err != nil {
			t.Fatal(err)
		}
		_ = json.NewEncoder(w).Encode(map[string]any{"email": "ada@gmial.com", "verdict": "invalid", "suggestion": "ada@gmail.com"})
	}))
	defer server.Close()

	client, err := groundmail.NewClient("gm_test", server.URL, server.Client())
	if err != nil {
		t.Fatal(err)
	}
	result, err := client.Validate("ada@gmial.com", nil)
	if err != nil {
		t.Fatal(err)
	}
	if result["verdict"] != "invalid" || result["suggestion"] != "ada@gmail.com" {
		t.Fatalf("unexpected result: %v", result)
	}
	if len(got) != 1 || got["email"] != "ada@gmial.com" {
		t.Fatalf("unexpected body: %v", got)
	}

	if _, err := client.Validate("ada@acme.com", &groundmail.ValidateOptions{MailboxCheck: true, Tenant: "cust_1"}); err != nil {
		t.Fatal(err)
	}
	if got["mailbox_check"] != true || got["tenant"] != "cust_1" {
		t.Fatalf("options not sent: %v", got)
	}
}

func TestValidateBatch(t *testing.T) {
	var got map[string]any
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/validate/batch" || r.Method != http.MethodPost {
			t.Fatalf("unexpected request: %s %s", r.Method, r.URL.Path)
		}
		if err := json.NewDecoder(r.Body).Decode(&got); err != nil {
			t.Fatal(err)
		}
		_ = json.NewEncoder(w).Encode(map[string]any{"data": []any{}})
	}))
	defer server.Close()

	client, err := groundmail.NewClient("gm_test", server.URL, server.Client())
	if err != nil {
		t.Fatal(err)
	}
	if _, err := client.ValidateBatch([]string{"a@acme.com", "b@acme.com"}, &groundmail.ValidateOptions{MailboxCheck: true}); err != nil {
		t.Fatal(err)
	}
	emails, _ := got["emails"].([]any)
	if len(emails) != 2 || emails[0] != "a@acme.com" || got["mailbox_check"] != true {
		t.Fatalf("unexpected body: %v", got)
	}
	if _, ok := got["tenant"]; ok {
		t.Fatalf("tenant should be left out when empty: %v", got)
	}
}

func TestValidateError(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusUnauthorized)
		_ = json.NewEncoder(w).Encode(map[string]any{"error": map[string]any{"message": "Invalid API key", "code": "unauthorized"}})
	}))
	defer server.Close()

	client, err := groundmail.NewClient("gm_test", server.URL, server.Client())
	if err != nil {
		t.Fatal(err)
	}
	if _, err := client.Validate("a@b.com", nil); err == nil {
		t.Fatal("expected an error for a 401")
	}
}

// listURIs records the raw request target of every request the client makes.
func listURIs(t *testing.T) (*groundmail.Client, *[]string) {
	t.Helper()
	uris := []string{}
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		uris = append(uris, r.RequestURI)
		_ = json.NewEncoder(w).Encode(map[string]any{"emails": []any{}})
	}))
	t.Cleanup(server.Close)
	client, err := groundmail.NewClient("gm_test", server.URL, server.Client())
	if err != nil {
		t.Fatal(err)
	}
	return client, &uris
}

func assertURIs(t *testing.T, got []string, want ...string) {
	t.Helper()
	if strings.Join(got, "\n") != strings.Join(want, "\n") {
		t.Fatalf("request URIs\n got: %q\nwant: %q", got, want)
	}
}

func TestEmailsListWithoutFilters(t *testing.T) {
	client, uris := listURIs(t)
	limit := 10
	for _, call := range []func() (map[string]any, error){
		func() (map[string]any, error) { return client.Emails.List(nil, "") },
		func() (map[string]any, error) { return client.Emails.List(&limit, "") },
		func() (map[string]any, error) { return client.Emails.List(&limit, "c_1") },
		func() (map[string]any, error) { return client.Emails.ListWithOptions(groundmail.EmailListOptions{}) },
	} {
		if _, err := call(); err != nil {
			t.Fatal(err)
		}
	}
	assertURIs(t, *uris, "/emails", "/emails?limit=10", "/emails?cursor=c_1&limit=10", "/emails")
}

func TestEmailsListWithOptionsEncodesPlusInTo(t *testing.T) {
	client, uris := listURIs(t)
	if _, err := client.Emails.ListWithOptions(groundmail.EmailListOptions{To: "a+b@x.com"}); err != nil {
		t.Fatal(err)
	}
	assertURIs(t, *uris, "/emails?to=a%2Bb%40x.com")
}

func TestEmailsListWithOptionsRepeatsTags(t *testing.T) {
	client, uris := listURIs(t)
	if _, err := client.Emails.ListWithOptions(groundmail.EmailListOptions{Tags: []string{"order_id:ord_123", "plan"}}); err != nil {
		t.Fatal(err)
	}
	assertURIs(t, *uris, "/emails?tag=order_id%3Aord_123&tag=plan")
}

func TestEmailsListWithOptionsDateBounds(t *testing.T) {
	client, uris := listURIs(t)
	after := time.Date(2026, 12, 1, 9, 30, 0, 0, time.FixedZone("CET", 3600))
	before := time.Date(2026, 12, 8, 0, 0, 0, 0, time.UTC)
	if _, err := client.Emails.ListWithOptions(groundmail.EmailListOptions{CreatedAfter: &after, CreatedBefore: &before}); err != nil {
		t.Fatal(err)
	}
	assertURIs(t, *uris, "/emails?created_after=2026-12-01T08%3A30%3A00Z&created_before=2026-12-08T00%3A00%3A00Z")
}

func TestEmailsListWithOptionsBoolsAndRemainingFilters(t *testing.T) {
	client, uris := listURIs(t)
	yes, no, limit := true, false, 5
	for _, opts := range []groundmail.EmailListOptions{
		{Test: &yes},
		{Test: &no},
		{Limit: &limit, Status: "bounced", Stream: "product", Tenant: "cust_1"},
	} {
		if _, err := client.Emails.ListWithOptions(opts); err != nil {
			t.Fatal(err)
		}
	}
	assertURIs(t, *uris,
		"/emails?test=true",
		"/emails?test=false",
		"/emails?limit=5&status=bounced&stream=product&tenant=cust_1",
	)
}

func TestOtherListsDereferencePointerParams(t *testing.T) {
	client, uris := listURIs(t)
	limit, inbound := 3, true
	if _, err := client.Domains.List(&limit, "", &inbound); err != nil {
		t.Fatal(err)
	}
	if _, err := client.Domains.List(nil, "", nil); err != nil {
		t.Fatal(err)
	}
	assertURIs(t, *uris, "/domains?inbound_enabled=true&limit=3", "/domains")
}

// receivedRequests records the method and raw request target of every request.
func receivedRequests(t *testing.T, response map[string]any) (*groundmail.Client, *[]string) {
	t.Helper()
	requests := []string{}
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		requests = append(requests, r.Method+" "+r.RequestURI)
		_ = json.NewEncoder(w).Encode(response)
	}))
	t.Cleanup(server.Close)
	client, err := groundmail.NewClient("gm_test", server.URL, server.Client())
	if err != nil {
		t.Fatal(err)
	}
	return client, &requests
}

func TestReceivedEmailsListWithoutFilters(t *testing.T) {
	client, requests := receivedRequests(t, map[string]any{"received_emails": []any{}})
	limit := 10
	for _, call := range []func() (map[string]any, error){
		func() (map[string]any, error) { return client.ReceivedEmails.List(nil, "") },
		func() (map[string]any, error) { return client.ReceivedEmails.List(&limit, "c_1") },
		func() (map[string]any, error) {
			return client.ReceivedEmails.ListWithOptions(groundmail.ReceivedEmailListOptions{})
		},
	} {
		if _, err := call(); err != nil {
			t.Fatal(err)
		}
	}
	assertURIs(t, *requests,
		"GET /received-emails",
		"GET /received-emails?cursor=c_1&limit=10",
		"GET /received-emails",
	)
}

func TestReceivedEmailsListWithOptionsMapsEachFilter(t *testing.T) {
	client, requests := receivedRequests(t, map[string]any{"received_emails": []any{}})
	for _, opts := range []groundmail.ReceivedEmailListOptions{
		{Domain: "acme.com"},
		{InReplyToEmail: "msg_1"},
		{To: "support+billing@acme.com"},
		{From: "ada+x@example.com"},
	} {
		if _, err := client.ReceivedEmails.ListWithOptions(opts); err != nil {
			t.Fatal(err)
		}
	}
	assertURIs(t, *requests,
		"GET /received-emails?domain=acme.com",
		"GET /received-emails?in_reply_to_email=msg_1",
		"GET /received-emails?to=support%2Bbilling%40acme.com",
		"GET /received-emails?from=ada%2Bx%40example.com",
	)
}

// A +01:00 time is sent as the same instant in UTC, so no offset reaches the query.
func TestReceivedEmailsListWithOptionsDateBounds(t *testing.T) {
	client, requests := receivedRequests(t, map[string]any{"received_emails": []any{}})
	after := time.Date(2026, 12, 1, 9, 30, 0, 0, time.FixedZone("CET", 3600))
	before := time.Date(2026, 12, 8, 0, 0, 0, 0, time.UTC)
	opts := groundmail.ReceivedEmailListOptions{ReceivedAfter: &after, ReceivedBefore: &before}
	if _, err := client.ReceivedEmails.ListWithOptions(opts); err != nil {
		t.Fatal(err)
	}
	assertURIs(t, *requests,
		"GET /received-emails?received_after=2026-12-01T08%3A30%3A00Z&received_before=2026-12-08T00%3A00%3A00Z",
	)
}

func TestReceivedEmailsGetEncodesTheID(t *testing.T) {
	client, requests := receivedRequests(t, map[string]any{"received_email": map[string]any{"id": "inb_a/b"}})
	result, err := client.ReceivedEmails.Get("inb_a/b")
	if err != nil {
		t.Fatal(err)
	}
	if email, _ := result["received_email"].(map[string]any); email["id"] != "inb_a/b" {
		t.Fatalf("unexpected result: %#v", result)
	}
	assertURIs(t, *requests, "GET /received-emails/inb_a%2Fb")
}

func TestReceivedEmailsRetryForward(t *testing.T) {
	client, requests := receivedRequests(t, map[string]any{"ok": true})
	result, err := client.ReceivedEmails.RetryForward("inb_1")
	if err != nil {
		t.Fatal(err)
	}
	if result["ok"] != true {
		t.Fatalf("unexpected result: %#v", result)
	}
	assertURIs(t, *requests, "POST /received-emails/inb_1/forward/retry")
}

func TestReceivedEmailsListValidationError(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusBadRequest)
		_ = json.NewEncoder(w).Encode(map[string]any{"error": map[string]any{
			"message": "received_after must be an ISO 8601 date",
			"code":    "validation_error",
		}})
	}))
	defer server.Close()
	client, err := groundmail.NewClient("gm_test", server.URL, server.Client())
	if err != nil {
		t.Fatal(err)
	}

	_, err = client.ReceivedEmails.List(nil, "")
	apiErr, ok := err.(*groundmail.Error)
	if !ok {
		t.Fatalf("expected *groundmail.Error, got %T", err)
	}
	if apiErr.Status != http.StatusBadRequest || apiErr.Code != "validation_error" {
		t.Fatalf("unexpected error: %#v", apiErr)
	}
}
