from __future__ import annotations

import io
import json
import re
import urllib.error
from datetime import datetime, timedelta, timezone
from email.message import Message
from pathlib import Path
from typing import Any, Callable
from unittest.mock import MagicMock, patch

import pytest

from groundmail import BroadcastsResource, Groundmail, GroundmailError

BASE = "https://api.example.com"
# Ids go in one path segment: `/` and a space must not split it.
BROADCAST = "bc/1 x"
ENCODED = "bc%2F1%20x"
PATH = f"{BASE}/broadcasts/{ENCODED}"
BROADCAST_BODY = {"broadcast": {"id": "bc_1", "name": "December update", "status": "draft"}}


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


def test_client_has_broadcasts(client: Groundmail) -> None:
    assert isinstance(client.broadcasts, BroadcastsResource)


# ---------- Drafts ----------


def test_list_sends_limit_and_cursor_and_returns_the_page(client: Groundmail) -> None:
    page = {"data": [{"id": "bc_1"}], "has_more": True, "next_cursor": "cur_2"}
    result, request = _call(lambda: client.broadcasts.list(limit=10, cursor="cur_1"), page)
    assert result == page
    assert request.method == "GET"
    assert request.full_url == f"{BASE}/broadcasts?limit=10&cursor=cur_1"
    assert request.data is None
    assert request.get_header("Authorization") == "Bearer gm_test_key"


def test_list_without_options_sends_no_query(client: Groundmail) -> None:
    _, request = _call(lambda: client.broadcasts.list(), {"data": []})
    assert request.full_url == f"{BASE}/broadcasts"


def test_create_sends_name_and_fields_and_returns_the_broadcast(client: Groundmail) -> None:
    result, request = _call(
        lambda: client.broadcasts.create(
            name="December update",
            lists=["newsletter"],
            from_="Acme <news@mail.acme.dev>",
            subject="What's new",
            html="<p>Hi</p>",
        ),
        BROADCAST_BODY,
    )
    assert result == BROADCAST_BODY["broadcast"]
    assert request.method == "POST"
    assert request.full_url == f"{BASE}/broadcasts"
    assert _body(request) == {
        "name": "December update",
        "lists": ["newsletter"],
        "from": "Acme <news@mail.acme.dev>",
        "subject": "What's new",
        "html": "<p>Hi</p>",
    }


def test_create_with_only_a_name(client: Groundmail) -> None:
    _, request = _call(lambda: client.broadcasts.create(name="Draft"), BROADCAST_BODY)
    assert _body(request) == {"name": "Draft"}


def test_get_encodes_the_id_and_unwraps(client: Groundmail) -> None:
    result, request = _call(lambda: client.broadcasts.get(BROADCAST), BROADCAST_BODY)
    assert result == BROADCAST_BODY["broadcast"]
    assert request.method == "GET"
    assert request.full_url == PATH
    assert request.data is None


def test_update_sends_only_the_fields_given_and_none_clears(client: Groundmail) -> None:
    result, request = _call(
        lambda: client.broadcasts.update(BROADCAST, subject="New subject", reply_to=None, from_="news@acme.dev"),
        BROADCAST_BODY,
    )
    assert result == BROADCAST_BODY["broadcast"]
    assert request.method == "PATCH"
    assert request.full_url == PATH
    assert _body(request) == {"subject": "New subject", "reply_to": None, "from": "news@acme.dev"}


def test_update_of_a_sent_broadcast_raises_conflict(client: Groundmail) -> None:
    error_body = {"error": {"code": "conflict", "message": "Only a draft can be changed"}}
    with patch("urllib.request.urlopen", side_effect=_http_error(409, error_body)):
        with pytest.raises(GroundmailError) as raised:
            client.broadcasts.update(BROADCAST, subject="Too late")
    assert raised.value.status == 409
    assert raised.value.code == "conflict"
    assert raised.value.message == "Only a draft can be changed"


def test_remove_returns_the_response_as_is(client: Groundmail) -> None:
    result, request = _call(lambda: client.broadcasts.remove(BROADCAST), {"ok": True})
    assert result == {"ok": True}
    assert request.method == "DELETE"
    assert request.full_url == PATH
    assert request.data is None


