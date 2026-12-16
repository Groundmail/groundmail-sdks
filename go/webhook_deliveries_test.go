package groundmail_test

import (
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"reflect"
	"testing"

	groundmail "github.com/Groundmail/groundmail-sdks/go"
)

// Ids go into the path: "/" and a space must stay inside one segment.
const (
	webhookID        = "wh/1"
	encodedWebhookID = "wh%2F1"
	deliveryID       = "del/9 x"
	encodedDelivery  = "del%2F9%20x"
)

// rawRecorder answers every request with response and keeps each request URI as sent.
func rawRecorder(t *testing.T, response any) (*groundmail.Client, *[]string, *[]string) {
	t.Helper()
	var methods, uris []string
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		methods = append(methods, r.Method)
		uris = append(uris, r.RequestURI)
		_ = json.NewEncoder(w).Encode(response)
	}))
	t.Cleanup(server.Close)
	client, err := groundmail.NewClient("gm_test", server.URL, server.Client())
	if err != nil {
		t.Fatal(err)
	}
	return client, &methods, &uris
}

func TestRotateSecretPostsAndReturnsWebhookAndSecret(t *testing.T) {
	response := map[string]any{
		"webhook": map[string]any{"id": "wh_1", "url": "https://example.com/hook"},
		"secret":  "whsec_new",
	}
	client, requests := recorder(t, response)
	result, err := client.Webhooks.RotateSecret(webhookID)
	if err != nil {
		t.Fatal(err)
	}
	got := (*requests)[0]
	if got.Method != http.MethodPost || got.Path != "/webhooks/"+encodedWebhookID+"/secret" {
		t.Fatalf("request = %s %s", got.Method, got.Path)
	}
	assertJSONBody(t, got.Body, "")
	if auth := got.Headers.Get("Authorization"); auth != "Bearer gm_test" {
		t.Fatalf("Authorization = %q", auth)
	}
	if !reflect.DeepEqual(result, response) {
		t.Fatalf("result = %#v, want %#v", result, response)
	}
	if result["secret"] != "whsec_new" {
		t.Fatalf("secret = %#v", result["secret"])
	}
}

func TestListDeliveriesSendsEveryFilter(t *testing.T) {
	page := map[string]any{
		"deliveries":  []any{map[string]any{"id": "del_1", "status": "failed"}},
		"has_more":    true,
		"next_cursor": "cur_2",
	}
	client, methods, uris := rawRecorder(t, page)
	result, err := client.Webhooks.ListDeliveries(webhookID, &groundmail.ListWebhookDeliveriesOptions{
		Status:  "failed",
		Event:   "email.bounced",
		EmailID: "msg_1",
		Q:       "ada@example.com",
		Test:    boolPtr(false),
		Limit:   intPtr(25),
		Cursor:  "cur_1",
	})
	if err != nil {
		t.Fatal(err)
	}
	want := "/webhooks/" + encodedWebhookID + "/deliveries" +
		"?cursor=cur_1&email_id=msg_1&event=email.bounced&limit=25&q=ada%40example.com&status=failed&test=false"
	if (*methods)[0] != http.MethodGet || (*uris)[0] != want {
		t.Fatalf("request = %s %s, want GET %s", (*methods)[0], (*uris)[0], want)
	}
	if !reflect.DeepEqual(result["deliveries"], page["deliveries"]) || result["next_cursor"] != "cur_2" {
		t.Fatalf("result = %#v", result)
	}
}

func TestListDeliveriesSendsTestTrue(t *testing.T) {
	client, _, uris := rawRecorder(t, map[string]any{"deliveries": []any{}})
	if _, err := client.Webhooks.ListDeliveries(webhookID, &groundmail.ListWebhookDeliveriesOptions{Test: boolPtr(true)}); err != nil {
		t.Fatal(err)
	}
	if want := "/webhooks/" + encodedWebhookID + "/deliveries?test=true"; (*uris)[0] != want {
		t.Fatalf("request URI = %q, want %q", (*uris)[0], want)
	}
}

