package groundmail_test

import (
	"bufio"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"reflect"
	"regexp"
	"strings"
	"sync"
	"testing"
	"time"

	groundmail "github.com/Groundmail/groundmail-sdks/go"
)

// agent+1@x.dev must reach the server as one percent-encoded segment.
const (
	address        = "agent+1@x.dev"
	encodedAddress = "agent%2B1%40x.dev"
)

type recordedRequest struct {
	Method  string
	Path    string
	Query   url.Values
	Body    []byte
	Headers http.Header
}

// recorder answers every request with response (status 200) and keeps what it was sent.
func recorder(t *testing.T, response any) (*groundmail.Client, *[]recordedRequest) {
	t.Helper()
	var mu sync.Mutex
	var requests []recordedRequest
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		body, _ := io.ReadAll(r.Body)
		path, _, _ := strings.Cut(r.RequestURI, "?")
		mu.Lock()
		requests = append(requests, recordedRequest{r.Method, path, r.URL.Query(), body, r.Header.Clone()})
		mu.Unlock()
		_ = json.NewEncoder(w).Encode(response)
	}))
	t.Cleanup(server.Close)
	client, err := groundmail.NewClient("gm_test", server.URL, server.Client())
	if err != nil {
		t.Fatal(err)
	}
	return client, &requests
}

func intPtr(v int) *int    { return &v }
func boolPtr(v bool) *bool { return &v }

