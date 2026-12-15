from __future__ import annotations

import io
import json
import re
import urllib.error
from email.message import Message
from pathlib import Path
from typing import Any, Callable
from unittest.mock import MagicMock, patch

import pytest

import groundmail
from groundmail import ContactImportsResource, ContactsResource, Groundmail, GroundmailError, ListsResource

BASE = "https://api.example.com"
# `/`, `?`, `#`, `+` and a space must all stay inside one path segment.
RESERVED = "beta/users?x=1#top +a"
ENCODED = "beta%2Fusers%3Fx%3D1%23top%20%2Ba"


@pytest.fixture
def client() -> Groundmail:
    return Groundmail("gm_test_key", base_url=BASE)


def _response(body: Any = None) -> MagicMock:
    response = MagicMock()
    response.read.return_value = json.dumps(body if body is not None else {}).encode()
    response.headers = Message()
    response.__enter__.return_value = response
    return response


def _http_error(status: int, body: Any) -> urllib.error.HTTPError:
    return urllib.error.HTTPError(f"{BASE}/x", status, "error", Message(), io.BytesIO(json.dumps(body).encode()))


def _call(fn: Callable[[], Any], body: Any = None) -> tuple[Any, Any]:
    """Runs `fn` against one mocked response; returns its result and the request sent."""
    with patch("urllib.request.urlopen", return_value=_response(body)) as urlopen:
        result = fn()
    assert urlopen.call_count == 1
    return result, urlopen.call_args.args[0]


def _body(request: Any) -> Any:
    return json.loads(request.data) if request.data is not None else None


def test_client_has_contacts_and_lists(client: Groundmail) -> None:
    assert isinstance(client.contacts, ContactsResource)
    assert isinstance(client.contacts.imports, ContactImportsResource)
    assert isinstance(client.lists, ListsResource)


# ---------- Contacts ----------


def test_list_sends_every_filter(client: Groundmail) -> None:
    page = {"data": [{"id": "c_1"}], "has_more": False, "next_cursor": None}
    result, request = _call(
        lambda: client.contacts.list(
            limit=50, cursor="cur_1", email="ada+x@example.com", external_id="u_1", list=RESERVED
        ),
        page,
    )
    assert result == page
    assert request.method == "GET"
    assert request.full_url == (
        f"{BASE}/contacts?limit=50&cursor=cur_1&email=ada%2Bx%40example.com&external_id=u_1"
        "&list=beta%2Fusers%3Fx%3D1%23top+%2Ba"
    )
    assert request.data is None
    assert request.get_header("Authorization") == "Bearer gm_test_key"


def test_list_without_params(client: Groundmail) -> None:
    _, request = _call(lambda: client.contacts.list())
    assert request.full_url == f"{BASE}/contacts"


def test_create_posts_the_contact_and_unwraps_it(client: Groundmail) -> None:
    result, request = _call(
        lambda: client.contacts.create(
            email="ada@example.com",
            consent_source="signup_form",
            first_name="Ada",
            attributes={"plan": "pro", "seats": 3},
        ),
        {"contact": {"id": "c_1", "email": "ada@example.com"}},
    )
    assert result == {"id": "c_1", "email": "ada@example.com"}
    assert request.method == "POST"
    assert request.full_url == f"{BASE}/contacts"
    assert request.get_header("Content-type") == "application/json"
    assert _body(request) == {
        "email": "ada@example.com",
        "consent_source": "signup_form",
        "first_name": "Ada",
        "attributes": {"plan": "pro", "seats": 3},
    }


def test_create_needs_consent_source(client: Groundmail) -> None:
    with pytest.raises(TypeError):
        client.contacts.create(email="ada@example.com")  # type: ignore[call-arg]


