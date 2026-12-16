package groundmail

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"runtime"
	"strconv"
	"strings"
	"time"
)

const DefaultAPIBaseURL = "https://api.groundmail.dev"

// Version is this SDK's release. Go tags follow the Python package's version.
const Version = "0.19.0"

// userAgent tells our SDK from a plain HTTP call.
var userAgent = "groundmail-go/" + Version + " go/" + strings.TrimPrefix(runtime.Version(), "go")

type Client struct {
	APIKey     string
	BaseURL    string
	HTTPClient *http.Client

	Emails         EmailsService
	ReceivedEmails ReceivedEmailsService
	Domains        DomainsService
	Webhooks       WebhooksService
	Templates      TemplatesService
	Suppressions   SuppressionsService
	Mailboxes      MailboxesService
	Tenants        TenantsService
	Contacts       ContactsService
	Lists          ListsService
}

func New(apiKey string) (*Client, error) {
	return NewClient(apiKey, DefaultAPIBaseURL, nil)
}

func NewClient(apiKey, baseURL string, httpClient *http.Client) (*Client, error) {
	if !strings.HasPrefix(apiKey, "gm_") {
		return nil, fmt.Errorf("Groundmail API key must start with gm_")
	}
	if httpClient == nil {
		httpClient = http.DefaultClient
	}
	c := &Client{
		APIKey:     apiKey,
		BaseURL:    strings.TrimRight(baseURL, "/"),
		HTTPClient: httpClient,
	}
	c.Emails = EmailsService{client: c}
	c.ReceivedEmails = ReceivedEmailsService{client: c}
	c.Domains = DomainsService{client: c}
	c.Webhooks = WebhooksService{client: c}
	c.Templates = TemplatesService{client: c}
	c.Suppressions = SuppressionsService{client: c}
	c.Mailboxes = MailboxesService{
		client:   c,
		Messages: MailboxMessagesService{client: c},
		Threads:  MailboxThreadsService{client: c},
	}
	c.Tenants = TenantsService{client: c, Domains: TenantDomainsService{client: c}}
	c.Contacts = ContactsService{client: c, Imports: ContactImportsService{client: c}}
	c.Lists = ListsService{client: c}
	return c, nil
}

func (c *Client) Request(method, path string, body any, headers map[string]string) (map[string]any, error) {
	var payload []byte
	if body != nil {
		var err error
		if payload, err = json.Marshal(body); err != nil {
			return nil, err
		}
	}
	return c.send(method, path, payload, body != nil, jsonContentType, headers)
}

// requestRaw is Request for a body that is already encoded, such as a CSV file: content is
// sent as is with contentType. Auth, User-Agent, headers and error mapping are Request's.
func (c *Client) requestRaw(method, path string, content []byte, contentType string, headers map[string]string) (map[string]any, error) {
	return c.send(method, path, content, true, contentType, headers)
}

const jsonContentType = "application/json"

// send does the HTTP for Request and requestRaw. hasBody is false for a request with no
// body at all, which keeps GET and DELETE without one.
func (c *Client) send(method, path string, content []byte, hasBody bool, contentType string, headers map[string]string) (map[string]any, error) {
	var reader io.Reader
	if hasBody {
		reader = bytes.NewReader(content)
	}

	req, err := http.NewRequest(method, c.BaseURL+path, reader)
	if err != nil {
		return nil, err
	}
	req.Header.Set("Authorization", "Bearer "+c.APIKey)
	req.Header.Set("Content-Type", contentType)
	req.Header.Set("User-Agent", userAgent)
	for key, value := range headers {
		req.Header.Set(key, value)
	}

	resp, err := c.HTTPClient.Do(req)
	if err != nil {
		return nil, err
	}
	raw, err := readResponse(resp)
	if err != nil {
		return nil, err
	}

	if len(raw) == 0 {
		return map[string]any{}, nil
	}

	var out map[string]any
	if err := json.Unmarshal(raw, &out); err != nil {
		return nil, err
	}
	return out, nil
}

// ValidateOptions are optional settings for Validate and ValidateBatch.
type ValidateOptions struct {
	// MailboxCheck also confirms the mailbox exists: $0.01 per answer marked
	// "billed". Needs pay as you go or Dedicated and an emails:send key.
	MailboxCheck bool
	// Tenant attributes mailbox checks to one of your tenants (its external id or id).
	Tenant string
}

