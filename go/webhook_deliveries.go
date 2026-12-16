package groundmail

import (
	"net/http"
	"net/url"
	"strings"
)

// ListWebhookDeliveriesOptions filters WebhooksService.ListDeliveries. Every filter
// combines with the others (AND); a zero value leaves that filter out, and a nil
// *ListWebhookDeliveriesOptions sends none.
type ListWebhookDeliveriesOptions struct {
	// Status is a delivery status, e.g. "failed".
	Status string
	// Event is an event type, e.g. "email.bounced".
	Event string
	// EmailID lists only deliveries about this email.
	EmailID string
	// Q is an exact email id or part of a recipient address.
	Q string
	// Test set to false leaves out test events; true lists only them.
	Test *bool
	// Limit is 1–100.
	Limit *int
	// Cursor is the previous page's "next_cursor".
	Cursor string
}

// webhookPath is "/webhooks/<id>/...", each part encoded so an id such as "wh/1" stays
// one segment ("wh%2F1").
func webhookPath(id string, rest ...string) string {
	parts := make([]string, 0, len(rest)+2)
	parts = append(parts, "/webhooks", pathSegment(id))
	for _, part := range rest {
		parts = append(parts, pathSegment(part))
	}
	return strings.Join(parts, "/")
}

// RotateSecret replaces the endpoint's signing secret and returns {"webhook": {...},
// "secret": "whsec_..."}. The new secret is returned only once. The old one stops
// working immediately, including for retries already queued, so update your receiver
// right away and resend any deliveries that failed in between. Each call makes another
// new secret.
func (s WebhooksService) RotateSecret(id string) (map[string]any, error) {
	return s.client.Request(http.MethodPost, webhookPath(id, "secret"), nil, nil)
}

// ListDeliveries returns a page of the endpoint's delivery log, newest first:
// "deliveries", "has_more" and "next_cursor" (nil on the last page). Deliveries are kept
// 30 days. opts may be nil.
func (s WebhooksService) ListDeliveries(id string, opts *ListWebhookDeliveriesOptions) (map[string]any, error) {
	values := url.Values{}
	if opts != nil {
		setInt(values, "limit", opts.Limit)
		setIfNotEmpty(values, "cursor", opts.Cursor)
		setIfNotEmpty(values, "status", opts.Status)
		setIfNotEmpty(values, "event", opts.Event)
		setIfNotEmpty(values, "email_id", opts.EmailID)
		setIfNotEmpty(values, "q", opts.Q)
		setBool(values, "test", opts.Test)
	}
	return s.client.Request(http.MethodGet, webhookPath(id, "deliveries")+encodeQuery(values), nil, nil)
}

// GetDelivery returns {"delivery": {...}}: one delivery with every attempt, the payload
// sent and what your server replied.
func (s WebhooksService) GetDelivery(id, deliveryID string) (map[string]any, error) {
	return s.client.Request(http.MethodGet, webhookPath(id, "deliveries", deliveryID), nil, nil)
}

// ResendDelivery sends the same payload again as a new delivery, signed afresh, and
// returns {"delivery": {...}} for the new one. The original delivery is unchanged.
func (s WebhooksService) ResendDelivery(id, deliveryID string) (map[string]any, error) {
	return s.client.Request(http.MethodPost, webhookPath(id, "deliveries", deliveryID, "resend"), nil, nil)
}