func TestListDeliveriesWithNilOrEmptyOptionsSendsNoQuery(t *testing.T) {
	page := map[string]any{"deliveries": []any{}, "has_more": false, "next_cursor": nil}
	for name, opts := range map[string]*groundmail.ListWebhookDeliveriesOptions{
		"nil":   nil,
		"empty": {},
	} {
		client, _, uris := rawRecorder(t, page)
		result, err := client.Webhooks.ListDeliveries(webhookID, opts)
		if err != nil {
			t.Fatalf("%s: %v", name, err)
		}
		if want := "/webhooks/" + encodedWebhookID + "/deliveries"; (*uris)[0] != want {
			t.Fatalf("%s: request URI = %q, want %q", name, (*uris)[0], want)
		}
		deliveries, ok := result["deliveries"].([]any)
		if !ok || len(deliveries) != 0 {
			t.Fatalf("%s: deliveries = %#v, want an empty list", name, result["deliveries"])
		}
		if cursor, present := result["next_cursor"]; !present || cursor != nil {
			t.Fatalf("%s: next_cursor = %#v, want null", name, cursor)
		}
	}
}

func TestGetAndResendDeliveryEncodeBothIds(t *testing.T) {
	cases := []struct {
		name   string
		call   func(c *groundmail.Client) (map[string]any, error)
		method string
		uri    string
	}{
		{
			name: "GetDelivery",
			call: func(c *groundmail.Client) (map[string]any, error) {
				return c.Webhooks.GetDelivery(webhookID, deliveryID)
			},
			method: http.MethodGet,
			uri:    "/webhooks/" + encodedWebhookID + "/deliveries/" + encodedDelivery,
		},
		{
			name: "ResendDelivery",
			call: func(c *groundmail.Client) (map[string]any, error) {
				return c.Webhooks.ResendDelivery(webhookID, deliveryID)
			},
			method: http.MethodPost,
			uri:    "/webhooks/" + encodedWebhookID + "/deliveries/" + encodedDelivery + "/resend",
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			response := map[string]any{"delivery": map[string]any{"id": "del_10", "status": "pending"}}
			client, methods, uris := rawRecorder(t, response)
			result, err := tc.call(client)
			if err != nil {
				t.Fatal(err)
			}
			if (*methods)[0] != tc.method || (*uris)[0] != tc.uri {
				t.Fatalf("request = %s %s, want %s %s", (*methods)[0], (*uris)[0], tc.method, tc.uri)
			}
			if !reflect.DeepEqual(result, response) {
				t.Fatalf("result = %#v, want %#v", result, response)
			}
		})
	}
}

func TestWebhookDeliveryNotFoundMapsToNotFound(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusNotFound)
		_ = json.NewEncoder(w).Encode(map[string]any{"error": map[string]any{"code": "not_found", "message": "Delivery not found"}})
	}))
	defer server.Close()
	client, err := groundmail.NewClient("gm_test", server.URL, server.Client())
	if err != nil {
		t.Fatal(err)
	}

	for name, call := range map[string]func() (map[string]any, error){
		"RotateSecret":   func() (map[string]any, error) { return client.Webhooks.RotateSecret(webhookID) },
		"ListDeliveries": func() (map[string]any, error) { return client.Webhooks.ListDeliveries(webhookID, nil) },
		"GetDelivery":    func() (map[string]any, error) { return client.Webhooks.GetDelivery(webhookID, deliveryID) },
		"ResendDelivery": func() (map[string]any, error) { return client.Webhooks.ResendDelivery(webhookID, deliveryID) },
	} {
		result, err := call()
		var apiErr *groundmail.Error
		if !errors.As(err, &apiErr) || apiErr.Status != 404 || apiErr.Code != "not_found" || apiErr.Message != "Delivery not found" {
			t.Fatalf("%s: err = %#v, want a 404 not_found *groundmail.Error", name, err)
		}
		if result != nil {
			t.Fatalf("%s: result = %#v, want nil with the error", name, result)
		}
	}
}
