from __future__ import annotations

import pytest

from groundmail import Groundmail, build_signature_header, sign_webhook_payload, verify_webhook_signature

# The shared vector, signed by the Node SDK: every SDK's tests assert these same literals.
SECRET = "whsec_shared_test_vector"
BODY = '{"type":"email.delivered","created_at":"2026-12-15T12:00:00.000Z","data":{"email_id":"msg_vector_1","to":["ada@example.com"]}}'
TIMESTAMP = 1765800000
SIGNATURE = "01c682240da9a327af1aa8d1bc9f925a7c6f79106ba0f1bf2f53f2f4a0281a4c"
HEADER = f"t={TIMESTAMP},v1={SIGNATURE}"


def test_signs_the_shared_vector() -> None:
    assert sign_webhook_payload(SECRET, BODY, TIMESTAMP) == SIGNATURE
    assert build_signature_header(SECRET, BODY, TIMESTAMP) == HEADER


def test_verifies_the_shared_vector_at_its_timestamp() -> None:
    assert verify_webhook_signature(SECRET, BODY, HEADER, now=TIMESTAMP) is True


def test_accepts_the_raw_body_as_bytes() -> None:
    assert verify_webhook_signature(SECRET, BODY.encode(), HEADER, now=TIMESTAMP) is True


def test_accepts_spaces_after_commas() -> None:
    assert verify_webhook_signature(SECRET, BODY, f"t={TIMESTAMP}, v1={SIGNATURE}", now=TIMESTAMP) is True


def test_accepts_up_to_the_tolerance() -> None:
    assert verify_webhook_signature(SECRET, BODY, HEADER, now=TIMESTAMP + 300) is True
    assert verify_webhook_signature(SECRET, BODY, HEADER, now=TIMESTAMP - 300) is True


def test_honours_a_custom_tolerance() -> None:
    assert verify_webhook_signature(SECRET, BODY, HEADER, tolerance=10, now=TIMESTAMP + 11) is False
    assert verify_webhook_signature(SECRET, BODY, HEADER, tolerance=600, now=TIMESTAMP + 599) is True


@pytest.mark.parametrize(
    ("secret", "body", "header", "now"),
    [
        pytest.param(SECRET, BODY + " ", HEADER, TIMESTAMP, id="tampered body"),
        pytest.param("whsec_wrong", BODY, HEADER, TIMESTAMP, id="wrong secret"),
        pytest.param(SECRET, BODY, HEADER, TIMESTAMP + 301, id="301s late"),
        pytest.param(SECRET, BODY, HEADER, TIMESTAMP - 301, id="301s early"),
        pytest.param(SECRET, BODY, None, TIMESTAMP, id="no header"),
        pytest.param(SECRET, BODY, "", TIMESTAMP, id="empty header"),
        pytest.param(SECRET, BODY, "garbage", TIMESTAMP, id="malformed header"),
        pytest.param(SECRET, BODY, ",,,=,", TIMESTAMP, id="only separators"),
        pytest.param(SECRET, BODY, f"v1={SIGNATURE}", TIMESTAMP, id="missing t"),
        pytest.param(SECRET, BODY, f"t={TIMESTAMP}", TIMESTAMP, id="missing v1"),
        pytest.param(SECRET, BODY, f"t=abc,v1={SIGNATURE}", TIMESTAMP, id="non-numeric t"),
        pytest.param(SECRET, BODY, f"t=0,v1={SIGNATURE}", 0, id="zero t"),
        pytest.param(SECRET, BODY, f"t={TIMESTAMP},v1={SIGNATURE[:-2]}", TIMESTAMP, id="short signature"),
        pytest.param(SECRET, BODY, f"t={TIMESTAMP},v1={SIGNATURE}00", TIMESTAMP, id="long signature"),
        pytest.param(SECRET, BODY, f"t={TIMESTAMP},v1={'z' * 64}", TIMESTAMP, id="non-hex signature"),
        pytest.param(SECRET, BODY, f"t={'9' * 10_000},v1={SIGNATURE}", TIMESTAMP, id="huge t"),
    ],
)
def test_rejects_without_raising(secret: str, body: str, header: str | None, now: int) -> None:
    assert verify_webhook_signature(secret, body, header, now=now) is False


def test_uses_the_real_clock_by_default() -> None:
    assert verify_webhook_signature(SECRET, BODY, build_signature_header(SECRET, BODY)) is True
    assert verify_webhook_signature(SECRET, BODY, HEADER) is False


def test_client_webhooks_verify() -> None:
    client = Groundmail("gm_test_key", base_url="https://api.example.com")
    assert client.webhooks.verify(SECRET, BODY, HEADER, now=TIMESTAMP) is True
    assert client.webhooks.verify(SECRET, BODY, HEADER, now=TIMESTAMP + 301) is False