# ---------- Sending ----------


def test_send_now_posts_an_empty_body(client: Groundmail) -> None:
    sending = {"broadcast": {"id": "bc_1", "status": "sending"}}
    result, request = _call(lambda: client.broadcasts.send(BROADCAST), sending)
    assert result == sending["broadcast"]
    assert request.method == "POST"
    assert request.full_url == f"{PATH}/send"
    assert _body(request) == {}


def test_send_with_a_string_sends_it_as_given(client: Groundmail) -> None:
    _, request = _call(lambda: client.broadcasts.send(BROADCAST, "2026-12-20T09:00:00+01:00"), BROADCAST_BODY)
    assert _body(request) == {"scheduled_at": "2026-12-20T09:00:00+01:00"}


def test_send_with_an_empty_string_sends_it_so_the_api_refuses_it(client: Groundmail) -> None:
    # A blank form field must not turn into "send now to everyone".
    _, request = _call(lambda: client.broadcasts.send(BROADCAST, ""), BROADCAST_BODY)
    assert _body(request) == {"scheduled_at": ""}


def test_send_with_a_naive_datetime_reads_it_as_utc(client: Groundmail) -> None:
    _, request = _call(lambda: client.broadcasts.send(BROADCAST, datetime(2026, 12, 20, 9, 0)), BROADCAST_BODY)
    assert _body(request) == {"scheduled_at": "2026-12-20T09:00:00.000Z"}


def test_send_with_an_aware_datetime_converts_it_to_utc(client: Groundmail) -> None:
    berlin_winter = timezone(timedelta(hours=1))
    when = datetime(2026, 12, 20, 9, 30, 15, 250000, tzinfo=berlin_winter)
    _, request = _call(lambda: client.broadcasts.send(BROADCAST, when), BROADCAST_BODY)
    assert _body(request) == {"scheduled_at": "2026-12-20T08:30:15.250Z"}


def test_send_with_an_offset_that_crosses_midnight(client: Groundmail) -> None:
    when = datetime(2026, 12, 20, 22, 0, tzinfo=timezone(timedelta(hours=-5)))
    _, request = _call(lambda: client.broadcasts.send(BROADCAST, when), BROADCAST_BODY)
    assert _body(request) == {"scheduled_at": "2026-12-21T03:00:00.000Z"}


@pytest.mark.parametrize("method", ["cancel", "pause", "resume"])
def test_state_changes_post_and_unwrap(client: Groundmail, method: str) -> None:
    paused = {"broadcast": {"id": "bc_1", "status": "paused"}}
    result, request = _call(lambda: getattr(client.broadcasts, method)(BROADCAST), paused)
    assert result == paused["broadcast"]
    assert request.method == "POST"
    assert request.full_url == f"{PATH}/{method}"
    assert request.data is None


def test_resume_after_a_complaints_pause_raises(client: Groundmail) -> None:
    error_body = {"error": {"code": "conflict", "message": "Paused for complaints"}}
    with patch("urllib.request.urlopen", side_effect=_http_error(409, error_body)):
        with pytest.raises(GroundmailError) as raised:
            client.broadcasts.resume(BROADCAST)
    assert (raised.value.status, raised.value.code) == (409, "conflict")


# ---------- Test, preview, audience, recipients ----------


def test_test_with_one_address_returns_the_results(client: Groundmail) -> None:
    results = [{"to": "you@acme.dev", "email_id": "em_1"}]
    result, request = _call(lambda: client.broadcasts.test(BROADCAST, "you@acme.dev"), {"data": results})
    assert result == results
    assert request.method == "POST"
    assert request.full_url == f"{PATH}/test"
    assert _body(request) == {"to": "you@acme.dev"}


def test_test_with_a_list_of_addresses(client: Groundmail) -> None:
    results = [{"to": "a@acme.dev"}, {"to": "b@acme.dev"}]
    result, request = _call(lambda: client.broadcasts.test(BROADCAST, ("a@acme.dev", "b@acme.dev")), {"data": results})
    assert result == results
    assert _body(request) == {"to": ["a@acme.dev", "b@acme.dev"]}


