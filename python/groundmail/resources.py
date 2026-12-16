from __future__ import annotations

from datetime import date, datetime
from typing import Any
from urllib.parse import quote

from groundmail.http import HttpClient
from groundmail.webhooks import DEFAULT_TOLERANCE_SECONDS, verify_webhook_signature


def _path_segment(value: str) -> str:
    """Encodes an id for one path segment, so `inb_a/b` stays one segment (`inb_a%2Fb`)."""
    return quote(value, safe="")


def _iso_bound(name: str, value: str | date | datetime | None) -> str | None:
    """Serializes a date filter: a `datetime` as RFC 3339 with its offset, a `date` as `YYYY-MM-DD`."""
    if value is None or isinstance(value, str):
        return value or None
    if isinstance(value, datetime):
        if value.tzinfo is None or value.utcoffset() is None:
            raise ValueError(
                f"{name} needs a timezone: the API refuses a time without an offset "
                "(use datetime(..., tzinfo=timezone.utc) or a date)"
            )
        return value.isoformat()
    return value.isoformat()


class EmailsResource:
    def __init__(self, http: HttpClient) -> None:
        self._http = http

    def list(
        self,
        *,
        limit: int | None = None,
        cursor: str | None = None,
        to: str | None = None,
        status: str | None = None,
        tag: str | list[str] | None = None,
        created_after: str | date | datetime | None = None,
        created_before: str | date | datetime | None = None,
        test: bool | None = None,
        stream: str | None = None,
        tenant: str | None = None,
    ) -> dict[str, Any]:
        """Lists sent emails, newest first, optionally filtered.

        Filters combine with AND. `tag` is `name:value` or `name`, or a list of them
        (an email must have all). `created_after` (inclusive) and `created_before`
        (exclusive) take an ISO 8601 string, a `date` (midnight UTC) or a `datetime`
        with a timezone; a naive `datetime` raises `ValueError`, since the API
        refuses a time without an offset.
        """
        tags = [tag] if isinstance(tag, str) else tag
        params = {
            "limit": limit,
            "cursor": cursor,
            "test": test,
            "tenant": tenant,
            "stream": stream,
            "status": status,
            "to": to,
            "tag": [t for t in tags if t] if tags else None,
            "created_after": _iso_bound("created_after", created_after),
            "created_before": _iso_bound("created_before", created_before),
        }
        return self._http.request("GET", f"/emails{self._http.query(params)}")

    def get(self, email_id: str) -> dict[str, Any]:
        return self._http.request("GET", f"/emails/{email_id}")

    def send(
        self,
        *,
        from_: str | None = None,
        to: str | None = None,
        **params: Any,
    ) -> dict[str, Any]:
        if from_ is not None:
            params["from"] = from_
        if to is not None:
            params["to"] = to
        body = _serialize_send_params(params)
        headers: dict[str, str] = {}
        idempotency_key = params.get("idempotency_key") or params.get("idempotencyKey")
        if idempotency_key:
            headers["Idempotency-Key"] = str(idempotency_key)
        return self._http.request("POST", "/emails", body=body, headers=headers)

    def batch(self, emails: list[dict[str, Any]]) -> dict[str, Any]:
        serialized = [_serialize_send_params(email) for email in emails]
        return self._http.request("POST", "/emails/batch", body={"emails": serialized})

    def cancel(self, email_id: str) -> dict[str, Any]:
        return self._http.request("PATCH", f"/emails/{email_id}", body={"cancel": True})

    def resend(self, email_id: str) -> dict[str, Any]:
        return self._http.request("POST", f"/emails/{email_id}/resend")

    def test_webhook(self, **params: Any) -> dict[str, Any]:
        return self._http.request("POST", "/emails/test", body=params)

    def insights(self, *, window: str = "30d") -> dict[str, Any]:
        return self._http.request("GET", f"/deliverability{self._http.query({'window': window})}")


