package groundmail_test

import (
	"bytes"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"reflect"
	"strings"
	"testing"

	groundmail "github.com/Groundmail/groundmail-sdks/go"
)

// Contact ids and list keys must stay one path segment even with "/" or "+" in them.
const (
	contactID        = "con/1+a"
	encodedContactID = "con%2F1%2Ba"
	importID         = "imp/2+b"
	encodedImportID  = "imp%2F2%2Bb"
)

// contactsResponse has every object a contacts or lists method unwraps.
var contactsResponse = map[string]any{
	"contact": map[string]any{"id": "con_1"},
	"import":  map[string]any{"id": "imp_1"},
	"list":    map[string]any{"id": "lst_1"},
	"data":    []any{},
}

type sdkCall struct {
	name   string
	call   func(c *groundmail.Client) (map[string]any, error)
	method string
	path   string
	query  string
	// body is the JSON the request must carry, or "" for none.
	body string
}

func runSDKCalls(t *testing.T, cases []sdkCall) {
	t.Helper()
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			client, requests := recorder(t, contactsResponse)
			if _, err := tc.call(client); err != nil {
				t.Fatal(err)
			}
			if len(*requests) != 1 {
				t.Fatalf("sent %d requests, want 1", len(*requests))
			}
			got := (*requests)[0]
			if got.Method != tc.method {
				t.Fatalf("method = %s, want %s", got.Method, tc.method)
			}
			if got.Path != tc.path {
				t.Fatalf("path = %s, want %s", got.Path, tc.path)
			}
			if query := got.Query.Encode(); query != tc.query {
				t.Fatalf("query = %q, want %q", query, tc.query)
			}
			assertJSONBody(t, got.Body, tc.body)
			if auth := got.Headers.Get("Authorization"); auth != "Bearer gm_test" {
				t.Fatalf("Authorization = %q", auth)
			}
		})
	}
}

func TestContactMethodsSendMethodPathQueryAndBody(t *testing.T) {
	runSDKCalls(t, []sdkCall{
		{
			name: "List with every option",
			call: func(c *groundmail.Client) (map[string]any, error) {
				return c.Contacts.List(groundmail.ContactListOptions{
					Limit: intPtr(50), Cursor: "cur_1", Email: "ada+news@x.dev", ExternalID: "user_1", List: "newsletter",
				})
			},
			method: http.MethodGet, path: "/contacts",
			query: "cursor=cur_1&email=ada%2Bnews%40x.dev&external_id=user_1&limit=50&list=newsletter",
		},
		{
			name: "List with no options",
			call: func(c *groundmail.Client) (map[string]any, error) {
				return c.Contacts.List(groundmail.ContactListOptions{})
			},
			method: http.MethodGet, path: "/contacts",
		},
		{
			name: "Create",
			call: func(c *groundmail.Client) (map[string]any, error) {
				return c.Contacts.Create("ada@x.dev", "signup_form", map[string]any{
					"first_name": "Ada", "attributes": map[string]any{"plan": "pro"},
				})
			},
			method: http.MethodPost, path: "/contacts",
			body: `{"email":"ada@x.dev","consent_source":"signup_form","first_name":"Ada","attributes":{"plan":"pro"}}`,
		},
		{
			name: "Create with no params",
			call: func(c *groundmail.Client) (map[string]any, error) {
				return c.Contacts.Create("ada@x.dev", "signup_form", nil)
			},
			method: http.MethodPost, path: "/contacts",
			body: `{"email":"ada@x.dev","consent_source":"signup_form"}`,
		},
		{
			name: "Batch",
			call: func(c *groundmail.Client) (map[string]any, error) {
				return c.Contacts.Batch([]map[string]any{{"email": "a@x.dev"}, {"email": "b@x.dev"}},
					map[string]any{"consent_source": "import"})
			},
			method: http.MethodPost, path: "/contacts/batch",
			body: `{"consent_source":"import","contacts":[{"email":"a@x.dev"},{"email":"b@x.dev"}]}`,
		},
		{
			name:   "Batch of nil",
			call:   func(c *groundmail.Client) (map[string]any, error) { return c.Contacts.Batch(nil, nil) },
			method: http.MethodPost, path: "/contacts/batch",
			body: `{"contacts":[]}`,
		},
		{
			name:   "Get",
			call:   func(c *groundmail.Client) (map[string]any, error) { return c.Contacts.Get(contactID) },
			method: http.MethodGet, path: "/contacts/" + encodedContactID,
		},
		{
			name: "Update",
			call: func(c *groundmail.Client) (map[string]any, error) {
				return c.Contacts.Update(contactID, map[string]any{"last_name": nil, "attributes": map[string]any{"plan": "free"}})
			},
			method: http.MethodPatch, path: "/contacts/" + encodedContactID,
			body: `{"last_name":null,"attributes":{"plan":"free"}}`,
		},
		{
			name:   "Remove",
			call:   func(c *groundmail.Client) (map[string]any, error) { return c.Contacts.Remove(contactID) },
			method: http.MethodDelete, path: "/contacts/" + encodedContactID,
		},
		{
			name:   "Imports.Get",
			call:   func(c *groundmail.Client) (map[string]any, error) { return c.Contacts.Imports.Get(importID) },
			method: http.MethodGet, path: "/contacts/imports/" + encodedImportID,
		},
		{
			name: "Imports.List",
			call: func(c *groundmail.Client) (map[string]any, error) {
				return c.Contacts.Imports.List(groundmail.PageOptions{Limit: intPtr(10), Cursor: "cur_2"})
			},
			method: http.MethodGet, path: "/contacts/imports", query: "cursor=cur_2&limit=10",
		},
		{
			name:   "Imports.Cancel",
			call:   func(c *groundmail.Client) (map[string]any, error) { return c.Contacts.Imports.Cancel(importID) },
			method: http.MethodPost, path: "/contacts/imports/" + encodedImportID + "/cancel",
		},
	})
}