func TestMailboxMethodsSendMethodPathQueryAndBody(t *testing.T) {
	since := time.Date(2026, 12, 15, 9, 30, 0, 0, time.FixedZone("CET", 3600))
	response := map[string]any{
		"mailbox": map[string]any{"id": "mbx_1"},
		"message": map[string]any{"id": "mbm_1"},
		"thread":  map[string]any{"id": "thd_1"},
		"usage":   map[string]any{"sent": 1},
	}

	cases := []struct {
		name   string
		call   func(c *groundmail.Client) (any, error)
		method string
		path   string
		query  string
		// body is the JSON the request must carry, or "" for none.
		body string
	}{
		{
			name: "Create",
			call: func(c *groundmail.Client) (any, error) {
				return c.Mailboxes.Create(map[string]any{"local_part": "signup-bot", "external_id": "agent-42"})
			},
			method: "POST", path: "/mailboxes", body: `{"local_part":"signup-bot","external_id":"agent-42"}`,
		},
		{
			name:   "Create with nil body",
			call:   func(c *groundmail.Client) (any, error) { return c.Mailboxes.Create(nil) },
			method: "POST", path: "/mailboxes", body: `{}`,
		},
		{
			name: "List",
			call: func(c *groundmail.Client) (any, error) {
				return c.Mailboxes.List(groundmail.MailboxListOptions{Limit: intPtr(10), Cursor: "cur_1", Tenant: "acme"})
			},
			method: "GET", path: "/mailboxes", query: "limit=10&cursor=cur_1&tenant=acme",
		},
		{
			name:   "List without options",
			call:   func(c *groundmail.Client) (any, error) { return c.Mailboxes.List(groundmail.MailboxListOptions{}) },
			method: "GET", path: "/mailboxes",
		},
		{
			name:   "Get",
			call:   func(c *groundmail.Client) (any, error) { return c.Mailboxes.Get(address) },
			method: "GET", path: "/mailboxes/" + encodedAddress,
		},
		{
			name: "Update",
			call: func(c *groundmail.Client) (any, error) {
				return c.Mailboxes.Update(address, map[string]any{"display_name": "Bot", "allowed_senders": []string{"a@b.c"}})
			},
			method: "PATCH", path: "/mailboxes/" + encodedAddress, body: `{"display_name":"Bot","allowed_senders":["a@b.c"]}`,
		},
		{
			name:   "Pause with reason",
			call:   func(c *groundmail.Client) (any, error) { return c.Mailboxes.Pause(address, "too many bounces") },
			method: "PATCH", path: "/mailboxes/" + encodedAddress, body: `{"status":"paused","reason":"too many bounces"}`,
		},
		{
			name:   "Pause without reason",
			call:   func(c *groundmail.Client) (any, error) { return c.Mailboxes.Pause(address, "") },
			method: "PATCH", path: "/mailboxes/" + encodedAddress, body: `{"status":"paused"}`,
		},
		{
			name:   "Resume",
			call:   func(c *groundmail.Client) (any, error) { return c.Mailboxes.Resume(address) },
			method: "PATCH", path: "/mailboxes/" + encodedAddress, body: `{"status":"active"}`,
		},
		{
			name:   "Usage",
			call:   func(c *groundmail.Client) (any, error) { return c.Mailboxes.Usage(address, intPtr(7)) },
			method: "GET", path: "/mailboxes/" + encodedAddress + "/usage", query: "days=7",
		},
		{
			name:   "Usage with default days",
			call:   func(c *groundmail.Client) (any, error) { return c.Mailboxes.Usage(address, nil) },
			method: "GET", path: "/mailboxes/" + encodedAddress + "/usage",
		},
		{
			name:   "Forward",
			call:   func(c *groundmail.Client) (any, error) { return c.Mailboxes.Forward(address, "bot@agents.example.com") },
			method: "POST", path: "/mailboxes/" + encodedAddress + "/forward", body: `{"to":"bot@agents.example.com"}`,
		},
		{
			name:   "Delete",
			call:   func(c *groundmail.Client) (any, error) { return c.Mailboxes.Delete(address) },
			method: "DELETE", path: "/mailboxes/" + encodedAddress,
		},
		{
			name:   "DeleteMany",
			call:   func(c *groundmail.Client) (any, error) { return c.Mailboxes.DeleteMany([]string{"mbx_1", address}) },
			method: "POST", path: "/mailboxes/delete", body: `{"ids":["mbx_1","agent+1@x.dev"]}`,
		},
		{
			name:   "SetOwner",
			call:   func(c *groundmail.Client) (any, error) { return c.Mailboxes.SetOwner(address, "ada@example.com") },
			method: "POST", path: "/mailboxes/" + encodedAddress + "/owner", body: `{"owner_email":"ada@example.com"}`,
		},
		{
			name:   "VerifyOwner",
			call:   func(c *groundmail.Client) (any, error) { return c.Mailboxes.VerifyOwner(address, "123456") },
			method: "POST", path: "/mailboxes/" + encodedAddress + "/owner/verify", body: `{"code":"123456"}`,
		},
		{
			name: "Wait",
			call: func(c *groundmail.Client) (any, error) {
				return c.Mailboxes.Wait(address, groundmail.WaitOptions{
					From: "noreply@service.com", Since: "2026-12-15T08:30:00Z", Thread: "thd_1", Timeout: 45 * time.Second,
				})
			},
			method: "GET", path: "/mailboxes/" + encodedAddress + "/wait",
			query: "timeout=45&since=2026-12-15T08:30:00Z&from=noreply@service.com&thread=thd_1",
		},
		{
			name:   "Wait with default timeout",
			call:   func(c *groundmail.Client) (any, error) { return c.Mailboxes.Wait(address, groundmail.WaitOptions{}) },
			method: "GET", path: "/mailboxes/" + encodedAddress + "/wait", query: "timeout=30",
		},
		{
			name: "Messages.List",
			call: func(c *groundmail.Client) (any, error) {
				return c.Mailboxes.Messages.List(address, groundmail.MailboxMessageListOptions{
					Q: "invoice", From: "billing@vendor.com", Thread: "thd_1", Label: "todo", Unread: boolPtr(true),
					Since: &since, IncludeHeld: boolPtr(false), Limit: intPtr(5), Cursor: "cur_2",
				})
			},
			method: "GET", path: "/mailboxes/" + encodedAddress + "/messages",
			query: "q=invoice&from=billing@vendor.com&thread=thd_1&label=todo&unread=true&since=2026-12-15T08:30:00Z&include_held=false&limit=5&cursor=cur_2",
		},
		{
			name:   "Messages.Get",
			call:   func(c *groundmail.Client) (any, error) { return c.Mailboxes.Messages.Get(address, "mbm/1") },
			method: "GET", path: "/mailboxes/" + encodedAddress + "/messages/mbm%2F1",
		},
		{
			name: "Messages.Update",
			call: func(c *groundmail.Client) (any, error) {
				return c.Mailboxes.Messages.Update(address, "mbm_1", map[string]any{"labels": []string{"done"}, "read": true})
			},
			method: "PATCH", path: "/mailboxes/" + encodedAddress + "/messages/mbm_1", body: `{"labels":["done"],"read":true}`,
		},
		{
			name: "Messages.Send",
			call: func(c *groundmail.Client) (any, error) {
				return c.Mailboxes.Messages.Send(address, map[string]any{"to": "ada@example.com", "subject": "Report", "text": "Ready."}, "")
			},
			method: "POST", path: "/mailboxes/" + encodedAddress + "/messages", body: `{"to":"ada@example.com","subject":"Report","text":"Ready."}`,
		},
		{
			name: "Messages.Reply",
			call: func(c *groundmail.Client) (any, error) {
				return c.Mailboxes.Messages.Reply(address, "mbm_1", map[string]any{"text": "Thanks.", "reply_all": true}, "")
			},
			method: "POST", path: "/mailboxes/" + encodedAddress + "/messages/mbm_1/reply", body: `{"text":"Thanks.","reply_all":true}`,
		},
		{
			name: "Messages.DownloadAttachment",
			call: func(c *groundmail.Client) (any, error) {
				return c.Mailboxes.Messages.DownloadAttachment(address, "mbm_1", "att_1")
			},
			method: "GET", path: "/mailboxes/" + encodedAddress + "/messages/mbm_1/attachments/att_1",
		},
		{
			name: "Threads.List",
			call: func(c *groundmail.Client) (any, error) {
				return c.Mailboxes.Threads.List(address, groundmail.MailboxThreadListOptions{
					Label: "todo", Participant: "ada@example.com", Unread: boolPtr(false), Archived: boolPtr(true),
					Since: &since, IncludeHeld: boolPtr(true), Limit: intPtr(20), Cursor: "cur_3",
				})
			},
			method: "GET", path: "/mailboxes/" + encodedAddress + "/threads",
			query: "label=todo&participant=ada@example.com&unread=false&archived=true&since=2026-12-15T08:30:00Z&include_held=true&limit=20&cursor=cur_3",
		},
		{
			name: "Threads.Get",
			call: func(c *groundmail.Client) (any, error) {
				return c.Mailboxes.Threads.Get(address, "thd_1", boolPtr(true))
			},
			method: "GET", path: "/mailboxes/" + encodedAddress + "/threads/thd_1", query: "include_held=true",
		},
		{
			name:   "Threads.Get without include_held",
			call:   func(c *groundmail.Client) (any, error) { return c.Mailboxes.Threads.Get(address, "thd_1", nil) },
			method: "GET", path: "/mailboxes/" + encodedAddress + "/threads/thd_1",
		},
		{
			name: "Threads.Update",
			call: func(c *groundmail.Client) (any, error) {
				return c.Mailboxes.Threads.Update(address, "thd_1", map[string]any{"labels": []string{"done"}, "archived": true})
			},
			method: "PATCH", path: "/mailboxes/" + encodedAddress + "/threads/thd_1", body: `{"labels":["done"],"archived":true}`,
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			client, requests := recorder(t, response)
			if _, err := tc.call(client); err != nil {
				t.Fatal(err)
			}
			if len(*requests) != 1 {
				t.Fatalf("made %d requests, want 1", len(*requests))
			}
			got := (*requests)[0]
			if got.Method != tc.method || got.Path != tc.path {
				t.Fatalf("request = %s %s, want %s %s", got.Method, got.Path, tc.method, tc.path)
			}
			wantQuery, err := url.ParseQuery(tc.query)
			if err != nil {
				t.Fatal(err)
			}
			if len(wantQuery) == 0 {
				wantQuery = url.Values{}
			}
			if !reflect.DeepEqual(got.Query, wantQuery) {
				t.Fatalf("query = %v, want %v", got.Query, wantQuery)
			}
			assertJSONBody(t, got.Body, tc.body)
			if auth := got.Headers.Get("Authorization"); auth != "Bearer gm_test" {
				t.Fatalf("Authorization = %q", auth)
			}
			if key := got.Headers.Get("Idempotency-Key"); key != "" {
				t.Fatalf("sent Idempotency-Key %q without one being given", key)
			}
		})
	}
}

