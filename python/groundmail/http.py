from __future__ import annotations

import base64
import json
import platform
import re
import time
import urllib.error
import urllib.parse
import urllib.request
from datetime import datetime
from email.message import Message
from importlib import metadata
from typing import Any, Callable, NamedTuple, Optional

from groundmail.errors import GroundmailError

# A token provider returns a token string, or an object with `.token` and
# `.expires_on` (seconds since epoch) such as azure-identity's AccessToken.
TokenProvider = Callable[[], Any]

# Refresh this long before a token expires, so it never expires in flight.
_TOKEN_REFRESH_SKEW_SECONDS = 120
# Tokens with no known expiry are reused this long at most.
_TOKEN_DEFAULT_TTL_SECONDS = 300


def _user_agent() -> str:
    """`groundmail-python/<version> python/<version>`: tells our SDK from a plain HTTP call."""
    try:
        version = metadata.version("groundmail")
    except metadata.PackageNotFoundError:
        version = "0"
    return f"groundmail-python/{version} python/{platform.python_version()}"


_USER_AGENT = _user_agent()


def _jwt_expiry(token: str) -> Optional[float]:
    """`exp` from a JWT (not verified; only used to know when to refresh)."""
    parts = token.split(".")
    if len(parts) < 2:
        return None
    try:
        padded = parts[1] + "=" * (-len(parts[1]) % 4)
        claims = json.loads(base64.urlsafe_b64decode(padded.encode("ascii")))
        exp = claims.get("exp")
        return float(exp) if isinstance(exp, (int, float)) else None
    except Exception:
        return None


def normalize_access_token(value: Any) -> tuple[str, Optional[float]]:
    """A token provider's result -> (token, expiry in seconds since epoch, if known)."""
    if not value:
        return "", None
    if isinstance(value, str):
        return value, _jwt_expiry(value)
    token = getattr(value, "token", None)
    if not isinstance(token, str):
        return "", None
    expires_on = getattr(value, "expires_on", None)
    if isinstance(expires_on, datetime):
        expiry: Optional[float] = expires_on.timestamp()
    elif isinstance(expires_on, (int, float)):
        expiry = float(expires_on)
    else:
        expiry = _jwt_expiry(token)
    return token, expiry


class HttpClient:
    def __init__(
        self,
        api_key: Optional[str] = None,
        *,
        base_url: str = "https://api.groundmail.dev",
        token_provider: Optional[TokenProvider] = None,
    ) -> None:
        if token_provider is not None:
            if not callable(token_provider):
                raise ValueError("token_provider must be a callable that returns a token")
            self.api_key: Optional[str] = None
        else:
            if not api_key or not api_key.startswith("gm_"):
                raise ValueError("Groundmail API key must start with gm_")
            self.api_key = api_key
        self.token_provider = token_provider
        self._cached_token: Optional[str] = None
        self._refresh_at = 0.0
        self.base_url = base_url.rstrip("/")

    def _bearer(self, force_refresh: bool = False) -> str:
        if self.api_key:
            return self.api_key
        if not force_refresh and self._cached_token and time.time() < self._refresh_at:
            return self._cached_token
        token, expiry = normalize_access_token(self.token_provider())  # type: ignore[misc]
        if not token:
            raise ValueError("Groundmail: token_provider returned no token")
        self._cached_token = token
        self._refresh_at = (
            expiry - _TOKEN_REFRESH_SKEW_SECONDS if expiry else time.time() + _TOKEN_DEFAULT_TTL_SECONDS
        )
        return token

    def request(
        self,
        method: str,
        path: str,
        *,
        body: Any = None,
        headers: dict[str, str] | None = None,
        timeout: float | None = None,
    ) -> Any:
        """Sends a JSON request and returns the decoded JSON body (`{}` when empty).

        `timeout` is the socket timeout in seconds for this request only; left out, the
        default socket timeout applies, as before.
        """
        raw, _ = self._with_token_retry(method, path, body=body, headers=headers, timeout=timeout)
        if not raw:
            return {}
        return json.loads(raw.decode("utf-8"))

    def request_raw(
        self,
        method: str,
        path: str,
        *,
        data: bytes,
        content_type: str,
        headers: dict[str, str] | None = None,
        timeout: float | None = None,
    ) -> Any:
        """Sends `data` as the body, byte for byte, and returns the decoded JSON response (`{}` when empty).

        For bodies that aren't plain JSON, such as a CSV file, or JSON already encoded a
        particular way. Auth, the token refresh after a 401 and error mapping are the same
        as `request`.
        """
        raw, _ = self._with_token_retry(
            method,
            path,
            body=None,
            data=data,
            headers={**(headers or {}), "Content-Type": content_type},
            timeout=timeout,
        )
        if not raw:
            return {}
        return json.loads(raw.decode("utf-8"))

    def request_bytes(
        self,
        method: str,
        path: str,
        *,
        headers: dict[str, str] | None = None,
        timeout: float | None = None,
    ) -> RawResponse:
        """Sends a request and returns the body as raw bytes, undecoded.

        For downloads: the bytes may be any file, so they are never decoded as text.
        Auth, headers and error mapping are the same as `request`.
        """
        raw, response_headers = self._with_token_retry(method, path, body=None, headers=headers, timeout=timeout)
        return RawResponse(
            content=raw,
            content_type=response_headers.get("Content-Type"),
            filename=filename_from_disposition(response_headers.get("Content-Disposition")),
        )

    def _with_token_retry(
        self,
        method: str,
        path: str,
        *,
        body: Any,
        headers: dict[str, str] | None,
        timeout: float | None,
        data: bytes | None = None,
    ) -> tuple[bytes, Message]:
        try:
            return self._send(
                method, path, body=body, data=data, headers=headers, force_refresh=False, timeout=timeout
            )
        except GroundmailError as error:
            # With a token provider, a 401 may be an expired token: refresh once.
            if self.token_provider is not None and getattr(error, "status", None) == 401:
                self._cached_token = None
                return self._send(
                    method, path, body=body, data=data, headers=headers, force_refresh=True, timeout=timeout
                )
            raise

    def _send(
        self,
        method: str,
        path: str,
        *,
        body: Any,
        headers: dict[str, str] | None,
        force_refresh: bool,
        timeout: float | None,
        data: bytes | None = None,
    ) -> tuple[bytes, Message]:
        req_headers = {
            "Authorization": f"Bearer {self._bearer(force_refresh)}",
            "Content-Type": "application/json",
            "User-Agent": _USER_AGENT,
            **(headers or {}),
        }
        return exchange(f"{self.base_url}{path}", method, body=body, data=data, headers=req_headers, timeout=timeout)

    @staticmethod
    def query(params: dict[str, Any]) -> str:
        """Builds `?a=1&b=2` from params, skipping None.

        A list or tuple value repeats its key (`tag=a&tag=b`), and a bool is sent
        as `true`/`false`, which is what the API reads (Python's `str(True)` is `True`).
        """
        filtered = {key: _query_value(value) for key, value in params.items() if value is not None}
        if not filtered:
            return ""
        return "?" + urllib.parse.urlencode(filtered, doseq=True)


