package groundmail

import (
	"bytes"
	"encoding/json"
	"errors"
	"net/http"
	"net/url"
	"strings"
)

const csvContentType = "text/csv"

// The API answers a batch with 200 and the rows it left out in "errors". A 422 that
// carries per-row errors is returned the same way, so a caller handles one shape.
const unprocessableStatus = http.StatusUnprocessableEntity

// ContactsService manages the people your broadcasts go to. A contact's "status" is read
// live from your suppressions and opt-outs.
type ContactsService struct {
	client *Client

	// Imports adds contacts from a CSV file in the background.
	Imports ContactImportsService
}

// ContactImportsService uploads CSV files of contacts and follows them while rows are
// added in the background.
type ContactImportsService struct{ client *Client }

// ContactListOptions filters ContactsService.List. A zero value leaves a filter out.
type ContactListOptions struct {
	// Limit is 1–100.
	Limit *int
	// Cursor is the previous page's "next_cursor".
	Cursor     string
	Email      string
	ExternalID string
	// List is a list's id or key.
	List string
}

// PageOptions pages through a list. A zero value leaves a field out.
type PageOptions struct {
	// Limit is 1–100.
	Limit *int
	// Cursor is the previous page's "next_cursor".
	Cursor string
}

// ContactImportOptions are the settings for ContactImportsService.Create.
type ContactImportOptions struct {
	// ConsentSource is where these people agreed to get email from you, such as
	// "signup_form". Required.
	ConsentSource string
	// List, a list's id or key, also adds every imported contact to that list.
	List string
	// Filename is shown in the dashboard.
	Filename string
}

// contactsPath is "/<first>/<segment>/...", each segment encoded so an id, a list key or
// an address with "/", "?", "#" or "+" stays one segment.
func contactsPath(first string, segments ...string) string {
	parts := make([]string, 0, len(segments)+2)
	parts = append(parts, "", first)
	for _, segment := range segments {
		parts = append(parts, pathSegment(segment))
	}
	return strings.Join(parts, "/")
}

func pageQuery(opts PageOptions) string {
	values := url.Values{}
	setInt(values, "limit", opts.Limit)
	setIfNotEmpty(values, "cursor", opts.Cursor)
	return encodeQuery(values)
}

// List returns a page of contacts, newest first: "data", "has_more" and "next_cursor".
func (s ContactsService) List(opts ContactListOptions) (map[string]any, error) {
	values := url.Values{}
	setInt(values, "limit", opts.Limit)
	setIfNotEmpty(values, "cursor", opts.Cursor)
	setIfNotEmpty(values, "email", opts.Email)
	setIfNotEmpty(values, "external_id", opts.ExternalID)
	setIfNotEmpty(values, "list", opts.List)
	return s.client.Request(http.MethodGet, "/contacts"+encodeQuery(values), nil, nil)
}

// Create adds a contact, or updates the one with this address, and returns the contact.
// consentSource is where this person agreed to get email from you, such as "signup_form".
// params takes "first_name", "last_name", "external_id", "attributes" and "consent_at";
// fields you leave out keep their values, and "attributes" are merged. params may be nil.
func (s ContactsService) Create(email, consentSource string, params map[string]any) (map[string]any, error) {
	body := make(map[string]any, len(params)+2)
	for key, value := range params {
		body[key] = value
	}
	body["email"] = email
	body["consent_source"] = consentSource
	result, err := s.client.Request(http.MethodPost, "/contacts", body, nil)
	return unwrap(result, err, "contact")
}

// Batch adds or updates up to 1,000 contacts in one request. Each contact is a map as for
// Create; params, such as a top-level "consent_source" that fills rows without their own,
// may be nil. The result has "created", "updated" and "errors": rows that fail come back
// in "errors" by their index, and the rest still go in. A 422 that lists per-row errors
// is returned in the same shape, not as an error. Text is sent as plain UTF-8, so a full
// batch of non-Latin names stays within the 20 MB limit.
func (s ContactsService) Batch(contacts []map[string]any, params map[string]any) (map[string]any, error) {
	if contacts == nil {
		contacts = []map[string]any{}
	}
	body := make(map[string]any, len(params)+1)
	for key, value := range params {
		body[key] = value
	}
	body["contacts"] = contacts
	payload, err := encodeUnescapedJSON(body)
	if err != nil {
		return nil, err
	}
	result, err := s.client.requestRaw(http.MethodPost, "/contacts/batch", payload, jsonContentType, nil)
	if err == nil {
		return result, nil
	}
	var apiErr *Error
	if !errors.As(err, &apiErr) || apiErr.Status != unprocessableStatus {
		return nil, err
	}
	rowErrors, ok := batchRowErrors(apiErr.Details)
	if !ok {
		return nil, err
	}
	return map[string]any{"created": 0, "updated": 0, "errors": rowErrors}, nil
}