func assertJSONBody(t *testing.T, raw []byte, want string) {
	t.Helper()
	if want == "" {
		if len(raw) != 0 {
			t.Fatalf("body = %s, want none", raw)
		}
		return
	}
	var gotValue, wantValue any
	if err := json.Unmarshal(raw, &gotValue); err != nil {
		t.Fatalf("body %q isn't JSON: %v", raw, err)
	}
	if err := json.Unmarshal([]byte(want), &wantValue); err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(gotValue, wantValue) {
		t.Fatalf("body = %s, want %s", raw, want)
	}
}

func TestMailboxMethodsReturnTheObjectItself(t *testing.T) {
	client, _ := recorder(t, map[string]any{"mailbox": map[string]any{"id": "mbx_1", "address": address}})
	mailbox, err := client.Mailboxes.Create(map[string]any{"local_part": "agent+1"})
	if err != nil {
		t.Fatal(err)
	}
	if mailbox["id"] != "mbx_1" || mailbox["address"] != address {
		t.Fatalf("Create returned %#v, want the mailbox itself", mailbox)
	}

	// A response without the object is an error, not an empty map the caller has to guess at.
	_, err = client.Mailboxes.Messages.Get(address, "mbm_1")
	if err == nil || !strings.Contains(err.Error(), `"message"`) {
		t.Fatalf("err = %v, want one naming the missing message object", err)
	}
}

