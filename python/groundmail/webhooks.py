"""Verify the ``Groundmail-Signature`` header on webhook requests (and sign payloads for tests).

The header is ``t=<unix seconds>,v1=<hex>``, where ``v1`` is the hex HMAC-SHA256 of
``"{t}.{raw body}"`` keyed with the endpoint's signing secret.
"""

from __future__ import annotations

import hashlib
import hmac
import re
import time

DEFAULT_TOLERANCE_SECONDS = 300
"""How far the header's timestamp may be from now, either way, before a request counts as a replay."""

_SIGNATURE_LENGTH = 64  # hex characters in a SHA-256 digest
_TIMESTAMP = re.compile(r"[0-9]{1,15}")  # 15 digits covers any real unix time and keeps int() cheap
_HEX_SIGNATURE = re.compile(r"[0-9a-fA-F]{64}")


def _payload_bytes(payload: str | bytes) -> bytes:
    return payload.encode("utf-8") if isinstance(payload, str) else bytes(payload)


def sign_webhook_payload(secret: str, payload: str | bytes, timestamp: int) -> str:
    """Return the hex ``v1`` signature for ``payload`` at ``timestamp`` (unix seconds)."""
    message = f"{timestamp}.".encode("utf-8") + _payload_bytes(payload)
    return hmac.new(secret.encode("utf-8"), message, hashlib.sha256).hexdigest()


def build_signature_header(secret: str, payload: str | bytes, timestamp: int | None = None) -> str:
    """Return a ``Groundmail-Signature`` header value, for testing your own receiver.

    ``timestamp`` defaults to now.
    """
    if timestamp is None:
        timestamp = int(time.time())
    return f"t={timestamp},v1={sign_webhook_payload(secret, payload, timestamp)}"


def verify_webhook_signature(
    secret: str,
    payload: str | bytes,
    header: str | None,
    tolerance: int = DEFAULT_TOLERANCE_SECONDS,
    now: int | None = None,
) -> bool:
    """Check a ``Groundmail-Signature`` header against the raw request body.

    Pass the body exactly as received (``request.body`` in Django), not parsed and
    re-serialized JSON. Returns ``False``, never raises, for a missing or malformed
    header, a timestamp more than ``tolerance`` seconds from ``now`` (default: the
    current time) in either direction, or a signature that doesn't match.
    """
    if not header:
        return False
    parts: dict[str, str] = {}
    for part in header.split(","):
        key, sep, value = part.strip().partition("=")
        if sep:
            parts[key] = value
    raw_timestamp = parts.get("t", "")
    signature = parts.get("v1", "")
    if not _TIMESTAMP.fullmatch(raw_timestamp) or not _HEX_SIGNATURE.fullmatch(signature):
        return False
    timestamp = int(raw_timestamp)
    if timestamp == 0:
        return False
    current = int(time.time()) if now is None else now
    if abs(current - timestamp) > tolerance:
        return False
    expected = sign_webhook_payload(secret, payload, timestamp)
    return hmac.compare_digest(signature.encode("ascii"), expected.encode("ascii"))
