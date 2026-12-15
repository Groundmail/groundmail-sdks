package groundmail_test

import (
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"testing"

	groundmail "github.com/Groundmail/groundmail-sdks/go"
)

// External ids are chosen by the customer: "/" and a space must stay inside one segment.
const (
	tenantID        = "acme/co 1"
	encodedTenantID = "acme%2Fco%201"
	tenantDomain    = "mail.acme.com"
)

func TestTenantMethodsSendMethodPathQueryAndBody(t *testing.T) {
	cases := []struct {
		name   string
		call   func(c *groundmail.Client) (map[string]any, error)
		method string
		path   string
		query  string
		// body is the JSON the request must carry, or "" for none.
		body string
	}{
		{
			name: "List with every option",
			call: func(c *groundmail.Client) (map[string]any, error) {
				return c.Tenants.List(groundmail.TenantListOptions{Status: "paused", Limit: intPtr(25), Cursor: "cur_1"})
			},
			method: http.MethodGet, path: "/tenants", query: "cursor=cur_1&limit=25&status=paused",
		},
		{
			name: "List with no options",
			call: func(c *groundmail.Client) (map[string]any, error) {
				return c.Tenants.List(groundmail.TenantListOptions{})
			},
			method: http.MethodGet, path: "/tenants",
		},
		{
			name: "Create",
			call: func(c *groundmail.Client) (map[string]any, error) {
				return c.Tenants.Create(map[string]any{
					"external_id":         "cust_8412",
					"name":                "Acme Inc",
					"default_from_domain": tenantDomain,
					"daily_limit":         nil,
					"metadata":            map[string]any{"plan": "pro"},
				})
			},
			method: http.MethodPost, path: "/tenants",
			body: `{"external_id":"cust_8412","name":"Acme Inc","default_from_domain":"mail.acme.com","daily_limit":null,"metadata":{"plan":"pro"}}`,
		},
		{
			name:   "Get",
			call:   func(c *groundmail.Client) (map[string]any, error) { return c.Tenants.Get(tenantID) },
			method: http.MethodGet, path: "/tenants/" + encodedTenantID,
		},
		{
			name: "Update",
			call: func(c *groundmail.Client) (map[string]any, error) {
				return c.Tenants.Update(tenantID, map[string]any{"name": "Acme", "default_from_domain": nil})
			},
			method: http.MethodPatch, path: "/tenants/" + encodedTenantID,
			body: `{"name":"Acme","default_from_domain":null}`,
		},
		{
			name: "Pause with reason",
			call: func(c *groundmail.Client) (map[string]any, error) {
				return c.Tenants.Pause(tenantID, "Customer asked us to stop")
			},
			method: http.MethodPatch, path: "/tenants/" + encodedTenantID,
			body: `{"status":"paused","reason":"Customer asked us to stop"}`,
		},
		{
			name:   "Pause without reason",
			call:   func(c *groundmail.Client) (map[string]any, error) { return c.Tenants.Pause(tenantID, "") },
			method: http.MethodPatch, path: "/tenants/" + encodedTenantID,
			body: `{"status":"paused"}`,
		},
		{
			name:   "Resume",
			call:   func(c *groundmail.Client) (map[string]any, error) { return c.Tenants.Resume(tenantID) },
			method: http.MethodPatch, path: "/tenants/" + encodedTenantID,
			body: `{"status":"active"}`,
		},
		{
			name:   "Delete",
			call:   func(c *groundmail.Client) (map[string]any, error) { return c.Tenants.Delete(tenantID) },
			method: http.MethodDelete, path: "/tenants/" + encodedTenantID,
		},
		{
			name:   "Stats with days",
			call:   func(c *groundmail.Client) (map[string]any, error) { return c.Tenants.Stats(tenantID, 30) },
			method: http.MethodGet, path: "/tenants/" + encodedTenantID + "/stats", query: "days=30",
		},
		{
			name:   "Stats without days",
			call:   func(c *groundmail.Client) (map[string]any, error) { return c.Tenants.Stats(tenantID, 0) },
			method: http.MethodGet, path: "/tenants/" + encodedTenantID + "/stats",
		},
		{
			name:   "Domains.List",
			call:   func(c *groundmail.Client) (map[string]any, error) { return c.Tenants.Domains.List(tenantID) },
			method: http.MethodGet, path: "/tenants/" + encodedTenantID + "/domains",
		},
		{
			name: "Domains.Assign",
			call: func(c *groundmail.Client) (map[string]any, error) {
				return c.Tenants.Domains.Assign(tenantID, tenantDomain)
			},
			method: http.MethodPost, path: "/tenants/" + encodedTenantID + "/domains",
			body: `{"domain":"mail.acme.com"}`,
		},
		{
			name: "Domains.Unassign",
			call: func(c *groundmail.Client) (map[string]any, error) {
				return c.Tenants.Domains.Unassign(tenantID, "dom/1?x#y")
			},
			method: http.MethodDelete, path: "/tenants/" + encodedTenantID + "/domains/dom%2F1%3Fx%23y",
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			response := map[string]any{"tenant": map[string]any{"id": "tnt_1"}}
			client, requests := recorder(t, response)
			result, err := tc.call(client)
			if err != nil {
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
			// The response comes back as the API sent it, as the Node and Python SDKs return it.
			tenant, ok := result["tenant"].(map[string]any)
			if !ok || tenant["id"] != "tnt_1" {
				t.Fatalf("result = %#v, want the response itself", result)
			}
		})
	}
}