// Validate checks one address before you accept it (for example on a signup form).
// It's free and sends nothing: syntax, mail server, disposable and role addresses,
// recent hard bounces, and a typo suggestion. The result has "verdict" ("valid",
// "risky" or "invalid"), "reasons" and "suggestion". opts may be nil.
func (c *Client) Validate(email string, opts *ValidateOptions) (map[string]any, error) {
	body := validateBody(opts)
	body["email"] = email
	return c.Request(http.MethodPost, "/validate", body, nil)
}

// ValidateBatch checks up to 100 addresses in one request, each answered as Validate
// would. The result's "data" holds one result per address, in order. opts may be nil.
func (c *Client) ValidateBatch(emails []string, opts *ValidateOptions) (map[string]any, error) {
	body := validateBody(opts)
	body["emails"] = emails
	return c.Request(http.MethodPost, "/validate/batch", body, nil)
}

func validateBody(opts *ValidateOptions) map[string]any {
	body := map[string]any{}
	if opts == nil {
		return body
	}
	if opts.MailboxCheck {
		body["mailbox_check"] = true
	}
	if opts.Tenant != "" {
		body["tenant"] = opts.Tenant
	}
	return body
}

func queryString(params map[string]any) string {
	values := url.Values{}
	for key, value := range params {
		// A nil *int or *bool is a non-nil interface, and fmt.Sprint of a pointer
		// prints its address, so pointers are dereferenced here.
		switch v := value.(type) {
		case nil:
			continue
		case *int:
			if v != nil {
				values.Set(key, strconv.Itoa(*v))
			}
		case *bool:
			if v != nil {
				values.Set(key, strconv.FormatBool(*v))
			}
		default:
			values.Set(key, fmt.Sprint(v))
		}
	}
	return encodeQuery(values)
}

func encodeQuery(values url.Values) string {
	encoded := values.Encode()
	if encoded == "" {
		return ""
	}
	return "?" + encoded
}

type EmailsService struct{ client *Client }

func (s EmailsService) List(limit *int, cursor string) (map[string]any, error) {
	return s.ListWithOptions(EmailListOptions{Limit: limit, Cursor: cursor})
}

// EmailListOptions filters EmailsService.ListWithOptions. Every filter combines
// with the others (AND); a zero value leaves that filter out.
type EmailListOptions struct {
	// Limit is 1–100 (default 25).
	Limit *int
	// Cursor is the previous page's "next_cursor". Pass the same filters with it.
	Cursor string
	// To matches emails with this bare address among their to recipients.
	To string
	// Status matches the email's current status, such as "bounced".
	Status string
	// Tags are "name:value" or "name" (any value); an email must have all of them.
	Tags []string
	// CreatedAfter is inclusive and CreatedBefore exclusive.
	CreatedAfter  *time.Time
	CreatedBefore *time.Time
	// Test lists only test emails (true) or only live ones (false).
	Test   *bool
	Stream string
	Tenant string
}

// ListWithOptions lists sent emails, newest first, filtered by opts. Times are
// sent as RFC 3339 in UTC.
func (s EmailsService) ListWithOptions(opts EmailListOptions) (map[string]any, error) {
	values := url.Values{}
	if opts.Limit != nil {
		values.Set("limit", strconv.Itoa(*opts.Limit))
	}
	setIfNotEmpty(values, "cursor", opts.Cursor)
	setIfNotEmpty(values, "to", opts.To)
	setIfNotEmpty(values, "status", opts.Status)
	for _, tag := range opts.Tags {
		if tag != "" {
			values.Add("tag", tag)
		}
	}
	if opts.CreatedAfter != nil {
		values.Set("created_after", opts.CreatedAfter.UTC().Format(time.RFC3339Nano))
	}
	if opts.CreatedBefore != nil {
		values.Set("created_before", opts.CreatedBefore.UTC().Format(time.RFC3339Nano))
	}
	if opts.Test != nil {
		values.Set("test", strconv.FormatBool(*opts.Test))
	}
	setIfNotEmpty(values, "stream", opts.Stream)
	setIfNotEmpty(values, "tenant", opts.Tenant)
	return s.client.Request(http.MethodGet, "/emails"+encodeQuery(values), nil, nil)
}

func setIfNotEmpty(values url.Values, key, value string) {
	if value != "" {
		values.Set(key, value)
	}
}

func (s EmailsService) Get(id string) (map[string]any, error) {
	return s.client.Request(http.MethodGet, "/emails/"+url.PathEscape(id), nil, nil)
}

func (s EmailsService) Send(body map[string]any) (map[string]any, error) {
	headers := map[string]string{}
	if key, ok := body["idempotency_key"].(string); ok && key != "" {
		headers["Idempotency-Key"] = key
	}
	if key, ok := body["idempotencyKey"].(string); ok && key != "" {
		headers["Idempotency-Key"] = key
	}
	return s.client.Request(http.MethodPost, "/emails", body, headers)
}