func TestContactMethodsReturnTheObjectItself(t *testing.T) {
	client, _ := recorder(t, contactsResponse)
	contact, err := client.Contacts.Get(contactID)
	if err != nil {
		t.Fatal(err)
	}
	if contact["id"] != "con_1" {
		t.Fatalf("Get returned %#v, want the contact itself", contact)
	}
	started, err := client.Contacts.Imports.Cancel(importID)
	if err != nil {
		t.Fatal(err)
	}
	if started["id"] != "imp_1" {
		t.Fatalf("Cancel returned %#v, want the import itself", started)
	}
}

func TestContactImportSendsTheCSVAsTheRawBody(t *testing.T) {
	csv := []byte("email,first_name,plan\nzoë@x.dev,Zoë,pro\n")
	client, requests := recorder(t, map[string]any{"import": map[string]any{"id": "imp_1", "status": "queued"}})

	started, err := client.Contacts.Imports.Create(csv, groundmail.ContactImportOptions{
		ConsentSource: "signup_form", List: "news/letter", Filename: "users.csv",
	})
	if err != nil {
		t.Fatal(err)
	}
	if started["status"] != "queued" {
		t.Fatalf("Create returned %#v, want the import itself", started)
	}
	got := (*requests)[0]
	if got.Method != http.MethodPost || got.Path != "/contacts/imports" {
		t.Fatalf("sent %s %s, want POST /contacts/imports", got.Method, got.Path)
	}
	if query := got.Query.Encode(); query != "consent_source=signup_form&filename=users.csv&list=news%2Fletter" {
		t.Fatalf("query = %q", query)
	}
	if contentType := got.Headers.Get("Content-Type"); contentType != "text/csv" {
		t.Fatalf("Content-Type = %q, want text/csv (not multipart)", contentType)
	}
	if !bytes.Equal(got.Body, csv) {
		t.Fatalf("body = %q, want the CSV bytes as given", got.Body)
	}
	if auth := got.Headers.Get("Authorization"); auth != "Bearer gm_test" {
		t.Fatalf("Authorization = %q", auth)
	}
	if want := "groundmail-go/" + groundmail.Version + " go/"; !strings.HasPrefix(got.Headers.Get("User-Agent"), want) {
		t.Fatalf("User-Agent = %q, want prefix %q", got.Headers.Get("User-Agent"), want)
	}
}