def test_batch_posts_contacts_and_top_level_consent(client: Groundmail) -> None:
    answer = {"created": 1, "updated": 1, "errors": []}
    contacts = [{"email": "ada@example.com"}, {"email": "grace@example.com", "consent_source": "import"}]
    result, request = _call(lambda: client.contacts.batch(contacts, consent_source="signup_form"), answer)
    assert result == answer
    assert request.method == "POST"
    assert request.full_url == f"{BASE}/contacts/batch"
    assert request.get_header("Content-type") == "application/json"
    assert _body(request) == {"consent_source": "signup_form", "contacts": contacts}


def test_batch_returns_rows_left_out(client: Groundmail) -> None:
    answer = {"created": 998, "updated": 1, "errors": [{"index": 412, "message": "`email` must be a valid email address"}]}
    result, _ = _call(lambda: client.contacts.batch([{"email": "x"}], consent_source="signup_form"), answer)
    assert result["errors"] == [{"index": 412, "message": "`email` must be a valid email address"}]


def test_batch_sends_non_ascii_as_utf8_not_escapes(client: Groundmail) -> None:
    contacts = [{"email": f"user{i}@example.com", "first_name": "山田太郎", "last_name": "Ünlü"} for i in range(3)]
    _, request = _call(lambda: client.contacts.batch(contacts, consent_source="signup_form"))
    assert isinstance(request.data, bytes)
    assert b"\\u" not in request.data
    assert "山田太郎".encode("utf-8") in request.data
    assert "Ünlü".encode("utf-8") in request.data
    assert json.loads(request.data.decode("utf-8"))["contacts"] == contacts


def test_batch_422_returns_per_row_errors(client: Groundmail) -> None:
    rows = [{"index": 0, "message": "`email` must be a valid email address"}]
    error = _http_error(422, {"error": {"message": "No contact was valid", "code": "validation_error", "details": {"errors": rows}}})
    with patch("urllib.request.urlopen", side_effect=error):
        result = client.contacts.batch([{"email": "nope"}], consent_source="signup_form")
    assert result == {"created": 0, "updated": 0, "errors": rows}


def test_batch_422_without_row_errors_raises(client: Groundmail) -> None:
    error = _http_error(422, {"error": {"message": "Unprocessable", "code": "validation_error"}})
    with patch("urllib.request.urlopen", side_effect=error), pytest.raises(GroundmailError) as exc:
        client.contacts.batch([{"email": "nope"}], consent_source="signup_form")
    assert exc.value.status == 422


def test_batch_400_raises(client: Groundmail) -> None:
    error = _http_error(400, {"error": {"message": "More than 1,000 contacts", "code": "validation_error"}})
    with patch("urllib.request.urlopen", side_effect=error), pytest.raises(GroundmailError) as exc:
        client.contacts.batch([{"email": "a@example.com"}])
    assert exc.value.code == "validation_error"


def test_batch_refuses_a_single_contact(client: Groundmail) -> None:
    with patch("urllib.request.urlopen") as urlopen, pytest.raises(TypeError):
        client.contacts.batch({"email": "ada@example.com"})  # type: ignore[arg-type]
    urlopen.assert_not_called()


def test_get_encodes_the_id_and_unwraps(client: Groundmail) -> None:
    result, request = _call(lambda: client.contacts.get(RESERVED), {"contact": {"id": "c_1"}})
    assert result == {"id": "c_1"}
    assert request.method == "GET"
    assert request.full_url == f"{BASE}/contacts/{ENCODED}"


def test_update_patches_and_keeps_nulls(client: Groundmail) -> None:
    result, request = _call(
        lambda: client.contacts.update("c_1", first_name="Ada", external_id=None, attributes={"plan": "team"}),
        {"contact": {"id": "c_1"}},
    )
    assert result == {"id": "c_1"}
    assert request.method == "PATCH"
    assert request.full_url == f"{BASE}/contacts/c_1"
    assert _body(request) == {"first_name": "Ada", "external_id": None, "attributes": {"plan": "team"}}


def test_remove_deletes(client: Groundmail) -> None:
    result, request = _call(lambda: client.contacts.remove(RESERVED), {"ok": True})
    assert result == {"ok": True}
    assert request.method == "DELETE"
    assert request.full_url == f"{BASE}/contacts/{ENCODED}"
    assert request.data is None


