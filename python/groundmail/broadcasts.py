"""Broadcasts: one email to the people on your lists, on the newsletter stream."""

from __future__ import annotations

from datetime import datetime, timezone
from typing import Any, Sequence

from groundmail.http import HttpClient
from groundmail.resources import _path_segment


def _broadcast_path(broadcast_id: str, *rest: str) -> str:
    """`/broadcasts/<id>/...`, with the id encoded so `bc/1` stays one segment."""
    return "/".join(["/broadcasts", _path_segment(broadcast_id), *rest])


def _fields(params: dict[str, Any]) -> dict[str, Any]:
    """Sends `from_` as `from`, since `from` can't be a Python keyword argument."""
    if "from_" in params:
        params = {**params}
        params["from"] = params.pop("from_")
    return params


def _scheduled_at(value: str | datetime | None) -> str | None:
    """A send time as ISO 8601 in UTC (`2026-12-02T09:00:00.000Z`).

    A `datetime` without a timezone is read as UTC; one with a timezone is converted to
    UTC. A string is sent as given, even an empty one, so the API refuses a blank time
    instead of the broadcast going out now.
    """
    if value is None or isinstance(value, str):
        return value
    if value.tzinfo is None or value.utcoffset() is None:
        value = value.replace(tzinfo=timezone.utc)
    utc = value.astimezone(timezone.utc)
    return utc.isoformat(timespec="milliseconds").replace("+00:00", "Z")


class BroadcastsResource:
    """One email to the people on your lists. Takes the broadcast's id."""

    def __init__(self, http: HttpClient) -> None:
        self._http = http

    def list(self, *, limit: int | None = None, cursor: str | None = None) -> dict[str, Any]:
        """A page of broadcasts, newest first (`data`, `has_more`, `next_cursor`).

        Entries leave out `html`, `text` and `preheader`; `get` has them.
        """
        return self._http.request("GET", f"/broadcasts{self._http.query({'limit': limit, 'cursor': cursor})}")

    def create(self, *, name: str, **params: Any) -> dict[str, Any]:
        """Creates a draft and returns the broadcast. Only `name` is required.

        Also takes `lists` (keys or ids), `from_` (sent as `from`), `reply_to`, `subject`,
        `preheader`, and the content as one of `design`, `template` or `html`/`text`.
        Everything is checked when you send it, so a draft can be saved half-written.
        """
        return self._broadcast("POST", "/broadcasts", {"name": name, **_fields(params)})

    def get(self, broadcast_id: str) -> dict[str, Any]:
        """One broadcast with its content, counts and, while it sends, `hold`."""
        return self._broadcast("GET", _broadcast_path(broadcast_id))

    def update(self, broadcast_id: str, **params: Any) -> dict[str, Any]:
        """Changes a draft (only the fields you pass; `None` clears one) and returns it.

        Once it has been sent or scheduled it can't be changed: this raises
        `GroundmailError` with status 409 and code `conflict`.
        """
        return self._broadcast("PATCH", _broadcast_path(broadcast_id), _fields(params))

    def remove(self, broadcast_id: str) -> dict[str, Any]:
        """Deletes a draft and returns `{"ok": True}`. One sent or scheduled can only be cancelled."""
        return self._http.request("DELETE", _broadcast_path(broadcast_id))

    def send(self, broadcast_id: str, scheduled_at: str | datetime | None = None) -> dict[str, Any]:
        """Sends a draft now, or at `scheduled_at` (up to 30 days ahead), and returns it.

        `scheduled_at` is a `datetime` (one without a timezone is read as UTC) or an
        ISO 8601 string with an offset. It goes out as your daily limit allows; the result's
        `status` is `sending`, `scheduled` or `awaiting_approval`: a broadcast that would
        reach more than 5,000 people a day waits for a review before it sends.
        """
        when = _scheduled_at(scheduled_at)
        # Only None means "send now": a blank string from a form must not send to everyone.
        body = {} if when is None else {"scheduled_at": when}
        return self._broadcast("POST", _broadcast_path(broadcast_id, "send"), body)

    def cancel(self, broadcast_id: str) -> dict[str, Any]:
        """Stops it for good and returns it. Emails already sent stay sent."""
        return self._broadcast("POST", _broadcast_path(broadcast_id, "cancel"))

    def pause(self, broadcast_id: str) -> dict[str, Any]:
        """Nothing more goes out until you resume it. Returns the broadcast."""
        return self._broadcast("POST", _broadcast_path(broadcast_id, "pause"))

    def resume(self, broadcast_id: str) -> dict[str, Any]:
        """Carries on a paused broadcast and returns it.

        One paused for complaints can't be resumed.
        """
        return self._broadcast("POST", _broadcast_path(broadcast_id, "resume"))

    def test(self, broadcast_id: str, to: str | Sequence[str]) -> list[dict[str, Any]]:
        """Sends it to up to 5 addresses, with `[Test]` before the subject. One result per address.

        `to` is one address or a list. A contact gets its own merge fields; anyone else
        gets empty ones.
        """
        recipients = to if isinstance(to, str) else list(to)
        return self._http.request("POST", _broadcast_path(broadcast_id, "test"), body={"to": recipients})["data"]

    def recipients(
        self,
        broadcast_id: str,
        *,
        limit: int | None = None,
        cursor: str | None = None,
        status: str | None = None,
    ) -> dict[str, Any]:
        """Who it went to, fixed when sending starts: a page of recipients, each `sent` (with the
        email's id), `skipped` (and why) or `failed`. `status` keeps only one of those."""
        query = self._http.query({"limit": limit, "cursor": cursor, "status": status})
        return self._http.request("GET", f"{_broadcast_path(broadcast_id, 'recipients')}{query}")

    def audience(self, broadcast_id: str) -> dict[str, Any]:
        """Who it would reach now, and whether sending would be refused or wait for review. Sends nothing."""
        return self._http.request("GET", _broadcast_path(broadcast_id, "audience"))

    def preview(self, broadcast_id: str, email: str | None = None) -> dict[str, Any]:
        """Renders it as `email` would get it (or the newest contact on its lists). Sends nothing."""
        body = {"email": email} if email else {}
        return self._http.request("POST", _broadcast_path(broadcast_id, "preview"), body=body)["preview"]

    def _broadcast(self, method: str, path: str, body: Any = None) -> dict[str, Any]:
        return self._http.request(method, path, body=body)["broadcast"]