func TestTenantListWithNoOptionsSendsNoQuestionMark(t *testing.T) {
	var requestURI string
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		requestURI = r.RequestURI
		_ = json.NewEncoder(w).Encode(map[string]any{"data": []any{}})
	}))
	defer server.Close()
	client, err := groundmail.NewClient("gm_test", server.URL, server.Client())
	if err != nil {
		t.Fatal(err)
	}
	if _, err := client.Tenants.List(groundmail.TenantListOptions{}); err != nil {
		t.Fatal(err)
	}
	if requestURI != "/tenants" {
		t.Fatalf("request URI = %q, want /tenants", requestURI)
	}
}

func TestTenantNotFoundMapsToNotFound(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusNotFound)
		_ = json.NewEncoder(w).Encode(map[string]any{"error": map[string]any{"code": "not_found", "message": "Tenant not found"}})
	}))
	defer server.Close()
	client, err := groundmail.NewClient("gm_test", server.URL, server.Client())
	if err != nil {
		t.Fatal(err)
	}

	for name, call := range map[string]func() (map[string]any, error){
		"List":             func() (map[string]any, error) { return client.Tenants.List(groundmail.TenantListOptions{}) },
		"Create":           func() (map[string]any, error) { return client.Tenants.Create(map[string]any{"external_id": "x"}) },
		"Get":              func() (map[string]any, error) { return client.Tenants.Get(tenantID) },
		"Update":           func() (map[string]any, error) { return client.Tenants.Update(tenantID, nil) },
		"Pause":            func() (map[string]any, error) { return client.Tenants.Pause(tenantID, "") },
		"Resume":           func() (map[string]any, error) { return client.Tenants.Resume(tenantID) },
		"Delete":           func() (map[string]any, error) { return client.Tenants.Delete(tenantID) },
		"Stats":            func() (map[string]any, error) { return client.Tenants.Stats(tenantID, 7) },
		"Domains.List":     func() (map[string]any, error) { return client.Tenants.Domains.List(tenantID) },
		"Domains.Assign":   func() (map[string]any, error) { return client.Tenants.Domains.Assign(tenantID, tenantDomain) },
		"Domains.Unassign": func() (map[string]any, error) { return client.Tenants.Domains.Unassign(tenantID, tenantDomain) },
	} {
		result, err := call()
		var apiErr *groundmail.Error
		if !errors.As(err, &apiErr) || apiErr.Status != 404 || apiErr.Code != "not_found" || apiErr.Message != "Tenant not found" {
			t.Fatalf("%s: err = %#v, want a 404 not_found *groundmail.Error", name, err)
		}
		if result != nil {
			t.Fatalf("%s: result = %#v, want nil with the error", name, result)
		}
	}
}
