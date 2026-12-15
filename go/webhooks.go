package groundmail

import (
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"strconv"
	"strings"
	"time"
)

// DefaultWebhookTolerance is how far a Groundmail-Signature timestamp may be from now,
// either way, before a request counts as a replay.
const DefaultWebhookTolerance = 5 * time.Minute

// maxTimestampDigits covers any real unix time and keeps parsing cheap.
const maxTimestampDigits = 15

// SignWebhookPayload returns the hex v1 signature of payload at timestamp (unix seconds):
// HMAC-SHA256 of "<timestamp>.<payload>" keyed with the endpoint's signing secret.
func SignWebhookPayload(secret string, payload []byte, timestamp int64) string {
	mac := hmac.New(sha256.New, []byte(secret))
	mac.Write([]byte(strconv.FormatInt(timestamp, 10) + "."))
	mac.Write(payload)
	return hex.EncodeToString(mac.Sum(nil))
}

// BuildWebhookSignatureHeader returns a Groundmail-Signature header value
// ("t=<unix>,v1=<hex>"), for testing your own receiver.
func BuildWebhookSignatureHeader(secret string, payload []byte, timestamp int64) string {
	return "t=" + strconv.FormatInt(timestamp, 10) + ",v1=" + SignWebhookPayload(secret, payload, timestamp)
}

// VerifyWebhookSignature checks a Groundmail-Signature header against the raw request
// body (the bytes from io.ReadAll(r.Body), not re-encoded JSON), using the current time.
// A tolerance of zero or less means DefaultWebhookTolerance.
//
// It returns false for a missing or malformed header, a timestamp further than
// tolerance from now in either direction, or a signature that doesn't match.
func VerifyWebhookSignature(secret string, payload []byte, header string, tolerance time.Duration) bool {
	return VerifyWebhookSignatureAt(secret, payload, header, tolerance, time.Now())
}

// VerifyWebhookSignatureAt is VerifyWebhookSignature with the clock passed in, for tests.
func VerifyWebhookSignatureAt(secret string, payload []byte, header string, tolerance time.Duration, now time.Time) bool {
	if header == "" {
		return false
	}
	if tolerance <= 0 {
		tolerance = DefaultWebhookTolerance
	}
	parts := map[string]string{}
	for _, part := range strings.Split(header, ",") {
		key, value, found := strings.Cut(strings.TrimSpace(part), "=")
		if found {
			parts[key] = value
		}
	}
	timestamp, ok := parseWebhookTimestamp(parts["t"])
	if !ok {
		return false
	}
	signature := parts["v1"]
	if len(signature) != hex.EncodedLen(sha256.Size) {
		return false
	}
	if _, err := hex.DecodeString(signature); err != nil {
		return false
	}
	age := now.Unix() - timestamp
	if age < 0 {
		age = -age
	}
	if age > int64(tolerance/time.Second) {
		return false
	}
	expected := SignWebhookPayload(secret, payload, timestamp)
	return hmac.Equal([]byte(signature), []byte(expected))
}

// Verify checks a Groundmail-Signature header against the raw request body; see
// VerifyWebhookSignature.
func (s WebhooksService) Verify(secret string, payload []byte, header string, tolerance time.Duration) bool {
	return VerifyWebhookSignature(secret, payload, header, tolerance)
}

// parseWebhookTimestamp accepts only plain digits, so "+1", "1e9" and "0x10" are refused.
func parseWebhookTimestamp(raw string) (int64, bool) {
	if raw == "" || len(raw) > maxTimestampDigits {
		return 0, false
	}
	for _, c := range raw {
		if c < '0' || c > '9' {
			return 0, false
		}
	}
	timestamp, err := strconv.ParseInt(raw, 10, 64)
	if err != nil || timestamp == 0 {
		return 0, false
	}
	return timestamp, true
}