func TestDeleteManyWithNilSendsAnEmptyList(t *testing.T) {
	client, requests := recorder(t, map[string]any{"deleted": []string{}, "not_found": []string{}})
	if _, err := client.Mailboxes.DeleteMany(nil); err != nil {
		t.Fatal(err)
	}
	if got := string((*requests)[0].Body); got != `{"ids":[]}` {
		t.Fatalf("body = %s, want {\"ids\":[]}", got)
	}
}

func TestSendAndReplySendTheIdempotencyKeyAsAHeader(t *testing.T) {
	client, requests := recorder(t, map[string]any{"id": "mbm_2"})
	if _, err := client.Mailboxes.Messages.Reply(address, "mbm_1", map[string]any{"text": "Thanks."}, "reply-mbm_1"); err != nil {
		t.Fatal(err)
	}
	if _, err := client.Mailboxes.Messages.Send(address, map[string]any{"to": "a@b.c", "subject": "Hi"}, "send-1"); err != nil {
		t.Fatal(err)
	}
	reply, send := (*requests)[0], (*requests)[1]
	if got := reply.Headers.Get("Idempotency-Key"); got != "reply-mbm_1" {
		t.Fatalf("Reply Idempotency-Key = %q, want reply-mbm_1", got)
	}
	if got := send.Headers.Get("Idempotency-Key"); got != "send-1" {
		t.Fatalf("Send Idempotency-Key = %q, want send-1", got)
	}
	// The key is a header, not a field the API would reject or ignore.
	assertJSONBody(t, reply.Body, `{"text":"Thanks."}`)
}

func TestMailboxNotFoundMapsToNotFound(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusNotFound)
		_ = json.NewEncoder(w).Encode(map[string]any{"error": map[string]any{"code": "not_found", "message": "Mailbox not found"}})
	}))
	defer server.Close()
	client, err := groundmail.NewClient("gm_test", server.URL, server.Client())
	if err != nil {
		t.Fatal(err)
	}

	for name, call := range map[string]func() error{
		"Get": func() error { _, err := client.Mailboxes.Get("mbx_gone"); return err },
		"DownloadAttachment": func() error {
			_, err := client.Mailboxes.Messages.DownloadAttachment("mbx_gone", "mbm_1", "att_1")
			return err
		},
		"Wait": func() error {
			_, err := client.Mailboxes.Wait("mbx_gone", groundmail.WaitOptions{Timeout: 150 * time.Second})
			return err
		},
	} {
		var apiErr *groundmail.Error
		if err := call(); !errors.As(err, &apiErr) || apiErr.Status != 404 || apiErr.Code != "not_found" || apiErr.Message != "Mailbox not found" {
			t.Fatalf("%s: err = %#v, want a 404 not_found *groundmail.Error", name, err)
		}
	}
}

