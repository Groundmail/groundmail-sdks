package groundmail_test

import (
	"strconv"
	"strings"
	"testing"
	"time"

	groundmail "github.com/Groundmail/groundmail-sdks/go"
)

// The shared vector, signed by the Node SDK: every SDK's tests assert these same literals.
const (
	vectorSecret    = "whsec_shared_test_vector"
	vectorBody      = `{"type":"email.delivered","created_at":"2026-12-15T12:00:00.000Z","data":{"email_id":"msg_vector_1","to":["ada@example.com"]}}`
	vectorTimestamp = 1765800000
	vectorSignature = "01c682240da9a327af1aa8d1bc9f925a7c6f79106ba0f1bf2f53f2f4a0281a4c"
)

var vectorHeader = "t=" + strconv.Itoa(vectorTimestamp) + ",v1=" + vectorSignature

func at(offset time.Duration) time.Time {
	return time.Unix(vectorTimestamp, 0).Add(offset)
}

func TestSignsTheSharedVector(t *testing.T) {
	if got := groundmail.SignWebhookPayload(vectorSecret, []byte(vectorBody), vectorTimestamp); got != vectorSignature {
		t.Fatalf("signature = %s, want %s", got, vectorSignature)
	}
	if got := groundmail.BuildWebhookSignatureHeader(vectorSecret, []byte(vectorBody), vectorTimestamp); got != vectorHeader {
		t.Fatalf("header = %s, want %s", got, vectorHeader)
	}
}

func TestVerifiesTheSharedVectorAtItsTimestamp(t *testing.T) {
	if !groundmail.VerifyWebhookSignatureAt(vectorSecret, []byte(vectorBody), vectorHeader, 5*time.Minute, at(0)) {
		t.Fatal("expected the shared vector to verify")
	}
}

func TestAcceptsSpacesAfterCommas(t *testing.T) {
	header := "t=" + strconv.Itoa(vectorTimestamp) + ", v1=" + vectorSignature
	if !groundmail.VerifyWebhookSignatureAt(vectorSecret, []byte(vectorBody), header, 5*time.Minute, at(0)) {
		t.Fatal("expected a space after the comma to verify")
	}
}

func TestAcceptsUpToTheTolerance(t *testing.T) {
	for _, offset := range []time.Duration{300 * time.Second, -300 * time.Second} {
		if !groundmail.VerifyWebhookSignatureAt(vectorSecret, []byte(vectorBody), vectorHeader, 5*time.Minute, at(offset)) {
			t.Fatalf("expected %s to be within tolerance", offset)
		}
	}
	if groundmail.VerifyWebhookSignatureAt(vectorSecret, []byte(vectorBody), vectorHeader, 10*time.Second, at(11*time.Second)) {
		t.Fatal("expected a custom tolerance to apply")
	}
	if !groundmail.VerifyWebhookSignatureAt(vectorSecret, []byte(vectorBody), vectorHeader, 0, at(300*time.Second)) {
		t.Fatal("expected a zero tolerance to mean the default")
	}
}

func TestRejectsBadSignatures(t *testing.T) {
	ts := strconv.Itoa(vectorTimestamp)
	cases := []struct {
		name   string
		secret string
		body   string
		header string
		now    time.Time
	}{
		{"tampered body", vectorSecret, vectorBody + " ", vectorHeader, at(0)},
		{"wrong secret", "whsec_wrong", vectorBody, vectorHeader, at(0)},
		{"301s late", vectorSecret, vectorBody, vectorHeader, at(301 * time.Second)},
		{"301s early", vectorSecret, vectorBody, vectorHeader, at(-301 * time.Second)},
		{"empty header", vectorSecret, vectorBody, "", at(0)},
		{"malformed header", vectorSecret, vectorBody, "garbage", at(0)},
		{"only separators", vectorSecret, vectorBody, ",,,=,", at(0)},
		{"missing t", vectorSecret, vectorBody, "v1=" + vectorSignature, at(0)},
		{"missing v1", vectorSecret, vectorBody, "t=" + ts, at(0)},
		{"non-numeric t", vectorSecret, vectorBody, "t=abc,v1=" + vectorSignature, at(0)},
		{"signed t", vectorSecret, vectorBody, "t=+" + ts + ",v1=" + vectorSignature, at(0)},
		{"zero t", vectorSecret, vectorBody, "t=0,v1=" + vectorSignature, time.Unix(0, 0)},
		{"short signature", vectorSecret, vectorBody, "t=" + ts + ",v1=" + vectorSignature[:62], at(0)},
		{"long signature", vectorSecret, vectorBody, "t=" + ts + ",v1=" + vectorSignature + "00", at(0)},
		{"non-hex signature", vectorSecret, vectorBody, "t=" + ts + ",v1=" + strings.Repeat("z", 64), at(0)},
		{"huge t", vectorSecret, vectorBody, "t=" + strings.Repeat("9", 10000) + ",v1=" + vectorSignature, at(0)},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			if groundmail.VerifyWebhookSignatureAt(c.secret, []byte(c.body), c.header, 5*time.Minute, c.now) {
				t.Fatal("expected false")
			}
		})
	}
}

func TestUsesTheRealClockByDefault(t *testing.T) {
	fresh := groundmail.BuildWebhookSignatureHeader(vectorSecret, []byte(vectorBody), time.Now().Unix())
	if !groundmail.VerifyWebhookSignature(vectorSecret, []byte(vectorBody), fresh, 5*time.Minute) {
		t.Fatal("expected a fresh header to verify")
	}
	if groundmail.VerifyWebhookSignature(vectorSecret, []byte(vectorBody), vectorHeader, 5*time.Minute) {
		t.Fatal("expected the old vector to be refused against the real clock")
	}
}

func TestClientWebhooksVerify(t *testing.T) {
	client, err := groundmail.New("gm_test")
	if err != nil {
		t.Fatal(err)
	}
	fresh := groundmail.BuildWebhookSignatureHeader(vectorSecret, []byte(vectorBody), time.Now().Unix())
	if !client.Webhooks.Verify(vectorSecret, []byte(vectorBody), fresh, 5*time.Minute) {
		t.Fatal("expected client.Webhooks.Verify to verify a fresh header")
	}
}