def test_get_404_raises_not_found(client: Groundmail) -> None:
    error = _http_error(404, {"error": {"message": "Contact not found", "code": "not_found"}})
    with patch("urllib.request.urlopen", side_effect=error), pytest.raises(GroundmailError) as exc:
        client.contacts.get("c_missing")
    assert exc.value.status == 404
    assert exc.value.code == "not_found"


# ---------- Imports ----------

CSV_TEXT = "email,first_name,plan\nada@example.com,Ada,pro\nyuki@example.com,山田,team\n"
CSV_BYTES = CSV_TEXT.encode("utf-8")
IMPORT_QUERY = "consent_source=signup_form&list=beta%2Fusers%3Fx%3D1%23top+%2Ba&filename=users+2026.csv"


@pytest.mark.parametrize(
    "csv",
    [CSV_TEXT, CSV_BYTES, bytearray(CSV_BYTES), io.BytesIO(CSV_BYTES)],
    ids=["str", "bytes", "bytearray", "binary-file"],
)
def test_import_create_sends_csv_bytes_and_query(client: Groundmail, csv: Any) -> None:
    result, request = _call(
        lambda: client.contacts.imports.create(
            csv, consent_source="signup_form", list=RESERVED, filename="users 2026.csv"
        ),
        {"import": {"id": "imp_1", "status": "queued"}},
    )
    assert result == {"id": "imp_1", "status": "queued"}
    assert request.method == "POST"
    assert request.full_url == f"{BASE}/contacts/imports?{IMPORT_QUERY}"
    assert request.get_header("Content-type") == "text/csv"
    assert request.data == CSV_BYTES
    assert request.get_header("Authorization") == "Bearer gm_test_key"


def test_import_create_reads_a_file_on_disk(client: Groundmail, tmp_path: Path) -> None:
    # Bytes that aren't valid UTF-8 are still sent exactly; the API says whether it takes them.
    raw = b"email\r\nada@example.com\r\n\xff\xfe\r\n"
    path = tmp_path / "users.csv"
    path.write_bytes(raw)
    with path.open("rb") as file:
        _, request = _call(lambda: client.contacts.imports.create(file, consent_source="signup_form"), {"import": {}})
    assert request.data == raw
    assert request.full_url == f"{BASE}/contacts/imports?consent_source=signup_form"


def test_import_create_refuses_other_types(client: Groundmail) -> None:
    with patch("urllib.request.urlopen") as urlopen, pytest.raises(TypeError):
        client.contacts.imports.create(123, consent_source="signup_form")
    urlopen.assert_not_called()


def test_import_create_maps_errors(client: Groundmail) -> None:
    error = _http_error(404, {"error": {"message": "List not found", "code": "not_found"}})
    with patch("urllib.request.urlopen", side_effect=error), pytest.raises(GroundmailError) as exc:
        client.contacts.imports.create(CSV_TEXT, consent_source="signup_form", list="nope")
    assert exc.value.code == "not_found"


def test_import_create_refreshes_the_token_after_a_401() -> None:
    tokens = iter(["old_token", "new_token"])
    client = Groundmail(base_url=BASE, token_provider=lambda: next(tokens))
    unauthorized = _http_error(401, {"error": {"message": "Expired", "code": "unauthorized"}})
    with patch("urllib.request.urlopen", side_effect=[unauthorized, _response({"import": {"id": "imp_1"}})]) as urlopen:
        result = client.contacts.imports.create(CSV_BYTES, consent_source="signup_form")
    assert result == {"id": "imp_1"}
    assert urlopen.call_count == 2
    first, second = (call.args[0] for call in urlopen.call_args_list)
    assert first.get_header("Authorization") == "Bearer old_token"
    assert second.get_header("Authorization") == "Bearer new_token"
    assert second.data == CSV_BYTES
    assert second.get_header("Content-type") == "text/csv"