def test_preview_without_email_posts_an_empty_body(client: Groundmail) -> None:
    preview = {"subject": "Hi Ada", "html": "<p>Hi Ada</p>", "text": "Hi Ada", "contact": None}
    result, request = _call(lambda: client.broadcasts.preview(BROADCAST), {"preview": preview})
    assert result == preview
    assert request.method == "POST"
    assert request.full_url == f"{PATH}/preview"
    assert _body(request) == {}


def test_preview_as_one_contact(client: Groundmail) -> None:
    preview = {"subject": "Hi Ada"}
    result, request = _call(lambda: client.broadcasts.preview(BROADCAST, email="ada@acme.dev"), {"preview": preview})
    assert result == preview
    assert _body(request) == {"email": "ada@acme.dev"}


def test_audience_returns_the_response_as_is(client: Groundmail) -> None:
    audience = {"recipients": 1840, "left_out": 23}
    result, request = _call(lambda: client.broadcasts.audience(BROADCAST), audience)
    assert result == audience
    assert request.method == "GET"
    assert request.full_url == f"{PATH}/audience"
    assert request.data is None


def test_recipients_sends_status_limit_and_cursor(client: Groundmail) -> None:
    page = {"data": [{"email": "ada@acme.dev", "status": "skipped"}], "has_more": False, "next_cursor": None}
    result, request = _call(
        lambda: client.broadcasts.recipients(BROADCAST, limit=50, cursor="cur_1", status="skipped"), page
    )
    assert result == page
    assert request.method == "GET"
    assert request.full_url == f"{PATH}/recipients?limit=50&cursor=cur_1&status=skipped"


def test_recipients_without_options_sends_no_query(client: Groundmail) -> None:
    _, request = _call(lambda: client.broadcasts.recipients(BROADCAST), {"data": []})
    assert request.full_url == f"{PATH}/recipients"


# ---------- Contract: every /broadcasts operation has a Python method ----------

OPENAPI = Path(__file__).resolve().parents[3] / "openapi" / "groundmail.yaml"

# operationId -> the Python method that covers it, as a dotted path from the client.
OPERATION_METHODS = {
    "listBroadcasts": "broadcasts.list",
    "createBroadcast": "broadcasts.create",
    "getBroadcast": "broadcasts.get",
    "updateBroadcast": "broadcasts.update",
    "deleteBroadcast": "broadcasts.remove",
    "sendBroadcast": "broadcasts.send",
    "cancelBroadcast": "broadcasts.cancel",
    "pauseBroadcast": "broadcasts.pause",
    "resumeBroadcast": "broadcasts.resume",
    "testBroadcast": "broadcasts.test",
    "listBroadcastRecipients": "broadcasts.recipients",
    "getBroadcastAudience": "broadcasts.audience",
    "previewBroadcast": "broadcasts.preview",
}

# Operations deliberately left out of the Python SDK, each with the reason. Empty today.
SKIPPED_OPERATIONS: dict[str, str] = {}


def _broadcast_operations() -> list[str]:
    """operationIds of every operation under a `/broadcasts*` path in the API contract."""
    operations: list[str] = []
    in_scope = False
    for line in OPENAPI.read_text(encoding="utf-8").splitlines():
        path = re.match(r"^  (/\S*):\s*$", line)
        if path:
            in_scope = path.group(1).startswith("/broadcasts")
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


def test_every_broadcasts_operation_has_a_python_method(client: Groundmail) -> None:
    if not OPENAPI.exists():
        pytest.skip("the API contract lives in the monorepo, next to this package")
    operations = _broadcast_operations()
    assert len(operations) >= len(OPERATION_METHODS), "parsed fewer /broadcasts operations than expected"

    missing = [op for op in operations if op not in OPERATION_METHODS and op not in SKIPPED_OPERATIONS]
    assert not missing, f"/broadcasts operations with no Python method: {missing}"

    unresolved = {op: dotted for op, dotted in OPERATION_METHODS.items() if not callable(_resolve(client, dotted))}
    assert not unresolved, f"mapped to methods that don't exist: {unresolved}"

    stale = sorted(set(OPERATION_METHODS) - set(operations))
    assert not stale, f"mapped operations no longer in the API contract: {stale}"