func TestContactImportMapsAnErrorAsRequestDoes(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusRequestEntityTooLarge)
		_ = json.NewEncoder(w).Encode(map[string]any{"error": map[string]any{"code": "payload_too_large", "message": "CSV over 20 MB"}})
	}))
	defer server.Close()
	client, err := groundmail.NewClient("gm_test", server.URL, server.Client())
	if err != nil {
		t.Fatal(err)
	}
	result, err := client.Contacts.Imports.Create([]byte("email\n"), groundmail.ContactImportOptions{ConsentSource: "x"})
	var apiErr *groundmail.Error
	if !errors.As(err, &apiErr) || apiErr.Status != 413 || apiErr.Code != "payload_too_large" || apiErr.Message != "CSV over 20 MB" {
		t.Fatalf("err = %#v, want a 413 *groundmail.Error", err)
	}
	if result != nil {
		t.Fatalf("result = %#v, want nil with the error", result)
	}
}

func TestContactBatchSendsPlainUTF8(t *testing.T) {
	client, requests := recorder(t, map[string]any{"created": 1, "updated": 0, "errors": []any{}})
	if _, err := client.Contacts.Batch([]map[string]any{{"email": "zoe@x.dev", "first_name": "Zoë <José>"}}, nil); err != nil {
		t.Fatal(err)
	}
	got := (*requests)[0]
	if !bytes.Contains(got.Body, []byte(`"first_name":"Zoë <José>"`)) {
		t.Fatalf("body = %s, want the name as written", got.Body)
	}
	if bytes.Contains(got.Body, []byte(`\u`)) {
		t.Fatalf("body = %s has \\u escapes", got.Body)
	}
	if bytes.HasSuffix(got.Body, []byte("\n")) {
		t.Fatalf("body = %q ends with a newline", got.Body)
	}
	if contentType := got.Headers.Get("Content-Type"); contentType != "application/json" {
		t.Fatalf("Content-Type = %q", contentType)
	}
}

func TestContactBatchReturnsRowErrorsFromA422(t *testing.T) {
	rows := []any{
		map[string]any{"index": float64(0), "email": "not-an-address", "message": "Invalid email"},
		map[string]any{"index": float64(2), "message": "consent_source is required"},
	}
	for name, details := range map[string]any{
		"details is the list":      rows,
		"details has errors in it": map[string]any{"errors": rows},
	} {
		t.Run(name, func(t *testing.T) {
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				w.WriteHeader(http.StatusUnprocessableEntity)
				_ = json.NewEncoder(w).Encode(map[string]any{"error": map[string]any{
					"code": "validation_error", "message": "Every row was refused", "details": details,
				}})
			}))
			defer server.Close()
			client, err := groundmail.NewClient("gm_test", server.URL, server.Client())
			if err != nil {
				t.Fatal(err)
			}
			result, err := client.Contacts.Batch([]map[string]any{{"email": "not-an-address"}}, nil)
			if err != nil {
				t.Fatalf("err = %v, want the row errors as a result", err)
			}
			want := map[string]any{"created": 0, "updated": 0, "errors": rows}
			if !reflect.DeepEqual(result, want) {
				t.Fatalf("result = %#v, want %#v", result, want)
			}
		})
	}
}

func TestContactBatchKeepsOtherErrorsAsErrors(t *testing.T) {
	for name, tc := range map[string]struct {
		status int
		body   map[string]any
	}{
		"422 with no row errors": {422, map[string]any{"error": map[string]any{"code": "validation_error", "message": "Bad"}}},
		"400 with row errors":    {400, map[string]any{"error": map[string]any{"message": "Bad", "details": []any{"x"}}}},
	} {
		t.Run(name, func(t *testing.T) {
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				w.WriteHeader(tc.status)
				_ = json.NewEncoder(w).Encode(tc.body)
			}))
			defer server.Close()
			client, err := groundmail.NewClient("gm_test", server.URL, server.Client())
			if err != nil {
				t.Fatal(err)
			}
			result, err := client.Contacts.Batch([]map[string]any{{"email": "a@x.dev"}}, nil)
			var apiErr *groundmail.Error
			if !errors.As(err, &apiErr) || apiErr.Status != tc.status {
				t.Fatalf("err = %#v, want a %d *groundmail.Error", err, tc.status)
			}
			if result != nil {
				t.Fatalf("result = %#v, want nil with the error", result)
			}
		})
	}
}