// waitServer answers every wait call with a 408 carrying a new since, unless respond
// says otherwise, and keeps the query of each call.
func waitServer(t *testing.T, respond func(call int, w http.ResponseWriter) bool) (*groundmail.Client, *[]url.Values) {
	t.Helper()
	var mu sync.Mutex
	var queries []url.Values
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		mu.Lock()
		queries = append(queries, r.URL.Query())
		call := len(queries)
		mu.Unlock()
		if respond != nil && respond(call, w) {
			return
		}
		w.WriteHeader(http.StatusRequestTimeout)
		_ = json.NewEncoder(w).Encode(map[string]any{"error": map[string]any{
			"code":    "timeout",
			"message": "No message arrived",
			"details": map[string]any{"since": fmt.Sprintf("2026-12-15T10:0%d:00Z", call)},
		}})
	}))
	t.Cleanup(server.Close)
	client, err := groundmail.NewClient("gm_test", server.URL, server.Client())
	if err != nil {
		t.Fatal(err)
	}
	return client, &queries
}

// frozenClock never moves, so only the timeouts the SDK asks for count toward the budget.
func frozenClock() func() time.Time {
	now := time.Date(2026, 12, 15, 10, 0, 0, 0, time.UTC)
	return func() time.Time { return now }
}

func TestWaitLongerThanAMinuteCarriesSinceForwardThenTimesOut(t *testing.T) {
	defer groundmail.SetWaitForTest(frozenClock(), 0)()
	client, queries := waitServer(t, nil)

	started := time.Now()
	_, err := client.Mailboxes.Wait(address, groundmail.WaitOptions{Since: "2026-12-15T09:59:00Z", Timeout: 150 * time.Second})
	if elapsed := time.Since(started); elapsed > 10*time.Second {
		t.Fatalf("took %s; the test should not wait in real time", elapsed)
	}

	if len(*queries) != 3 {
		t.Fatalf("made %d calls, want 3", len(*queries))
	}
	wantTimeouts := []string{"60", "60", "30"}
	wantSince := []string{"2026-12-15T09:59:00Z", "2026-12-15T10:01:00Z", "2026-12-15T10:02:00Z"}
	for i, query := range *queries {
		if query.Get("timeout") != wantTimeouts[i] || query.Get("since") != wantSince[i] {
			t.Fatalf("call %d: timeout=%s since=%s, want timeout=%s since=%s",
				i+1, query.Get("timeout"), query.Get("since"), wantTimeouts[i], wantSince[i])
		}
	}

	var apiErr *groundmail.Error
	if !errors.As(err, &apiErr) {
		t.Fatalf("err = %#v, want *groundmail.Error", err)
	}
	details, _ := apiErr.Details.(map[string]any)
	if apiErr.Status != 408 || apiErr.Code != "timeout" || details["since"] != "2026-12-15T10:03:00Z" {
		t.Fatalf("err = %#v, want 408 timeout with the last since", apiErr)
	}
	if !strings.Contains(apiErr.Message, "150 seconds") {
		t.Fatalf("message = %q, want it to name the 150 s budget", apiErr.Message)
	}
}

func TestWaitStopsAtTheDeadlineWhenCallsTakeLonger(t *testing.T) {
	now := time.Date(2026, 12, 15, 10, 0, 0, 0, time.UTC)
	var mu sync.Mutex
	clock := func() time.Time { mu.Lock(); defer mu.Unlock(); return now }
	defer groundmail.SetWaitForTest(clock, 0)()
	// Each call takes 100 s of the fake clock, so the second asks only for what's left.
	client, queries := waitServer(t, func(call int, w http.ResponseWriter) bool {
		mu.Lock()
		now = now.Add(100 * time.Second)
		mu.Unlock()
		return false
	})

	_, err := client.Mailboxes.Wait(address, groundmail.WaitOptions{Timeout: 150 * time.Second})
	var apiErr *groundmail.Error
	if !errors.As(err, &apiErr) || apiErr.Code != "timeout" {
		t.Fatalf("err = %#v, want a timeout", err)
	}
	if len(*queries) != 2 || (*queries)[0].Get("timeout") != "60" || (*queries)[1].Get("timeout") != "50" {
		t.Fatalf("queries = %v, want timeouts 60 then 50", *queries)
	}
}

