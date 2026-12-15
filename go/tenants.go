package groundmail

import (
	"net/http"
	"net/url"
	"strconv"
	"strings"
)

// TenantsService manages tenants: one per customer of your platform, each with its own
// domains, suppression list, stats, pause switch and daily limit. Every method takes the
// tenant's external id (your id for the customer) or its Groundmail id, and returns the
// response as the API sends it ({"tenant": {...}}, {"data": [...]}, ...).
type TenantsService struct {
	client *Client

	// Domains manages the domains a tenant owns.
	Domains TenantDomainsService
}

// TenantDomainsService manages the domains a tenant owns. Only that tenant can send from them.
type TenantDomainsService struct{ client *Client }

// TenantListOptions filters TenantsService.List. A zero value leaves a filter out.
type TenantListOptions struct {
	// Status lists only "active" or "paused" tenants.
	Status string
	// Limit is 1–100.
	Limit *int
	// Cursor is the previous page's "next_cursor".
	Cursor string
}

// tenantPath is "/tenants/<tenant>/...", each part encoded so an external id such as
// "acme/co 1" stays one segment.
func tenantPath(tenant string, rest ...string) string {
	parts := make([]string, 0, len(rest)+2)
	parts = append(parts, "/tenants", pathSegment(tenant))
	for _, part := range rest {
		parts = append(parts, pathSegment(part))
	}
	return strings.Join(parts, "/")
}

// List returns a page of tenants: "data", "has_more" and "next_cursor".
func (s TenantsService) List(opts TenantListOptions) (map[string]any, error) {
	values := url.Values{}
	setInt(values, "limit", opts.Limit)
	setIfNotEmpty(values, "cursor", opts.Cursor)
	setIfNotEmpty(values, "status", opts.Status)
	return s.client.Request(http.MethodGet, "/tenants"+encodeQuery(values), nil, nil)
}

// Create adds a tenant and returns {"tenant": {...}}. body takes "external_id" (your id
// for the customer), "name", "default_from_domain", "stream_policy", "daily_limit" and
// "metadata"; other fields are sent as given.
func (s TenantsService) Create(body map[string]any) (map[string]any, error) {
	return s.client.Request(http.MethodPost, "/tenants", bodyOrEmpty(body), nil)
}

// Get returns {"tenant": {...}}.
func (s TenantsService) Get(tenant string) (map[string]any, error) {
	return s.client.Request(http.MethodGet, tenantPath(tenant), nil, nil)
}

// Update changes the tenant and returns {"tenant": {...}}. A nil value clears a field.
func (s TenantsService) Update(tenant string, body map[string]any) (map[string]any, error) {
	return s.client.Request(http.MethodPatch, tenantPath(tenant), bodyOrEmpty(body), nil)
}

// Pause stops the tenant's new sends until you resume it. reason, if not empty, is kept
// with the pause.
func (s TenantsService) Pause(tenant, reason string) (map[string]any, error) {
	body := map[string]any{"status": "paused"}
	if reason != "" {
		body["reason"] = reason
	}
	return s.Update(tenant, body)
}

// Resume lets a tenant you paused send again. A tenant Groundmail paused ("pause_source"
// "automated" or "admin") can't be resumed this way: contact support.
func (s TenantsService) Resume(tenant string) (map[string]any, error) {
	return s.Update(tenant, map[string]any{"status": "active"})
}

// Delete deletes a tenant and its suppression list. Its domains go back to the account,
// its emails keep their history, and API keys limited to it stop working.
func (s TenantsService) Delete(tenant string) (map[string]any, error) {
	return s.client.Request(http.MethodDelete, tenantPath(tenant), nil, nil)
}

// Stats returns email counts and rates over the last days (1 to 90; 0 means the
// default, 7), plus the tenant's ramp today.
func (s TenantsService) Stats(tenant string, days int) (map[string]any, error) {
	query := ""
	if days != 0 {
		query = "?days=" + strconv.Itoa(days)
	}
	return s.client.Request(http.MethodGet, tenantPath(tenant, "stats")+query, nil, nil)
}

// List returns the tenant's domains, in "data".
func (s TenantDomainsService) List(tenant string) (map[string]any, error) {
	return s.client.Request(http.MethodGet, tenantPath(tenant, "domains"), nil, nil)
}

// Assign gives an existing domain of the account (name or id) to the tenant and returns
// {"domain": {...}}.
func (s TenantDomainsService) Assign(tenant, domain string) (map[string]any, error) {
	return s.client.Request(http.MethodPost, tenantPath(tenant, "domains"), map[string]any{"domain": domain}, nil)
}

// Unassign gives the tenant's domain (name or id) back to the whole account. The domain
// itself stays.
func (s TenantDomainsService) Unassign(tenant, domain string) (map[string]any, error) {
	return s.client.Request(http.MethodDelete, tenantPath(tenant, "domains", domain), nil, nil)
}