class ReceivedEmailsResource:
    def __init__(self, http: HttpClient) -> None:
        self._http = http

    def list(
        self,
        *,
        limit: int | None = None,
        cursor: str | None = None,
        domain: str | None = None,
        in_reply_to_email: str | None = None,
        to: str | None = None,
        from_: str | None = None,
        received_after: str | date | datetime | None = None,
        received_before: str | date | datetime | None = None,
    ) -> dict[str, Any]:
        """Lists received emails, newest first, optionally filtered.

        Filters combine with AND. `domain` is a receiving domain, `in_reply_to_email`
        the id of a sent email the message replies to, `to` a recipient address and
        `from_` the sender address (sent as `from`). `received_after` (inclusive) and
        `received_before` (exclusive) take an ISO 8601 string, a `date` (midnight UTC)
        or a `datetime` with a timezone; a naive `datetime` raises `ValueError`, since
        the API refuses a time without an offset.
        """
        params = {
            "limit": limit,
            "cursor": cursor,
            "domain": domain,
            "in_reply_to_email": in_reply_to_email,
            "to": to,
            "from": from_,
            "received_after": _iso_bound("received_after", received_after),
            "received_before": _iso_bound("received_before", received_before),
        }
        return self._http.request("GET", f"/received-emails{self._http.query(params)}")

    def get(self, received_email_id: str) -> dict[str, Any]:
        return self._http.request("GET", f"/received-emails/{_path_segment(received_email_id)}")

    def retry_forward(self, received_email_id: str) -> dict[str, Any]:
        """Sends a routed email to its route's URL or forwarding address again."""
        return self._http.request("POST", f"/received-emails/{_path_segment(received_email_id)}/forward/retry")


class DomainsResource:
    def __init__(self, http: HttpClient) -> None:
        self._http = http

    def list(
        self,
        *,
        limit: int | None = None,
        cursor: str | None = None,
        inbound_enabled: bool | None = None,
    ) -> dict[str, Any]:
        return self._http.request(
            "GET",
            f"/domains{self._http.query({'limit': limit, 'cursor': cursor, 'inbound_enabled': inbound_enabled})}",
        )

    def get(self, id_or_name: str) -> dict[str, Any]:
        return self._http.request("GET", f"/domains/{id_or_name}")

    def create(self, name: str, *, inbound_enabled: bool | None = None) -> dict[str, Any]:
        body: dict[str, Any] = {"name": name}
        if inbound_enabled is not None:
            body["inbound_enabled"] = inbound_enabled
        return self._http.request("POST", "/domains", body=body)

    def verify(self, id_or_name: str) -> dict[str, Any]:
        return self._http.request("POST", f"/domains/{id_or_name}", body={"action": "verify"})

    def apply(
        self,
        id_or_name: str,
        *,
        provider: str = "cloudflare",
        credentials: dict[str, Any] | None = None,
    ) -> dict[str, Any]:
        body: dict[str, Any] = {"action": "apply", "provider": provider}
        if credentials:
            body["credentials"] = credentials
        return self._http.request("POST", f"/domains/{id_or_name}", body=body)

    def update(self, id_or_name: str, **params: Any) -> dict[str, Any]:
        return self._http.request("PATCH", f"/domains/{id_or_name}", body=params)

    def delete(self, id_or_name: str) -> dict[str, Any]:
        return self._http.request("DELETE", f"/domains/{id_or_name}")


class WebhookDeliveriesResource:
    """The delivery log of one webhook endpoint: every event sent to it, kept 30 days."""

    def __init__(self, http: HttpClient) -> None:
        self._http = http

    def list(
        self,
        webhook_id: str,
        *,
        status: str | None = None,
        event: str | None = None,
        email_id: str | None = None,
        q: str | None = None,
        test: bool | None = None,
        limit: int | None = None,
        cursor: str | None = None,
    ) -> dict[str, Any]:
        """A page of deliveries, newest first (`deliveries`, `has_more`, `next_cursor`).

        Filters combine with AND: `status` (e.g. `failed`), `event` (e.g. `email.bounced`),
        `email_id`, `q` (an exact email id or part of a recipient address) and `test`
        (`False` leaves out test events). Filters left as None are not sent.
        """
        params = {
            "limit": limit,
            "cursor": cursor,
            "status": status,
            "event": event,
            "email_id": email_id or None,
            "q": q or None,
            "test": test,
        }
        return self._http.request("GET", f"{_webhook_path(webhook_id, 'deliveries')}{self._http.query(params)}")

    def get(self, webhook_id: str, delivery_id: str) -> dict[str, Any]:
        """One delivery (`delivery`) with every attempt, the payload sent and what your server replied."""
        return self._http.request("GET", _webhook_path(webhook_id, "deliveries", delivery_id))

    def resend(self, webhook_id: str, delivery_id: str) -> dict[str, Any]:
        """Sends the same payload again as a new delivery, signed afresh; returns the new `delivery`.

        The original delivery is unchanged.
        """
        return self._http.request("POST", _webhook_path(webhook_id, "deliveries", delivery_id, "resend"))


def _webhook_path(webhook_id: str, *rest: str) -> str:
    """`/webhooks/<id>/...`, each id encoded so `wh/1` stays one segment (`wh%2F1`)."""
    return "/".join(["/webhooks", _path_segment(webhook_id), *(_path_segment(part) for part in rest)])