func TestWaitReturnsTheMessageThatArrives(t *testing.T) {
	defer groundmail.SetWaitForTest(frozenClock(), 0)()
	client, queries := waitServer(t, func(call int, w http.ResponseWriter) bool {
		if call < 2 {
			return false
		}
		_ = json.NewEncoder(w).Encode(map[string]any{"message": map[string]any{"id": "mbm_1", "code": "482913"}})
		return true
	})

	message, err := client.Mailboxes.Wait(address, groundmail.WaitOptions{Timeout: 120 * time.Second})
	if err != nil {
		t.Fatal(err)
	}
	if message["id"] != "mbm_1" || message["code"] != "482913" {
		t.Fatalf("message = %#v", message)
	}
	if len(*queries) != 2 || (*queries)[1].Get("since") != "2026-12-15T10:01:00Z" {
		t.Fatalf("queries = %v, want the second call to carry the first's since", *queries)
	}
}

func TestWaitWithANegativeTimeoutChecksOnce(t *testing.T) {
	defer groundmail.SetWaitForTest(frozenClock(), 0)()
	client, queries := waitServer(t, nil)

	_, err := client.Mailboxes.Wait(address, groundmail.WaitOptions{Timeout: -1})
	var apiErr *groundmail.Error
	if !errors.As(err, &apiErr) || apiErr.Status != 408 || apiErr.Code != "timeout" {
		t.Fatalf("err = %#v, want a timeout", err)
	}
	if len(*queries) != 1 || (*queries)[0].Get("timeout") != "0" {
		t.Fatalf("queries = %v, want one call with timeout=0", *queries)
	}
}

func TestWaitRequestDeadlineIsALittleOverTheServerLimit(t *testing.T) {
	limit := time.Duration(groundmail.MailboxWaitMaxSeconds) * time.Second
	if got := groundmail.MailboxWaitRequestTimeout; got <= limit || got > limit+30*time.Second {
		t.Fatalf("per-call wait deadline = %s, want a little over %s", got, limit)
	}
}

func TestOnlyWaitCallsGetTheRequestDeadline(t *testing.T) {
	const deadline = 100 * time.Millisecond
	defer groundmail.SetWaitForTest(frozenClock(), deadline)()
	release := make(chan struct{})
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if strings.HasSuffix(r.URL.Path, "/wait") {
			// A connection that never answers: only the client's deadline ends it.
			select {
			case <-r.Context().Done():
			case <-release:
			}
			return
		}
		time.Sleep(3 * deadline)
		_ = json.NewEncoder(w).Encode(map[string]any{"mailbox": map[string]any{"id": "mbx_1"}})
	}))
	defer server.Close()
	defer close(release)
	client, err := groundmail.NewClient("gm_test", server.URL, server.Client())
	if err != nil {
		t.Fatal(err)
	}

	started := time.Now()
	_, err = client.Mailboxes.Wait(address, groundmail.WaitOptions{Timeout: 30 * time.Second})
	var apiErr *groundmail.Error
	if err == nil || errors.As(err, &apiErr) {
		t.Fatalf("err = %#v, want the HTTP client's deadline error", err)
	}
	if elapsed := time.Since(started); elapsed > 5*time.Second {
		t.Fatalf("Wait took %s past its %s request deadline", elapsed, deadline)
	}

	// Every other call keeps the caller's client: no deadline, so a slow answer still arrives.
	if client.HTTPClient.Timeout != 0 {
		t.Fatalf("Wait changed the caller's client timeout to %s", client.HTTPClient.Timeout)
	}
	if _, err := client.Mailboxes.Get(address); err != nil {
		t.Fatalf("a slower-than-the-wait-deadline Get failed: %v", err)
	}
}

func TestDownloadAttachmentReturnsTheExactBytes(t *testing.T) {
	content := []byte{0xff, 0xfe, 0x00, 0x80, 0xc3, 0x28, 'P', 'K', 0x03, 0x04}
	var got *http.Request
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		got = r
		w.Header().Set("Content-Type", "application/pdf")
		w.Header().Set("Content-Disposition", `attachment; filename="resume.pdf"; filename*=UTF-8''r%C3%A9sum%C3%A9.pdf`)
		_, _ = w.Write(content)
	}))
	defer server.Close()
	client, err := groundmail.NewClient("gm_test", server.URL, server.Client())
	if err != nil {
		t.Fatal(err)
	}

	file, err := client.Mailboxes.Messages.DownloadAttachment(address, "mbm_1", "att_1")
	if err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(file.Content, content) || file.Size != len(content) {
		t.Fatalf("content = %v (size %d), want %v", file.Content, file.Size, content)
	}
	if file.ContentType != "application/pdf" || file.Filename != "résumé.pdf" {
		t.Fatalf("content type %q, filename %q", file.ContentType, file.Filename)
	}
	if got.Header.Get("Authorization") != "Bearer gm_test" || !strings.HasPrefix(got.Header.Get("User-Agent"), "groundmail-go/") {
		t.Fatalf("headers = %v, want the client's auth and User-Agent", got.Header)
	}
}