def test_import_get_list_and_cancel(client: Groundmail) -> None:
    result, request = _call(lambda: client.contacts.imports.get(RESERVED), {"import": {"id": "imp_1"}})
    assert result == {"id": "imp_1"}
    assert (request.method, request.full_url) == ("GET", f"{BASE}/contacts/imports/{ENCODED}")

    page = {"data": [], "has_more": False, "next_cursor": None}
    result, request = _call(lambda: client.contacts.imports.list(limit=10, cursor="cur_1"), page)
    assert result == page
    assert (request.method, request.full_url) == ("GET", f"{BASE}/contacts/imports?limit=10&cursor=cur_1")

    result, request = _call(lambda: client.contacts.imports.cancel(RESERVED), {"import": {"status": "cancelled"}})
    assert result == {"status": "cancelled"}
    assert (request.method, request.full_url) == ("POST", f"{BASE}/contacts/imports/{ENCODED}/cancel")
    assert request.data is None


# ---------- Lists ----------


def test_lists_list(client: Groundmail) -> None:
    page = {"data": [{"id": "l_1", "contact_count": 2}], "has_more": True, "next_cursor": "cur_2"}
    result, request = _call(lambda: client.lists.list(limit=5, cursor="cur_1"), page)
    assert result == page
    assert (request.method, request.full_url) == ("GET", f"{BASE}/lists?limit=5&cursor=cur_1")


def test_lists_create_unwraps(client: Groundmail) -> None:
    result, request = _call(
        lambda: client.lists.create(name="Beta users", description="Early access"),
        {"list": {"id": "l_1", "key": "beta-users"}},
    )
    assert result == {"id": "l_1", "key": "beta-users"}
    assert (request.method, request.full_url) == ("POST", f"{BASE}/lists")
    assert _body(request) == {"name": "Beta users", "description": "Early access"}


def test_lists_get_update_remove_encode_the_key(client: Groundmail) -> None:
    result, request = _call(lambda: client.lists.get(RESERVED), {"list": {"key": "k"}})
    assert result == {"key": "k"}
    assert (request.method, request.full_url) == ("GET", f"{BASE}/lists/{ENCODED}")

    result, request = _call(lambda: client.lists.update(RESERVED, name="Beta", description=None), {"list": {"name": "Beta"}})
    assert result == {"name": "Beta"}
    assert (request.method, request.full_url) == ("PATCH", f"{BASE}/lists/{ENCODED}")
    assert _body(request) == {"name": "Beta", "description": None}

    result, request = _call(lambda: client.lists.remove(RESERVED), {"ok": True})
    assert result == {"ok": True}
    assert (request.method, request.full_url) == ("DELETE", f"{BASE}/lists/{ENCODED}")


def test_lists_list_contacts(client: Groundmail) -> None:
    page = {"data": [{"id": "c_1"}], "has_more": False, "next_cursor": None}
    result, request = _call(lambda: client.lists.list_contacts(RESERVED, limit=100, cursor="cur_1"), page)
    assert result == page
    assert (request.method, request.full_url) == ("GET", f"{BASE}/lists/{ENCODED}/contacts?limit=100&cursor=cur_1")


def test_lists_add_contacts(client: Groundmail) -> None:
    answer = {"added": 1, "not_found": {"contact_ids": [], "emails": ["nobody@example.com"]}}
    result, request = _call(
        lambda: client.lists.add_contacts("beta-users", emails=["ada@example.com", "nobody@example.com"]), answer
    )
    assert result == answer
    assert (request.method, request.full_url) == ("POST", f"{BASE}/lists/beta-users/contacts")
    assert _body(request) == {"emails": ["ada@example.com", "nobody@example.com"]}

    _, request = _call(lambda: client.lists.add_contacts(RESERVED, contact_ids=["c_1"]))
    assert request.full_url == f"{BASE}/lists/{ENCODED}/contacts"
    assert _body(request) == {"contact_ids": ["c_1"]}