func (s EmailsService) Batch(emails []map[string]any) (map[string]any, error) {
	return s.client.Request(http.MethodPost, "/emails/batch", map[string]any{"emails": emails}, nil)
}

func (s EmailsService) Cancel(id string) (map[string]any, error) {
	return s.client.Request(http.MethodPatch, "/emails/"+url.PathEscape(id), map[string]any{"cancel": true}, nil)
}

func (s EmailsService) Resend(id string) (map[string]any, error) {
	return s.client.Request(http.MethodPost, "/emails/"+url.PathEscape(id)+"/resend", nil, nil)
}

func (s EmailsService) TestWebhook(body map[string]any) (map[string]any, error) {
	return s.client.Request(http.MethodPost, "/emails/test", body, nil)
}

func (s EmailsService) Insights(window string) (map[string]any, error) {
	if window == "" {
		window = "30d"
	}
	return s.client.Request(http.MethodGet, "/deliverability"+queryString(map[string]any{"window": window}), nil, nil)
}

type ReceivedEmailsService struct{ client *Client }

func (s ReceivedEmailsService) List(limit *int, cursor string) (map[string]any, error) {
	return s.ListWithOptions(ReceivedEmailListOptions{Limit: limit, Cursor: cursor})
}

// ReceivedEmailListOptions filters ReceivedEmailsService.ListWithOptions. Every
// filter combines with the others (AND); a zero value leaves that filter out.
type ReceivedEmailListOptions struct {
	// Limit is 1–100 (default 25).
	Limit *int
	// Cursor is the previous page's "next_cursor". Pass the same filters with it.
	Cursor string
	// Domain is a receiving domain, such as "acme.com".
	Domain string
	// InReplyToEmail is the id of a sent email the message replies to.
	InReplyToEmail string
	// To matches received emails with this bare address among their recipients.
	To string
	// From matches the sender's bare address.
	From string
	// ReceivedAfter is inclusive and ReceivedBefore exclusive.
	ReceivedAfter  *time.Time
	ReceivedBefore *time.Time
}

// ListWithOptions lists received emails, newest first, filtered by opts. Times are
// sent as RFC 3339 in UTC.
func (s ReceivedEmailsService) ListWithOptions(opts ReceivedEmailListOptions) (map[string]any, error) {
	values := url.Values{}
	if opts.Limit != nil {
		values.Set("limit", strconv.Itoa(*opts.Limit))
	}
	setIfNotEmpty(values, "cursor", opts.Cursor)
	setIfNotEmpty(values, "domain", opts.Domain)
	setIfNotEmpty(values, "in_reply_to_email", opts.InReplyToEmail)
	setIfNotEmpty(values, "to", opts.To)
	setIfNotEmpty(values, "from", opts.From)
	if opts.ReceivedAfter != nil {
		values.Set("received_after", opts.ReceivedAfter.UTC().Format(time.RFC3339Nano))
	}
	if opts.ReceivedBefore != nil {
		values.Set("received_before", opts.ReceivedBefore.UTC().Format(time.RFC3339Nano))
	}
	return s.client.Request(http.MethodGet, "/received-emails"+encodeQuery(values), nil, nil)
}

func (s ReceivedEmailsService) Get(id string) (map[string]any, error) {
	return s.client.Request(http.MethodGet, "/received-emails/"+url.PathEscape(id), nil, nil)
}

// RetryForward sends a routed email to its route's URL or forwarding address again.
func (s ReceivedEmailsService) RetryForward(id string) (map[string]any, error) {
	return s.client.Request(http.MethodPost, "/received-emails/"+url.PathEscape(id)+"/forward/retry", nil, nil)
}

type DomainsService struct{ client *Client }

func (s DomainsService) List(limit *int, cursor string, inboundEnabled *bool) (map[string]any, error) {
	params := map[string]any{"limit": limit, "cursor": nilString(cursor), "inbound_enabled": inboundEnabled}
	return s.client.Request(http.MethodGet, "/domains"+queryString(params), nil, nil)
}

func (s DomainsService) Get(idOrName string) (map[string]any, error) {
	return s.client.Request(http.MethodGet, "/domains/"+url.PathEscape(idOrName), nil, nil)
}