func TestDownloadAttachmentFilenameForms(t *testing.T) {
	cases := map[string]struct{ disposition, contentType, wantName, wantType string }{
		"plain filename":       {`attachment; filename="report.csv"`, "text/csv", "report.csv", "text/csv"},
		"no headers":           {"", "", "", "application/octet-stream"},
		"unparseable fallback": {`attachment; filename="a b.txt"; =broken`, "text/plain", "a b.txt", "text/plain"},
	}
	for name, tc := range cases {
		t.Run(name, func(t *testing.T) {
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				w.Header()["Content-Type"] = nil // stop net/http sniffing one
				if tc.contentType != "" {
					w.Header().Set("Content-Type", tc.contentType)
				}
				if tc.disposition != "" {
					w.Header().Set("Content-Disposition", tc.disposition)
				}
				_, _ = w.Write([]byte("x"))
			}))
			defer server.Close()
			client, err := groundmail.NewClient("gm_test", server.URL, server.Client())
			if err != nil {
				t.Fatal(err)
			}
			file, err := client.Mailboxes.Messages.DownloadAttachment("mbx_1", "mbm_1", "att_1")
			if err != nil {
				t.Fatal(err)
			}
			if file.Filename != tc.wantName || file.ContentType != tc.wantType {
				t.Fatalf("filename %q, content type %q; want %q, %q", file.Filename, file.ContentType, tc.wantName, tc.wantType)
			}
		})
	}
}

func TestCreateInstantSendsNoKey(t *testing.T) {
	client, requests := recorder(t, map[string]any{"mailbox": map[string]any{"id": "mbx_1"}, "api_key": "gm_mailbox_key", "level": "none"})
	result, err := client.Mailboxes.CreateInstant(map[string]any{"local_part": "scout", "owner_email": "ada@example.com"})
	if err != nil {
		t.Fatal(err)
	}
	if result["level"] != "none" || result["api_key"] == nil {
		t.Fatalf("result = %#v, want the whole response", result)
	}
	got := (*requests)[0]
	if got.Method != "POST" || got.Path != "/mailboxes/instant" {
		t.Fatalf("request = %s %s", got.Method, got.Path)
	}
	if auth := got.Headers.Get("Authorization"); auth != "" {
		t.Fatalf("sent Authorization %q to the no-account endpoint", auth)
	}
	assertJSONBody(t, got.Body, `{"local_part":"scout","owner_email":"ada@example.com"}`)
}

func TestCreateInstantMailboxWithoutAClient(t *testing.T) {
	var body []byte
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		body, _ = io.ReadAll(r.Body)
		w.WriteHeader(http.StatusTooManyRequests)
		_ = json.NewEncoder(w).Encode(map[string]any{"error": map[string]any{"code": "rate_limited", "message": "Too many mailboxes"}})
	}))
	defer server.Close()

	_, err := groundmail.CreateInstantMailbox(nil, &groundmail.InstantMailboxOptions{BaseURL: server.URL + "/", HTTPClient: server.Client()})
	var apiErr *groundmail.Error
	if !errors.As(err, &apiErr) || apiErr.Status != 429 || apiErr.Code != "rate_limited" {
		t.Fatalf("err = %#v, want a 429 rate_limited *groundmail.Error", err)
	}
	if string(body) != "{}" {
		t.Fatalf("body = %s, want {}", body)
	}
}

// ---------- Contract: every /mailboxes operation has a Go method ----------

const openAPIPath = "../../openapi/groundmail.yaml"

