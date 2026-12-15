"""Contacts and lists: the people your broadcasts go to, and the lists that group them."""

from __future__ import annotations

import json
from typing import Any

from groundmail.errors import GroundmailError
from groundmail.http import HttpClient
from groundmail.resources import _path_segment

_CSV_CONTENT_TYPE = "text/csv"
_JSON_CONTENT_TYPE = "application/json"
# The API answers a batch with 200 and the rows it left out in `errors`. A 422 that carries
# per-row errors is returned the same way, so a caller handles one shape.
_UNPROCESSABLE_STATUS = 422


def _path(*segments: str) -> str:
    """`/a/b/c`, each segment encoded so a list key or id with `/`, `?` or `#` stays one segment."""
    return "/" + "/".join(_path_segment(segment) for segment in segments)


def _without_none(params: dict[str, Any]) -> dict[str, Any]:
    return {key: value for key, value in params.items() if value is not None}


def _csv_bytes(csv: str | bytes | bytearray | memoryview | Any) -> bytes:
    """The CSV's exact bytes: a `str` as UTF-8, bytes as they are, or what a file object reads."""
    if isinstance(csv, str):
        return csv.encode("utf-8")
    if isinstance(csv, (bytes, bytearray, memoryview)):
        return bytes(csv)
    read = getattr(csv, "read", None)
    if callable(read):
        content = read()
        if isinstance(content, str):
            return content.encode("utf-8")
        if isinstance(content, (bytes, bytearray, memoryview)):
            return bytes(content)
    raise TypeError("csv must be a str, bytes or a file object opened in binary mode")


def _row_errors(details: Any) -> list[Any] | None:
    """Per-row `errors` from a refused batch's error details, or None when there are none."""
    if isinstance(details, list):
        return details
    if isinstance(details, dict) and isinstance(details.get("errors"), list):
        return details["errors"]
    return None


class ContactImportsResource:
    """CSV imports: upload a file, then follow it while rows are added in the background."""

    def __init__(self, http: HttpClient) -> None:
        self._http = http

    def create(
        self,
        csv: str | bytes | Any,
        *,
        consent_source: str,
        list: str | None = None,
        filename: str | None = None,
    ) -> dict[str, Any]:
        """Uploads a UTF-8 CSV (up to 20 MB) and returns the import, `queued`; poll `get` until it finishes.

        `csv` is a `str`, `bytes` or a file opened in binary mode (`open("users.csv", "rb")`),
        sent as is. The first row names the columns: `email` is required, and every column
        other than the standard ones becomes an attribute. `consent_source` is where these
        people agreed to get email from you; `list` (its id or key) also adds every imported
        contact to that list; `filename` is shown in the dashboard.
        """
        query = self._http.query({"consent_source": consent_source, "list": list, "filename": filename})
        result = self._http.request_raw(
            "POST", f"/contacts/imports{query}", data=_csv_bytes(csv), content_type=_CSV_CONTENT_TYPE
        )
        return result["import"]

    def get(self, import_id: str) -> dict[str, Any]:
        """An import with its progress: `status`, row counts and the first rows left out."""
        return self._http.request("GET", _path("contacts", "imports", import_id))["import"]

    def list(self, *, limit: int | None = None, cursor: str | None = None) -> dict[str, Any]:
        """Imports, newest first. Records are kept for 30 days."""
        return self._http.request("GET", f"/contacts/imports{self._http.query({'limit': limit, 'cursor': cursor})}")

    def cancel(self, import_id: str) -> dict[str, Any]:
        """Stops an import and returns it. Contacts already added stay."""
        return self._http.request("POST", _path("contacts", "imports", import_id, "cancel"))["import"]


