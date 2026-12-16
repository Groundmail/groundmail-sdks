package groundmail_test

import (
	"net/http"
	"testing"

	groundmail "github.com/Groundmail/groundmail-sdks/go"
)

// A list key a customer typed must stay one segment.
const (
	listKey        = "news/letter+vip"
	encodedListKey = "news%2Fletter%2Bvip"
)

func TestListMethodsSendMethodPathQueryAndBody(t *testing.T) {
	runSDKCalls(t, []sdkCall{
		{
			name: "List with every option",
			call: func(c *groundmail.Client) (map[string]any, error) {
				return c.Lists.List(groundmail.PageOptions{Limit: intPtr(20), Cursor: "cur_1"})
			},
			method: http.MethodGet, path: "/lists", query: "cursor=cur_1&limit=20",
		},
		{
			name:   "List with no options",
			call:   func(c *groundmail.Client) (map[string]any, error) { return c.Lists.List(groundmail.PageOptions{}) },
			method: http.MethodGet, path: "/lists",
		},
		{
			name: "Create",
			call: func(c *groundmail.Client) (map[string]any, error) {
				return c.Lists.Create("Newsletter", map[string]any{"description": "Monthly news"})
			},
			method: http.MethodPost, path: "/lists",
			body: `{"name":"Newsletter","description":"Monthly news"}`,
		},
		{
			name:   "Create with no params",
			call:   func(c *groundmail.Client) (map[string]any, error) { return c.Lists.Create("Newsletter", nil) },
			method: http.MethodPost, path: "/lists",
			body: `{"name":"Newsletter"}`,
		},
		{
			name:   "Get",
			call:   func(c *groundmail.Client) (map[string]any, error) { return c.Lists.Get(listKey) },
			method: http.MethodGet, path: "/lists/" + encodedListKey,
		},
		{
			name: "Update",
			call: func(c *groundmail.Client) (map[string]any, error) {
				return c.Lists.Update(listKey, map[string]any{"description": nil})
			},
			method: http.MethodPatch, path: "/lists/" + encodedListKey,
			body: `{"description":null}`,
		},
		{
			name:   "Remove",
			call:   func(c *groundmail.Client) (map[string]any, error) { return c.Lists.Remove(listKey) },
			method: http.MethodDelete, path: "/lists/" + encodedListKey,
		},
		{
			name: "ListContacts",
			call: func(c *groundmail.Client) (map[string]any, error) {
				return c.Lists.ListContacts(listKey, groundmail.PageOptions{Limit: intPtr(5), Cursor: "cur_3"})
			},
			method: http.MethodGet, path: "/lists/" + encodedListKey + "/contacts", query: "cursor=cur_3&limit=5",
		},
		{
			name: "AddContacts by address and id",
			call: func(c *groundmail.Client) (map[string]any, error) {
				return c.Lists.AddContacts(listKey, groundmail.ListMembers{Emails: []string{"ada@x.dev"}, ContactIDs: []string{"con_1"}})
			},
			method: http.MethodPost, path: "/lists/" + encodedListKey + "/contacts",
			body: `{"emails":["ada@x.dev"],"contact_ids":["con_1"]}`,
		},
		{
			name: "AddContacts by address only",
			call: func(c *groundmail.Client) (map[string]any, error) {
				return c.Lists.AddContacts(listKey, groundmail.ListMembers{Emails: []string{"ada@x.dev"}})
			},
			method: http.MethodPost, path: "/lists/" + encodedListKey + "/contacts",
			body: `{"emails":["ada@x.dev"]}`,
		},
		{
			name:   "RemoveContact",
			call:   func(c *groundmail.Client) (map[string]any, error) { return c.Lists.RemoveContact(listKey, contactID) },
			method: http.MethodDelete, path: "/lists/" + encodedListKey + "/contacts/" + encodedContactID,
		},
	})
}

func TestListMethodsReturnTheListItself(t *testing.T) {
	client, _ := recorder(t, contactsResponse)
	list, err := client.Lists.Create("Newsletter", nil)
	if err != nil {
		t.Fatal(err)
	}
	if list["id"] != "lst_1" {
		t.Fatalf("Create returned %#v, want the list itself", list)
	}
}