// mailboxOperationMethods maps each operationId to the Go method that covers it. The
// method expressions make the compiler check each one exists.
var mailboxOperationMethods = map[string]any{
	"listMailboxes":         groundmail.MailboxesService.List,
	"createMailbox":         groundmail.MailboxesService.Create,
	"deleteMailboxes":       groundmail.MailboxesService.DeleteMany,
	"createInstantMailbox":  groundmail.MailboxesService.CreateInstant,
	"setMailboxOwner":       groundmail.MailboxesService.SetOwner,
	"verifyMailboxOwner":    groundmail.MailboxesService.VerifyOwner,
	"getMailbox":            groundmail.MailboxesService.Get,
	"updateMailbox":         groundmail.MailboxesService.Update,
	"deleteMailbox":         groundmail.MailboxesService.Delete,
	"forwardMailbox":        groundmail.MailboxesService.Forward,
	"listMailboxThreads":    groundmail.MailboxThreadsService.List,
	"getMailboxThread":      groundmail.MailboxThreadsService.Get,
	"updateMailboxThread":   groundmail.MailboxThreadsService.Update,
	"listMailboxMessages":   groundmail.MailboxMessagesService.List,
	"sendMailboxMessage":    groundmail.MailboxMessagesService.Send,
	"getMailboxMessage":     groundmail.MailboxMessagesService.Get,
	"updateMailboxMessage":  groundmail.MailboxMessagesService.Update,
	"replyToMailboxMessage": groundmail.MailboxMessagesService.Reply,
	"getMailboxAttachment":  groundmail.MailboxMessagesService.DownloadAttachment,
	"waitForMailboxMessage": groundmail.MailboxesService.Wait,
	"getMailboxUsage":       groundmail.MailboxesService.Usage,
}

// skippedMailboxOperations are left out of the Go SDK on purpose, each with the reason. Empty today.
var skippedMailboxOperations = map[string]string{}

var (
	openAPIPathLine      = regexp.MustCompile(`^  (/\S*):\s*$`)
	openAPITopLevelLine  = regexp.MustCompile(`^\S`)
	openAPIOperationLine = regexp.MustCompile(`^      operationId:\s*'?([A-Za-z0-9_]+)'?\s*$`)
)

// mailboxOperations returns the operationId of every operation under a /mailboxes* path.
func mailboxOperations(t *testing.T, file *os.File) []string {
	t.Helper()
	var operations []string
	inMailboxes := false
	scanner := bufio.NewScanner(file)
	scanner.Buffer(make([]byte, 0, 64*1024), 1024*1024)
	for scanner.Scan() {
		line := scanner.Text()
		if match := openAPIPathLine.FindStringSubmatch(line); match != nil {
			inMailboxes = strings.HasPrefix(match[1], "/mailboxes")
			continue
		}
		if openAPITopLevelLine.MatchString(line) {
			inMailboxes = false
			continue
		}
		if match := openAPIOperationLine.FindStringSubmatch(line); match != nil && inMailboxes {
			operations = append(operations, match[1])
		}
	}
	if err := scanner.Err(); err != nil {
		t.Fatal(err)
	}
	return operations
}

func TestEveryMailboxOperationHasAGoMethod(t *testing.T) {
	file, err := os.Open(openAPIPath)
	if errors.Is(err, os.ErrNotExist) {
		t.Skip("the API contract lives in the monorepo, next to this package")
	}
	if err != nil {
		t.Fatal(err)
	}
	defer file.Close()

	operations := mailboxOperations(t, file)
	if len(operations) < len(mailboxOperationMethods) {
		t.Fatalf("parsed %d /mailboxes operations, fewer than the %d mapped", len(operations), len(mailboxOperationMethods))
	}

	var missing []string
	inContract := map[string]bool{}
	for _, operation := range operations {
		inContract[operation] = true
		_, mapped := mailboxOperationMethods[operation]
		_, skipped := skippedMailboxOperations[operation]
		if !mapped && !skipped {
			missing = append(missing, operation)
		}
	}
	if len(missing) > 0 {
		t.Fatalf("/mailboxes operations with no Go method: %v", missing)
	}

	var stale []string
	for operation, method := range mailboxOperationMethods {
		if method == nil {
			t.Fatalf("%s is mapped to nil", operation)
		}
		if !inContract[operation] {
			stale = append(stale, operation)
		}
	}
	if len(stale) > 0 {
		t.Fatalf("mapped operations no longer in the API contract: %v", stale)
	}
}