func (s DomainsService) Create(name string, inboundEnabled *bool) (map[string]any, error) {
	body := map[string]any{"name": name}
	if inboundEnabled != nil {
		body["inbound_enabled"] = *inboundEnabled
	}
	return s.client.Request(http.MethodPost, "/domains", body, nil)
}

func (s DomainsService) Verify(idOrName string) (map[string]any, error) {
	return s.client.Request(http.MethodPost, "/domains/"+url.PathEscape(idOrName), map[string]any{"action": "verify"}, nil)
}

func (s DomainsService) Apply(idOrName, provider string, credentials map[string]any) (map[string]any, error) {
	if provider == "" {
		provider = "cloudflare"
	}
	body := map[string]any{"action": "apply", "provider": provider}
	if credentials != nil {
		body["credentials"] = credentials
	}
	return s.client.Request(http.MethodPost, "/domains/"+url.PathEscape(idOrName), body, nil)
}

func (s DomainsService) Update(idOrName string, body map[string]any) (map[string]any, error) {
	return s.client.Request(http.MethodPatch, "/domains/"+url.PathEscape(idOrName), body, nil)
}

func (s DomainsService) Delete(idOrName string) (map[string]any, error) {
	return s.client.Request(http.MethodDelete, "/domains/"+url.PathEscape(idOrName), nil, nil)
}

type WebhooksService struct{ client *Client }

func (s WebhooksService) List(limit *int, cursor string) (map[string]any, error) {
	params := map[string]any{"limit": limit, "cursor": nilString(cursor)}
	return s.client.Request(http.MethodGet, "/webhooks"+queryString(params), nil, nil)
}

func (s WebhooksService) Get(id string) (map[string]any, error) {
	return s.client.Request(http.MethodGet, "/webhooks/"+url.PathEscape(id), nil, nil)
}

func (s WebhooksService) Create(body map[string]any) (map[string]any, error) {
	return s.client.Request(http.MethodPost, "/webhooks", body, nil)
}

func (s WebhooksService) Update(id string, body map[string]any) (map[string]any, error) {
	return s.client.Request(http.MethodPatch, "/webhooks/"+url.PathEscape(id), body, nil)
}

func (s WebhooksService) Delete(id string) (map[string]any, error) {
	return s.client.Request(http.MethodDelete, "/webhooks/"+url.PathEscape(id), nil, nil)
}

type TemplatesService struct{ client *Client }

func (s TemplatesService) List(limit *int, cursor, status string) (map[string]any, error) {
	params := map[string]any{"limit": limit, "cursor": nilString(cursor), "status": nilString(status)}
	return s.client.Request(http.MethodGet, "/templates"+queryString(params), nil, nil)
}

func (s TemplatesService) Get(idOrAlias string) (map[string]any, error) {
	return s.client.Request(http.MethodGet, "/templates/"+url.PathEscape(idOrAlias), nil, nil)
}

func (s TemplatesService) Create(body map[string]any) (map[string]any, error) {
	return s.client.Request(http.MethodPost, "/templates", body, nil)
}

func (s TemplatesService) Update(idOrAlias string, body map[string]any) (map[string]any, error) {
	return s.client.Request(http.MethodPatch, "/templates/"+url.PathEscape(idOrAlias), body, nil)
}

func (s TemplatesService) Delete(idOrAlias string) (map[string]any, error) {
	return s.client.Request(http.MethodDelete, "/templates/"+url.PathEscape(idOrAlias), nil, nil)
}

func (s TemplatesService) Publish(idOrAlias string) (map[string]any, error) {
	return s.client.Request(http.MethodPost, "/templates/"+url.PathEscape(idOrAlias), map[string]any{"action": "publish"}, nil)
}

type SuppressionsService struct{ client *Client }

func (s SuppressionsService) List(limit *int, cursor, email string) (map[string]any, error) {
	params := map[string]any{"limit": limit, "cursor": nilString(cursor), "email": nilString(email)}
	return s.client.Request(http.MethodGet, "/suppressions"+queryString(params), nil, nil)
}

func (s SuppressionsService) Create(body map[string]any) (map[string]any, error) {
	return s.client.Request(http.MethodPost, "/suppressions", body, nil)
}

func (s SuppressionsService) Remove(idOrEmail string) (map[string]any, error) {
	if strings.Contains(idOrEmail, "@") {
		return s.client.Request(http.MethodDelete, "/suppressions"+queryString(map[string]any{"email": idOrEmail}), nil, nil)
	}
	return s.client.Request(http.MethodDelete, "/suppressions/"+url.PathEscape(idOrEmail), nil, nil)
}

func nilString(value string) any {
	if value == "" {
		return nil
	}
	return value
}