class WebhooksResource:
    def __init__(self, http: HttpClient) -> None:
        self._http = http
        self.deliveries = WebhookDeliveriesResource(http)

    def list(self, *, limit: int | None = None, cursor: str | None = None) -> dict[str, Any]:
        return self._http.request(
            "GET",
            f"/webhooks{self._http.query({'limit': limit, 'cursor': cursor})}",
        )

    def get(self, webhook_id: str) -> dict[str, Any]:
        return self._http.request("GET", f"/webhooks/{webhook_id}")

    def create(self, **params: Any) -> dict[str, Any]:
        return self._http.request("POST", "/webhooks", body=params)

    def update(self, webhook_id: str, **params: Any) -> dict[str, Any]:
        return self._http.request("PATCH", f"/webhooks/{webhook_id}", body=params)

    def rotate_secret(self, webhook_id: str) -> dict[str, Any]:
        """Replaces the endpoint's signing secret; returns `webhook` and the new `secret`.

        The new secret is returned only once. The old one stops working immediately,
        including for retries already queued, so update your receiver right away and
        resend any deliveries that failed in between. Each call makes another new secret.
        """
        return self._http.request("POST", _webhook_path(webhook_id, "secret"))

    def delete(self, webhook_id: str) -> dict[str, Any]:
        return self._http.request("DELETE", f"/webhooks/{webhook_id}")

    def verify(
        self,
        secret: str,
        payload: str | bytes,
        header: str | None,
        tolerance: int = DEFAULT_TOLERANCE_SECONDS,
        now: int | None = None,
    ) -> bool:
        """Check a ``Groundmail-Signature`` header against the raw body; see ``verify_webhook_signature``."""
        return verify_webhook_signature(secret, payload, header, tolerance=tolerance, now=now)


class TemplatesResource:
    def __init__(self, http: HttpClient) -> None:
        self._http = http

    def list(
        self,
        *,
        limit: int | None = None,
        cursor: str | None = None,
        status: str | None = None,
    ) -> dict[str, Any]:
        return self._http.request(
            "GET",
            f"/templates{self._http.query({'limit': limit, 'cursor': cursor, 'status': status})}",
        )

    def get(self, id_or_alias: str) -> dict[str, Any]:
        return self._http.request("GET", f"/templates/{id_or_alias}")

    def create(self, **params: Any) -> dict[str, Any]:
        return self._http.request("POST", "/templates", body=params)

    def update(self, id_or_alias: str, **params: Any) -> dict[str, Any]:
        return self._http.request("PATCH", f"/templates/{id_or_alias}", body=params)

    def delete(self, id_or_alias: str) -> dict[str, Any]:
        return self._http.request("DELETE", f"/templates/{id_or_alias}")

    def publish(self, id_or_alias: str) -> dict[str, Any]:
        return self._http.request("POST", f"/templates/{id_or_alias}", body={"action": "publish"})


class SuppressionsResource:
    def __init__(self, http: HttpClient) -> None:
        self._http = http

    def list(
        self,
        *,
        limit: int | None = None,
        cursor: str | None = None,
        email: str | None = None,
    ) -> dict[str, Any]:
        return self._http.request(
            "GET",
            f"/suppressions{self._http.query({'limit': limit, 'cursor': cursor, 'email': email})}",
        )

    def create(self, **params: Any) -> dict[str, Any]:
        return self._http.request("POST", "/suppressions", body=params)

    def remove(self, id_or_email: str) -> dict[str, Any]:
        if "@" in id_or_email:
            return self._http.request("DELETE", f"/suppressions{self._http.query({'email': id_or_email})}")
        return self._http.request("DELETE", f"/suppressions/{id_or_email}")


def _serialize_send_params(params: dict[str, Any]) -> dict[str, Any]:
    body: dict[str, Any] = {
        "from": params["from"],
        "to": params["to"],
    }
    for key in (
        "subject",
        "html",
        "text",
        "reply_to",
        "replyTo",
        "cc",
        "bcc",
        "tags",
        "headers",
        "tag",
        "template",
        "attachments",
        "category",
        "tenant",
    ):
        if key in params and params[key] is not None:
            mapped = "reply_to" if key == "replyTo" else key
            body[mapped] = params[key]
    if params.get("htmlBody") is not None:
        body["html"] = params["htmlBody"]
    if params.get("textBody") is not None:
        body["text"] = params["textBody"]
    if params.get("scheduled_at") is not None:
        body["scheduled_at"] = params["scheduled_at"]
    if params.get("scheduledAt") is not None:
        body["scheduled_at"] = params["scheduledAt"]
    if params.get("unsubscribe") is not None:
        body["unsubscribe"] = params["unsubscribe"]
    return body