class RawResponse(NamedTuple):
    """A response body as bytes, with the content type and the sender's filename, if given."""

    content: bytes
    content_type: Optional[str]
    filename: Optional[str]


# `filename*=UTF-8''…` (RFC 6266), preferred over the plain form because it keeps non-ASCII names.
_ENCODED_FILENAME = re.compile(r"filename\*=UTF-8''([^;]+)", re.IGNORECASE)
_PLAIN_FILENAME = re.compile(r'filename="([^"]*)"', re.IGNORECASE)


def filename_from_disposition(disposition: Optional[str]) -> Optional[str]:
    """The filename from a `Content-Disposition` header, preferring the UTF-8 form; None without one."""
    if not disposition:
        return None
    encoded = _ENCODED_FILENAME.search(disposition)
    if encoded:
        try:
            return urllib.parse.unquote(encoded.group(1).strip(), errors="strict")
        except UnicodeDecodeError:
            pass  # Fall through to the plain form.
    plain = _PLAIN_FILENAME.search(disposition)
    return plain.group(1) if plain else None


def exchange(
    url: str,
    method: str,
    *,
    body: Any,
    headers: dict[str, str],
    timeout: float | None,
    data: bytes | None = None,
) -> tuple[bytes, Message]:
    """Sends one request; returns the raw body and response headers, or raises `GroundmailError`.

    `body` is encoded as JSON; `data` is sent exactly as given. Pass one or neither.
    """
    if body is not None and data is not None:
        raise ValueError("pass either body (JSON) or data (raw bytes), not both")
    payload = data if data is not None else (json.dumps(body).encode("utf-8") if body is not None else None)
    request = urllib.request.Request(url, data=payload, headers=headers, method=method)
    # Only pass a timeout when one was asked for, so other calls behave exactly as before.
    open_options: dict[str, Any] = {} if timeout is None else {"timeout": timeout}
    try:
        with urllib.request.urlopen(request, **open_options) as response:
            return response.read(), response.headers
    except urllib.error.HTTPError as error:
        raw = error.read().decode("utf-8")
        try:
            parsed = json.loads(raw)
        except json.JSONDecodeError:
            parsed = {}
        raise GroundmailError.from_response(error.code, parsed) from error


def _query_value(value: Any) -> Any:
    if isinstance(value, bool):
        return "true" if value else "false"
    if isinstance(value, (list, tuple)):
        return [_query_value(item) for item in value if item is not None]
    return value