def test_lists_remove_contact_encodes_both_segments(client: Groundmail) -> None:
    result, request = _call(lambda: client.lists.remove_contact(RESERVED, "c/1"), {"ok": True})
    assert result == {"ok": True}
    assert (request.method, request.full_url) == ("DELETE", f"{BASE}/lists/{ENCODED}/contacts/c%2F1")


def test_lists_404_raises_not_found(client: Groundmail) -> None:
    error = _http_error(404, {"error": {"message": "List not found", "code": "not_found"}})
    with patch("urllib.request.urlopen", side_effect=error), pytest.raises(GroundmailError) as exc:
        client.lists.get("missing")
    assert exc.value.code == "not_found"


# ---------- The raw-body path leaves `request` as it was ----------


def test_request_still_sends_json(client: Groundmail) -> None:
    _, request = _call(lambda: client.request("POST", "/x", body={"name": "Zoë"}))
    assert request.get_header("Content-type") == "application/json"
    assert request.data == json.dumps({"name": "Zoë"}).encode("utf-8")


def test_request_raw_rejects_both_body_kinds() -> None:
    with pytest.raises(ValueError):
        groundmail.http.exchange(f"{BASE}/x", "POST", body={"a": 1}, data=b"a", headers={}, timeout=None)


# ---------- Contract: every /contacts and /lists operation has a Python method ----------

OPENAPI = Path(__file__).resolve().parents[3] / "openapi" / "groundmail.yaml"

# operationId -> the Python method that covers it, as a dotted path from the client.
OPERATION_METHODS = {
    "listContacts": "contacts.list",
    "createContact": "contacts.create",
    "batchContacts": "contacts.batch",
    "getContact": "contacts.get",
    "updateContact": "contacts.update",
    "deleteContact": "contacts.remove",
    "listContactImports": "contacts.imports.list",
    "createContactImport": "contacts.imports.create",
    "getContactImport": "contacts.imports.get",
    "cancelContactImport": "contacts.imports.cancel",
    "listLists": "lists.list",
    "createList": "lists.create",
    "getList": "lists.get",
    "updateList": "lists.update",
    "deleteList": "lists.remove",
    "listListContacts": "lists.list_contacts",
    "addListContacts": "lists.add_contacts",
    "removeListContact": "lists.remove_contact",
}

# Operations deliberately left out of the Python SDK, each with the reason. Empty today.
SKIPPED_OPERATIONS: dict[str, str] = {}


def _contact_operations() -> list[str]:
    """operationIds of every operation under a `/contacts*` or `/lists*` path in the API contract."""
    operations: list[str] = []
    in_scope = False
    for line in OPENAPI.read_text(encoding="utf-8").splitlines():
        path = re.match(r"^  (/\S*):\s*$", line)
        if path:
            in_scope = path.group(1).startswith(("/contacts", "/lists"))
            continue
        if re.match(r"^\S", line):
            in_scope = False
            continue
        operation = re.match(r"^      operationId:\s*'?([A-Za-z0-9_]+)'?\s*$", line)
        if in_scope and operation:
            operations.append(operation.group(1))
    return operations


def _resolve(client: Groundmail, dotted: str) -> Any:
    target: Any = client
    for name in dotted.split("."):
        target = getattr(target, name, None)
    return target


def test_every_contacts_and_lists_operation_has_a_python_method(client: Groundmail) -> None:
    if not OPENAPI.exists():
        pytest.skip("the API contract lives in the monorepo, next to this package")
    operations = _contact_operations()
    assert len(operations) >= len(OPERATION_METHODS), "parsed fewer /contacts and /lists operations than expected"

    missing = [op for op in operations if op not in OPERATION_METHODS and op not in SKIPPED_OPERATIONS]
    assert not missing, f"/contacts or /lists operations with no Python method: {missing}"

    unresolved = {op: dotted for op, dotted in OPERATION_METHODS.items() if not callable(_resolve(client, dotted))}
    assert not unresolved, f"mapped to methods that don't exist: {unresolved}"

    stale = sorted(set(OPERATION_METHODS) - set(operations))
    assert not stale, f"mapped operations no longer in the API contract: {stale}"