class ContactsResource:
    """The people your broadcasts go to. A contact's `status` is read live from your suppressions and opt-outs."""

    def __init__(self, http: HttpClient) -> None:
        self._http = http
        self.imports = ContactImportsResource(http)

    def list(
        self,
        *,
        limit: int | None = None,
        cursor: str | None = None,
        email: str | None = None,
        external_id: str | None = None,
        list: str | None = None,
    ) -> dict[str, Any]:
        """Contacts, newest first, optionally by `email`, `external_id` or `list` (its id or key)."""
        params = {"limit": limit, "cursor": cursor, "email": email, "external_id": external_id, "list": list}
        return self._http.request("GET", f"/contacts{self._http.query(params)}")

    def create(self, *, email: str, consent_source: str, **params: Any) -> dict[str, Any]:
        """Adds a contact, or updates the one with this address, and returns it.

        `consent_source` is where this person agreed to get email from you, such as
        `signup_form`. Also takes `first_name`, `last_name`, `external_id`, `attributes`
        and `consent_at`. Fields you leave out keep their values; `attributes` are merged.
        """
        body = {"email": email, "consent_source": consent_source, **params}
        return self._http.request("POST", "/contacts", body=body)["contact"]

    def batch(self, contacts: list[dict[str, Any]], **params: Any) -> dict[str, Any]:
        """Adds or updates up to 1,000 contacts in one request.

        Each contact is a dict as for `create`; a top-level `consent_source` fills rows
        that don't have their own. Returns `created`, `updated` and `errors`: rows that
        fail come back in `errors` by their index, and the rest still go in. Non-ASCII
        text is sent as UTF-8, not `\\u` escapes, so a full batch stays within the size limit.
        """
        if isinstance(contacts, (str, dict)):
            raise TypeError("batch takes a list of contacts; use create() for one")
        body = {**params, "contacts": [*contacts]}
        data = json.dumps(body, ensure_ascii=False).encode("utf-8")
        try:
            return self._http.request_raw("POST", "/contacts/batch", data=data, content_type=_JSON_CONTENT_TYPE)
        except GroundmailError as error:
            errors = _row_errors(error.details) if error.status == _UNPROCESSABLE_STATUS else None
            if errors is None:
                raise
            return {"created": 0, "updated": 0, "errors": errors}

    def get(self, contact_id: str) -> dict[str, Any]:
        """One contact, by id."""
        return self._http.request("GET", _path("contacts", contact_id))["contact"]

    def update(self, contact_id: str, **params: Any) -> dict[str, Any]:
        """Changes names, `external_id` or `attributes` and returns the contact.

        `None` clears a field; `attributes` are merged, and `attributes=None` clears them
        all. The address and consent can't change: delete the contact and add it again.
        """
        return self._http.request("PATCH", _path("contacts", contact_id), body=params)["contact"]

    def remove(self, contact_id: str) -> dict[str, Any]:
        """Deletes a contact and takes it off every list. Unsubscribes and bounces stay on record."""
        return self._http.request("DELETE", _path("contacts", contact_id))


class ListsResource:
    """Lists of contacts that broadcasts go to. Name a list by its id or its `key`."""

    def __init__(self, http: HttpClient) -> None:
        self._http = http

    def list(self, *, limit: int | None = None, cursor: str | None = None) -> dict[str, Any]:
        """Lists, newest first, with each list's `contact_count`."""
        return self._http.request("GET", f"/lists{self._http.query({'limit': limit, 'cursor': cursor})}")

    def create(self, *, name: str, **params: Any) -> dict[str, Any]:
        """Creates a list and returns it. Its `key`, for code, is made from the name and never changes.

        Also takes `description`. A workspace can have at most 1,000 lists.
        """
        return self._http.request("POST", "/lists", body={"name": name, **params})["list"]

    def get(self, id_or_key: str) -> dict[str, Any]:
        """One list, by id or key."""
        return self._http.request("GET", _path("lists", id_or_key))["list"]

    def update(self, id_or_key: str, **params: Any) -> dict[str, Any]:
        """Renames a list or changes its `description`, and returns it. The `key` stays the same."""
        return self._http.request("PATCH", _path("lists", id_or_key), body=params)["list"]

    def remove(self, id_or_key: str) -> dict[str, Any]:
        """Deletes a list. Its contacts stay."""
        return self._http.request("DELETE", _path("lists", id_or_key))

    def list_contacts(self, id_or_key: str, *, limit: int | None = None, cursor: str | None = None) -> dict[str, Any]:
        """A page of the list's contacts."""
        query = self._http.query({"limit": limit, "cursor": cursor})
        return self._http.request("GET", f"{_path('lists', id_or_key, 'contacts')}{query}")

    def add_contacts(
        self,
        id_or_key: str,
        *,
        emails: list[str] | None = None,
        contact_ids: list[str] | None = None,
    ) -> dict[str, Any]:
        """Adds existing contacts by address or id, up to 1,000 in all.

        Ones already on the list are skipped. Ones that aren't contacts come back in
        `not_found`, so a retry is safe. Returns `added` and `not_found`.
        """
        body = _without_none({"contact_ids": contact_ids, "emails": emails})
        return self._http.request("POST", _path("lists", id_or_key, "contacts"), body=body)

    def remove_contact(self, id_or_key: str, contact_id: str) -> dict[str, Any]:
        """Takes a contact off the list. The contact stays."""
        return self._http.request("DELETE", _path("lists", id_or_key, "contacts", contact_id))