// encodeUnescapedJSON is json.Marshal without HTML escaping, so "Zoë <José>" is sent as
// written rather than as "Zoë <José>".
func encodeUnescapedJSON(value any) ([]byte, error) {
	var buf bytes.Buffer
	encoder := json.NewEncoder(&buf)
	encoder.SetEscapeHTML(false)
	if err := encoder.Encode(value); err != nil {
		return nil, err
	}
	// Encode ends the value with a newline that Marshal doesn't add.
	return bytes.TrimSuffix(buf.Bytes(), []byte("\n")), nil
}

// batchRowErrors reads per-row errors from a refused batch's error details: either the
// list itself or {"errors": [...]}.
func batchRowErrors(details any) ([]any, bool) {
	switch typed := details.(type) {
	case []any:
		return typed, true
	case map[string]any:
		rows, ok := typed["errors"].([]any)
		return rows, ok
	}
	return nil, false
}

// Get returns one contact, by id.
func (s ContactsService) Get(id string) (map[string]any, error) {
	result, err := s.client.Request(http.MethodGet, contactsPath("contacts", id), nil, nil)
	return unwrap(result, err, "contact")
}

// Update changes names, "external_id" or "attributes" and returns the contact. A nil value
// clears a field; "attributes" are merged, and "attributes": nil clears them all. The
// address and consent can't change: delete the contact and add it again.
func (s ContactsService) Update(id string, params map[string]any) (map[string]any, error) {
	result, err := s.client.Request(http.MethodPatch, contactsPath("contacts", id), bodyOrEmpty(params), nil)
	return unwrap(result, err, "contact")
}

// Remove deletes a contact and takes it off every list. Unsubscribes and bounces stay on
// record.
func (s ContactsService) Remove(id string) (map[string]any, error) {
	return s.client.Request(http.MethodDelete, contactsPath("contacts", id), nil, nil)
}

// Create uploads a UTF-8 CSV (up to 20 MB) and returns the import, "queued"; call Get
// until it finishes. The first row names the columns: "email" is required, and every
// column other than the standard ones becomes an attribute. The bytes are sent as is.
func (s ContactImportsService) Create(csv []byte, opts ContactImportOptions) (map[string]any, error) {
	values := url.Values{}
	setIfNotEmpty(values, "consent_source", opts.ConsentSource)
	setIfNotEmpty(values, "list", opts.List)
	setIfNotEmpty(values, "filename", opts.Filename)
	if csv == nil {
		csv = []byte{}
	}
	result, err := s.client.requestRaw(http.MethodPost, "/contacts/imports"+encodeQuery(values), csv, csvContentType, nil)
	return unwrap(result, err, "import")
}

// Get returns an import with its progress: "status", row counts and the first rows left out.
func (s ContactImportsService) Get(id string) (map[string]any, error) {
	result, err := s.client.Request(http.MethodGet, contactsPath("contacts", "imports", id), nil, nil)
	return unwrap(result, err, "import")
}

// List returns imports, newest first. Records are kept for 30 days.
func (s ContactImportsService) List(opts PageOptions) (map[string]any, error) {
	return s.client.Request(http.MethodGet, "/contacts/imports"+pageQuery(opts), nil, nil)
}

// Cancel stops an import and returns it. Contacts already added stay.
func (s ContactImportsService) Cancel(id string) (map[string]any, error) {
	result, err := s.client.Request(http.MethodPost, contactsPath("contacts", "imports", id, "cancel"), nil, nil)
	return unwrap(result, err, "import")
}