func TestContactsAndListsMapAnAPIError(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = io.Copy(io.Discard, r.Body)
		w.WriteHeader(http.StatusNotFound)
		_ = json.NewEncoder(w).Encode(map[string]any{"error": map[string]any{"code": "not_found", "message": "Not found"}})
	}))
	defer server.Close()
	client, err := groundmail.NewClient("gm_test", server.URL, server.Client())
	if err != nil {
		t.Fatal(err)
	}
	for name, call := range map[string]func() (map[string]any, error){
		"Contacts.Get":        func() (map[string]any, error) { return client.Contacts.Get(contactID) },
		"Contacts.Update":     func() (map[string]any, error) { return client.Contacts.Update(contactID, nil) },
		"Contacts.Remove":     func() (map[string]any, error) { return client.Contacts.Remove(contactID) },
		"Imports.Cancel":      func() (map[string]any, error) { return client.Contacts.Imports.Cancel(importID) },
		"Lists.Get":           func() (map[string]any, error) { return client.Lists.Get(listKey) },
		"Lists.AddContacts":   func() (map[string]any, error) { return client.Lists.AddContacts(listKey, groundmail.ListMembers{}) },
		"Lists.RemoveContact": func() (map[string]any, error) { return client.Lists.RemoveContact(listKey, contactID) },
	} {
		result, err := call()
		var apiErr *groundmail.Error
		if !errors.As(err, &apiErr) || apiErr.Status != 404 || apiErr.Code != "not_found" || apiErr.Message != "Not found" {
			t.Fatalf("%s: err = %#v, want a 404 not_found *groundmail.Error", name, err)
		}
		if result != nil {
			t.Fatalf("%s: result = %#v, want nil with the error", name, result)
		}
	}
}

// contactOperationMethods maps every /contacts* and /lists* operation in the API contract
// to the Go method that calls it. A new operation fails the test below until it gets one.
var contactOperationMethods = map[string]any{
	"listContacts":        groundmail.ContactsService.List,
	"createContact":       groundmail.ContactsService.Create,
	"batchContacts":       groundmail.ContactsService.Batch,
	"getContact":          groundmail.ContactsService.Get,
	"updateContact":       groundmail.ContactsService.Update,
	"deleteContact":       groundmail.ContactsService.Remove,
	"listContactImports":  groundmail.ContactImportsService.List,
	"createContactImport": groundmail.ContactImportsService.Create,
	"getContactImport":    groundmail.ContactImportsService.Get,
	"cancelContactImport": groundmail.ContactImportsService.Cancel,
	"listLists":           groundmail.ListsService.List,
	"createList":          groundmail.ListsService.Create,
	"getList":             groundmail.ListsService.Get,
	"updateList":          groundmail.ListsService.Update,
	"deleteList":          groundmail.ListsService.Remove,
	"listListContacts":    groundmail.ListsService.ListContacts,
	"addListContacts":     groundmail.ListsService.AddContacts,
	"removeListContact":   groundmail.ListsService.RemoveContact,
}

// contactOperations reads the operationIds under every /contacts* and /lists* path.
func contactOperations(contract string) []string {
	var operations []string
	inScope := false
	for _, line := range strings.Split(contract, "\n") {
		line = strings.TrimRight(line, "\r")
		if match := openAPIPathLine.FindStringSubmatch(line); match != nil {
			inScope = strings.HasPrefix(match[1], "/contacts") || strings.HasPrefix(match[1], "/lists")
			continue
		}
		if openAPITopLevelLine.MatchString(line) {
			inScope = false
			continue
		}
		if match := openAPIOperationLine.FindStringSubmatch(line); inScope && match != nil {
			operations = append(operations, match[1])
		}
	}
	return operations
}

func TestEveryContactsAndListsOperationHasAGoMethod(t *testing.T) {
	raw, err := os.ReadFile(openAPIPath)
	if errors.Is(err, os.ErrNotExist) {
		t.Skip("the API contract lives in the monorepo, next to this package")
	}
	if err != nil {
		t.Fatal(err)
	}
	operations := contactOperations(string(raw))
	if len(operations) < len(contactOperationMethods) {
		t.Fatalf("parsed %d /contacts and /lists operations, fewer than the %d mapped", len(operations), len(contactOperationMethods))
	}
	seen := map[string]bool{}
	for _, operation := range operations {
		seen[operation] = true
		if contactOperationMethods[operation] == nil {
			t.Errorf("/contacts or /lists operation %q has no Go method", operation)
		}
	}
	for operation := range contactOperationMethods {
		if !seen[operation] {
			t.Errorf("mapped operation %q is no longer in the API contract", operation)
		}
	}
}
