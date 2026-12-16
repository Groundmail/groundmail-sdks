package groundmail

import "net/http"

// ListsService manages the lists of contacts that broadcasts go to. Every method names a
// list by its id or its "key".
type ListsService struct{ client *Client }

// ListMembers names contacts to add to a list, by address or by id (up to 1,000 in all).
type ListMembers struct {
	Emails     []string
	ContactIDs []string
}

// List returns a page of lists, newest first, with each list's "contact_count".
func (s ListsService) List(opts PageOptions) (map[string]any, error) {
	return s.client.Request(http.MethodGet, "/lists"+pageQuery(opts), nil, nil)
}

// Create makes a list and returns it. Its "key", for code, is made from the name and never
// changes. params takes "description" and may be nil. A workspace can have at most 1,000
// lists.
func (s ListsService) Create(name string, params map[string]any) (map[string]any, error) {
	body := make(map[string]any, len(params)+1)
	for key, value := range params {
		body[key] = value
	}
	body["name"] = name
	result, err := s.client.Request(http.MethodPost, "/lists", body, nil)
	return unwrap(result, err, "list")
}

// Get returns one list, by id or key.
func (s ListsService) Get(idOrKey string) (map[string]any, error) {
	result, err := s.client.Request(http.MethodGet, contactsPath("lists", idOrKey), nil, nil)
	return unwrap(result, err, "list")
}

// Update renames a list or changes its "description", and returns it. The key stays the same.
func (s ListsService) Update(idOrKey string, params map[string]any) (map[string]any, error) {
	result, err := s.client.Request(http.MethodPatch, contactsPath("lists", idOrKey), bodyOrEmpty(params), nil)
	return unwrap(result, err, "list")
}

// Remove deletes a list. Its contacts stay.
func (s ListsService) Remove(idOrKey string) (map[string]any, error) {
	return s.client.Request(http.MethodDelete, contactsPath("lists", idOrKey), nil, nil)
}

// ListContacts returns a page of the list's contacts.
func (s ListsService) ListContacts(idOrKey string, opts PageOptions) (map[string]any, error) {
	return s.client.Request(http.MethodGet, contactsPath("lists", idOrKey, "contacts")+pageQuery(opts), nil, nil)
}

// AddContacts adds existing contacts by address or id. Ones already on the list are
// skipped, and ones that aren't contacts come back in "not_found", so a retry is safe.
// The result has "added" and "not_found".
func (s ListsService) AddContacts(idOrKey string, members ListMembers) (map[string]any, error) {
	body := map[string]any{}
	if members.Emails != nil {
		body["emails"] = members.Emails
	}
	if members.ContactIDs != nil {
		body["contact_ids"] = members.ContactIDs
	}
	return s.client.Request(http.MethodPost, contactsPath("lists", idOrKey, "contacts"), body, nil)
}

// RemoveContact takes a contact off the list. The contact stays.
func (s ListsService) RemoveContact(idOrKey, contactID string) (map[string]any, error) {
	return s.client.Request(http.MethodDelete, contactsPath("lists", idOrKey, "contacts", contactID), nil, nil)
}
