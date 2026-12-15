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
from groundmail import Groundmail, GroundmailError, MailboxAttachmentDownload

BASE = "https://api.example.com"
# `+` and `@` must stay inside one path segment.
ADDRESS = "signup+bot@agents.example.com"
ENCODED = "signup%2Bbot%40agents.example.com"


@pytest.fixture
def client() -> Groundmail:
    return Groundmail("gm_test_key", base_url=BASE)


def _response(body: Any = None, *, raw: bytes | None = None, headers: dict[str, str] | None = None) -> MagicMock:
    response = MagicMock()
    response.read.return_value = raw if raw is not None else json.dumps(body if body is not None else {}).encode()
    message = Message()
    for name, value in (headers or {}).items():
        message[name] = value
    response.headers = message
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


# ---------- Mailboxes ----------


def test_create_posts_params_and_returns_the_mailbox(client: Groundmail) -> None:
    result, request = _call(
        lambda: client.mailboxes.create(local_part="signup-bot", display_name="Signup bot", domain=None),
        {"mailbox": {"id": "mbx_1"}},
    )
    assert result == {"id": "mbx_1"}
    assert request.method == "POST"
    assert request.full_url == f"{BASE}/mailboxes"
    assert _body(request) == {"local_part": "signup-bot", "display_name": "Signup bot"}
    assert request.get_header("Authorization") == "Bearer gm_test_key"


def test_list_sends_query(client: Groundmail) -> None:
    result, request = _call(lambda: client.mailboxes.list(limit=10, cursor="c_1", tenant="cust_a"), {"data": []})
    assert result == {"data": []}
    assert request.method == "GET"
    assert request.full_url == f"{BASE}/mailboxes?tenant=cust_a&limit=10&cursor=c_1"
    assert request.data is None


def test_list_without_params(client: Groundmail) -> None:
    _, request = _call(lambda: client.mailboxes.list())
    assert request.full_url == f"{BASE}/mailboxes"


def test_get_encodes_an_address(client: Groundmail) -> None:
    result, request = _call(lambda: client.mailboxes.get(ADDRESS), {"mailbox": {"id": "mbx_1"}})
    assert result == {"id": "mbx_1"}
    assert request.method == "GET"
    assert request.full_url == f"{BASE}/mailboxes/{ENCODED}"


def test_update_patches(client: Groundmail) -> None:
    result, request = _call(
        lambda: client.mailboxes.update(ADDRESS, allowed_senders=["*@acme.com"]), {"mailbox": {"id": "mbx_1"}}
    )
    assert result == {"id": "mbx_1"}
    assert request.method == "PATCH"
    assert request.full_url == f"{BASE}/mailboxes/{ENCODED}"
    assert _body(request) == {"allowed_senders": ["*@acme.com"]}


def test_pause_with_and_without_reason(client: Groundmail) -> None:
    _, request = _call(lambda: client.mailboxes.pause(ADDRESS, reason="loop"), {"mailbox": {}})
    assert request.method == "PATCH"
    assert request.full_url == f"{BASE}/mailboxes/{ENCODED}"
    assert _body(request) == {"status": "paused", "reason": "loop"}
    _, request = _call(lambda: client.mailboxes.pause(ADDRESS), {"mailbox": {}})
    assert _body(request) == {"status": "paused"}


def test_resume(client: Groundmail) -> None:
    _, request = _call(lambda: client.mailboxes.resume(ADDRESS), {"mailbox": {}})
    assert request.method == "PATCH"
    assert _body(request) == {"status": "active"}


def test_usage(client: Groundmail) -> None:
    result, request = _call(lambda: client.mailboxes.usage(ADDRESS, days=7), {"usage": {"sent": 3}})
    assert result == {"sent": 3}
    assert request.method == "GET"
    assert request.full_url == f"{BASE}/mailboxes/{ENCODED}/usage?days=7"
    _, request = _call(lambda: client.mailboxes.usage(ADDRESS), {"usage": {}})
    assert request.full_url == f"{BASE}/mailboxes/{ENCODED}/usage"


def test_forward(client: Groundmail) -> None:
    result, request = _call(
        lambda: client.mailboxes.forward(ADDRESS, to="bot@acme.com"), {"mailbox": {"status": "forwarding"}}
    )
    assert result == {"status": "forwarding"}
    assert request.method == "POST"
    assert request.full_url == f"{BASE}/mailboxes/{ENCODED}/forward"
    assert _body(request) == {"to": "bot@acme.com"}


def test_delete(client: Groundmail) -> None:
    result, request = _call(lambda: client.mailboxes.delete(ADDRESS), {"deleted": True})
    assert result == {"deleted": True}
    assert request.method == "DELETE"
    assert request.full_url == f"{BASE}/mailboxes/{ENCODED}"


def test_delete_many_posts_to_mailboxes_delete(client: Groundmail) -> None:
    result, request = _call(
        lambda: client.mailboxes.delete_many(["mbx_1", ADDRESS]), {"deleted": ["mbx_1"], "not_found": [ADDRESS]}
    )
    assert result == {"deleted": ["mbx_1"], "not_found": [ADDRESS]}
    assert request.method == "POST"
    assert request.full_url == f"{BASE}/mailboxes/delete"
    assert _body(request) == {"ids": ["mbx_1", ADDRESS]}


def test_delete_many_with_an_empty_list_makes_no_request(client: Groundmail) -> None:
    with patch("urllib.request.urlopen") as urlopen:
        assert client.mailboxes.delete_many([]) == {"deleted": [], "not_found": []}
    urlopen.assert_not_called()


def test_delete_many_refuses_a_single_string(client: Groundmail) -> None:
    with patch("urllib.request.urlopen") as urlopen, pytest.raises(TypeError, match="list"):
        client.mailboxes.delete_many("mbx_1")  # type: ignore[arg-type]
    urlopen.assert_not_called()


def test_set_owner(client: Groundmail) -> None:
    _, request = _call(lambda: client.mailboxes.set_owner(ADDRESS, "ada@example.com"), {"owner_email": "a"})
    assert request.method == "POST"
    assert request.full_url == f"{BASE}/mailboxes/{ENCODED}/owner"
    assert _body(request) == {"owner_email": "ada@example.com"}


def test_verify_owner(client: Groundmail) -> None:
    result, request = _call(lambda: client.mailboxes.verify_owner(ADDRESS, "123456"), {"level": "verified"})
    assert result == {"level": "verified"}
    assert request.method == "POST"
    assert request.full_url == f"{BASE}/mailboxes/{ENCODED}/owner/verify"
    assert _body(request) == {"code": "123456"}


def test_another_accounts_mailbox_raises_not_found(client: Groundmail) -> None:
    error = _http_error(404, {"error": {"message": "Mailbox not found", "code": "not_found"}})
    with patch("urllib.request.urlopen", side_effect=error), pytest.raises(GroundmailError) as exc:
        client.mailboxes.get("mbx_someone_else")
    assert exc.value.status == 404
    assert exc.value.code == "not_found"


def test_create_instant_mailbox_sends_no_key() -> None:
    body = {"mailbox": {"id": "mbx_1"}, "api_key": "gm_mbx_1", "level": "none"}
    with patch("urllib.request.urlopen", return_value=_response(body)) as urlopen:
        result = groundmail.create_instant_mailbox(local_part="bot", source="docs", base_url=f"{BASE}/")
    assert result == body
    request = urlopen.call_args.args[0]
    assert request.method == "POST"
    assert request.full_url == f"{BASE}/mailboxes/instant"
    assert request.get_header("Authorization") is None
    assert _body(request) == {"local_part": "bot", "source": "docs"}


def test_create_instant_mailbox_raises_on_error() -> None:
    error = _http_error(429, {"error": {"message": "Too many new mailboxes", "code": "rate_limited"}})
    with patch("urllib.request.urlopen", side_effect=error), pytest.raises(GroundmailError) as exc:
        groundmail.create_instant_mailbox(base_url=BASE)
    assert exc.value.status == 429
    assert exc.value.code == "rate_limited"


# ---------- Messages ----------


def test_messages_list_sends_every_filter(client: Groundmail) -> None:
    _, request = _call(
        lambda: client.mailboxes.messages.list(
            ADDRESS,
            q="code",
            from_="noreply+x@service.com",
            thread="thd_1",
            label="otp",
            unread=True,
            since="2026-12-15T10:00:00Z",
            include_held=False,
            limit=5,
            cursor="c_1",
        ),
        {"data": []},
    )
    assert request.method == "GET"
    assert request.full_url == (
        f"{BASE}/mailboxes/{ENCODED}/messages?q=code&from=noreply%2Bx%40service.com&thread=thd_1&label=otp"
        "&unread=true&since=2026-12-15T10%3A00%3A00Z&include_held=false&limit=5&cursor=c_1"
    )


def test_messages_get_returns_the_message(client: Groundmail) -> None:
    result, request = _call(lambda: client.mailboxes.messages.get(ADDRESS, "mbm_1"), {"message": {"code": "123"}})
    assert result == {"code": "123"}
    assert request.method == "GET"
    assert request.full_url == f"{BASE}/mailboxes/{ENCODED}/messages/mbm_1"


def test_messages_update(client: Groundmail) -> None:
    result, request = _call(
        lambda: client.mailboxes.messages.update(ADDRESS, "mbm_1", labels=["done"], read=True), {"message": {"id": "m"}}
    )
    assert result == {"id": "m"}
    assert request.method == "PATCH"
    assert request.full_url == f"{BASE}/mailboxes/{ENCODED}/messages/mbm_1"
    assert _body(request) == {"labels": ["done"], "read": True}


def test_messages_send_with_idempotency_key(client: Groundmail) -> None:
    attachment = {"name": "a.txt", "content_type": "text/plain", "data": "aGk="}
    result, request = _call(
        lambda: client.mailboxes.messages.send(
            ADDRESS,
            to="ada@example.com",
            subject="Hello",
            text="Hi",
            attachments=[attachment],
            idempotency_key="key-1",
        ),
        {"object": "mailbox_send", "message_id": "mbm_2"},
    )
    assert result["message_id"] == "mbm_2"
    assert request.method == "POST"
    assert request.full_url == f"{BASE}/mailboxes/{ENCODED}/messages"
    assert request.get_header("Idempotency-key") == "key-1"
    assert _body(request) == {"to": "ada@example.com", "subject": "Hello", "text": "Hi", "attachments": [attachment]}


def test_messages_send_without_idempotency_key_sends_no_header(client: Groundmail) -> None:
    _, request = _call(lambda: client.mailboxes.messages.send(ADDRESS, to=["a@x.com"], subject="S", html="<p>h</p>"))
    assert request.get_header("Idempotency-key") is None
    assert _body(request) == {"to": ["a@x.com"], "subject": "S", "html": "<p>h</p>"}


def test_messages_reply(client: Groundmail) -> None:
    _, request = _call(
        lambda: client.mailboxes.messages.reply(
            ADDRESS, "mbm_1", markdown="**Thanks**", reply_all=True, idempotency_key="reply-1"
        ),
        {"object": "mailbox_send"},
    )
    assert request.method == "POST"
    assert request.full_url == f"{BASE}/mailboxes/{ENCODED}/messages/mbm_1/reply"
    assert request.get_header("Idempotency-key") == "reply-1"
    assert _body(request) == {"markdown": "**Thanks**", "reply_all": True}


def test_download_attachment_returns_exact_bytes(client: Groundmail) -> None:
    payload = b"\x89PNG\r\n\x1a\n\xff\xfe\x00\x80binary"
    response = _response(
        raw=payload,
        headers={
            "Content-Type": "image/png",
            "Content-Disposition": "attachment; filename=\"r_sum_.png\"; filename*=UTF-8''r%C3%A9sum%C3%A9.png",
        },
    )
    with patch("urllib.request.urlopen", return_value=response) as urlopen:
        result = client.mailboxes.messages.download_attachment(ADDRESS, "mbm_1", "att_1")
    assert result == MailboxAttachmentDownload(
        content=payload, content_type="image/png", filename="résumé.png", size=len(payload)
    )
    request = urlopen.call_args.args[0]
    assert request.method == "GET"
    assert request.full_url == f"{BASE}/mailboxes/{ENCODED}/messages/mbm_1/attachments/att_1"
    assert request.get_header("Authorization") == "Bearer gm_test_key"


def test_download_attachment_without_headers(client: Groundmail) -> None:
    with patch("urllib.request.urlopen", return_value=_response(raw=b"\x00\xff")):
        result = client.mailboxes.messages.download_attachment("mbm_x", "mbm_1", "att_1")
    assert result.content == b"\x00\xff"
    assert result.content_type == "application/octet-stream"
    assert result.filename is None


def test_download_attachment_plain_filename(client: Groundmail) -> None:
    response = _response(raw=b"x", headers={"Content-Disposition": 'attachment; filename="invoice.pdf"'})
    with patch("urllib.request.urlopen", return_value=response):
        assert client.mailboxes.messages.download_attachment("mbx_1", "mbm_1", "att_1").filename == "invoice.pdf"


def test_download_attachment_maps_errors(client: Groundmail) -> None:
    error = _http_error(404, {"error": {"message": "Not found", "code": "not_found"}})
    with patch("urllib.request.urlopen", side_effect=error), pytest.raises(GroundmailError) as exc:
        client.mailboxes.messages.download_attachment("mbx_1", "mbm_1", "att_1")
    assert exc.value.code == "not_found"


# ---------- Threads ----------


def test_threads_list_sends_every_filter(client: Groundmail) -> None:
    result, request = _call(
        lambda: client.mailboxes.threads.list(
            ADDRESS,
            label="otp",
            participant="ada@example.com",
            unread=False,
            archived=True,
            since="2026-12-01",
            include_held=True,
            limit=2,
            cursor="c_2",
        ),
        {"data": []},
    )
    assert result == {"data": []}
    assert request.method == "GET"
    assert request.full_url == (
        f"{BASE}/mailboxes/{ENCODED}/threads?label=otp&participant=ada%40example.com&unread=false&archived=true"
        "&since=2026-12-01&include_held=true&limit=2&cursor=c_2"
    )


def test_threads_get(client: Groundmail) -> None:
    result, request = _call(
        lambda: client.mailboxes.threads.get(ADDRESS, "thd_1", include_held=True), {"thread": {"id": "thd_1"}}
    )
    assert result == {"id": "thd_1"}
    assert request.method == "GET"
    assert request.full_url == f"{BASE}/mailboxes/{ENCODED}/threads/thd_1?include_held=true"


def test_threads_update(client: Groundmail) -> None:
    result, request = _call(
        lambda: client.mailboxes.threads.update(ADDRESS, "thd_1", archived=True), {"thread": {"id": "thd_1"}}
    )
    assert result == {"id": "thd_1"}
    assert request.method == "PATCH"
    assert request.full_url == f"{BASE}/mailboxes/{ENCODED}/threads/thd_1"
    assert _body(request) == {"archived": True}


# ---------- Wait ----------


def _timeout_error(since: str) -> urllib.error.HTTPError:
    return _http_error(408, {"error": {"message": "Nothing arrived", "code": "timeout", "details": {"since": since}}})


def test_wait_returns_the_message(client: Groundmail) -> None:
    with patch("urllib.request.urlopen", return_value=_response({"message": {"code": "424242"}})) as urlopen:
        result = client.mailboxes.wait(
            ADDRESS, from_="noreply@service.com", since="2026-12-15T10:00:00Z", thread="thd_1"
        )
    assert result == {"code": "424242"}
    request = urlopen.call_args.args[0]
    assert request.method == "GET"
    assert request.full_url == (
        f"{BASE}/mailboxes/{ENCODED}/wait?timeout=30&since=2026-12-15T10%3A00%3A00Z"
        "&from=noreply%40service.com&thread=thd_1"
    )
    assert urlopen.call_args.kwargs["timeout"] > 60


def test_wait_longer_than_a_minute_carries_since_forward_then_times_out(client: Groundmail) -> None:
    errors = [
        _timeout_error("2026-12-15T10:01:00Z"),
        _timeout_error("2026-12-15T10:02:00Z"),
        _timeout_error("2026-12-15T10:02:30Z"),
    ]
    with patch("urllib.request.urlopen", side_effect=errors) as urlopen, pytest.raises(GroundmailError) as exc:
        client.mailboxes.wait(ADDRESS, timeout=150)

    assert urlopen.call_count == 3
    urls = [call.args[0].full_url for call in urlopen.call_args_list]
    assert urls == [
        f"{BASE}/mailboxes/{ENCODED}/wait?timeout=60",
        f"{BASE}/mailboxes/{ENCODED}/wait?timeout=60&since=2026-12-15T10%3A01%3A00Z",
        f"{BASE}/mailboxes/{ENCODED}/wait?timeout=30&since=2026-12-15T10%3A02%3A00Z",
    ]
    assert all(call.kwargs["timeout"] > 60 for call in urlopen.call_args_list)
    assert exc.value.status == 408
    assert exc.value.code == "timeout"
    assert exc.value.details["since"] == "2026-12-15T10:02:30Z"
    assert "150 seconds" in exc.value.message


def test_wait_keeps_going_after_a_timeout_until_a_message_arrives(client: Groundmail) -> None:
    responses = [_timeout_error("2026-12-15T10:01:00Z"), _response({"message": {"id": "mbm_1"}})]
    with patch("urllib.request.urlopen", side_effect=responses) as urlopen:
        assert client.mailboxes.wait("mbx_1", timeout=90) == {"id": "mbm_1"}
    assert urlopen.call_count == 2
    assert (
        urlopen.call_args.args[0].full_url == f"{BASE}/mailboxes/mbx_1/wait?timeout=30&since=2026-12-15T10%3A01%3A00Z"
    )


@pytest.mark.parametrize("timeout", [0, -5])
def test_wait_with_no_time_checks_once(client: Groundmail, timeout: float) -> None:
    with patch("urllib.request.urlopen", side_effect=[_timeout_error("2026-12-15T10:00:00Z")]) as urlopen:
        with pytest.raises(GroundmailError) as exc:
            client.mailboxes.wait("mbx_1", timeout=timeout)
    assert urlopen.call_count == 1
    assert urlopen.call_args.args[0].full_url == f"{BASE}/mailboxes/mbx_1/wait?timeout=0"
    assert exc.value.code == "timeout"
    assert exc.value.details == {"since": "2026-12-15T10:00:00Z"}


def test_wait_raises_other_errors_straight_away(client: Groundmail) -> None:
    error = _http_error(404, {"error": {"message": "Mailbox not found", "code": "not_found"}})
    with patch("urllib.request.urlopen", side_effect=[error]) as urlopen, pytest.raises(GroundmailError) as exc:
        client.mailboxes.wait("mbx_1", timeout=150)
    assert urlopen.call_count == 1
    assert exc.value.code == "not_found"


def test_other_calls_keep_the_default_socket_timeout(client: Groundmail) -> None:
    with patch("urllib.request.urlopen", return_value=_response({"mailbox": {}})) as urlopen:
        client.mailboxes.get("mbx_1")
        client.domains.list()
    assert all(call.kwargs == {} for call in urlopen.call_args_list)


# ---------- Contract: every /mailboxes operation has a Python method ----------

OPENAPI = Path(__file__).resolve().parents[3] / "openapi" / "groundmail.yaml"

# operationId -> the Python callable that covers it, as a dotted path from the client
# (or from the `groundmail` module, for functions that need no client).
OPERATION_METHODS = {
    "listMailboxes": "mailboxes.list",
    "createMailbox": "mailboxes.create",
    "deleteMailboxes": "mailboxes.delete_many",
    "createInstantMailbox": "groundmail:create_instant_mailbox",
    "setMailboxOwner": "mailboxes.set_owner",
    "verifyMailboxOwner": "mailboxes.verify_owner",
    "getMailbox": "mailboxes.get",
    "updateMailbox": "mailboxes.update",
    "deleteMailbox": "mailboxes.delete",
    "forwardMailbox": "mailboxes.forward",
    "listMailboxThreads": "mailboxes.threads.list",
    "getMailboxThread": "mailboxes.threads.get",
    "updateMailboxThread": "mailboxes.threads.update",
    "listMailboxMessages": "mailboxes.messages.list",
    "sendMailboxMessage": "mailboxes.messages.send",
    "getMailboxMessage": "mailboxes.messages.get",
    "updateMailboxMessage": "mailboxes.messages.update",
    "replyToMailboxMessage": "mailboxes.messages.reply",
    "getMailboxAttachment": "mailboxes.messages.download_attachment",
    "waitForMailboxMessage": "mailboxes.wait",
    "getMailboxUsage": "mailboxes.usage",
}

# Operations deliberately left out of the Python SDK, each with the reason. Empty today.
SKIPPED_OPERATIONS: dict[str, str] = {}


def _mailbox_operations() -> list[str]:
    """operationIds of every operation under a `/mailboxes*` path in the API contract."""
    operations: list[str] = []
    in_mailboxes = False
    for line in OPENAPI.read_text(encoding="utf-8").splitlines():
        path = re.match(r"^  (/\S*):\s*$", line)
        if path:
            in_mailboxes = path.group(1).startswith("/mailboxes")
            continue
        if re.match(r"^\S", line):
            in_mailboxes = False
            continue
        operation = re.match(r"^      operationId:\s*'?([A-Za-z0-9_]+)'?\s*$", line)
        if in_mailboxes and operation:
            operations.append(operation.group(1))
    return operations


def _resolve(client: Groundmail, dotted: str) -> Any:
    if dotted.startswith("groundmail:"):
        return getattr(groundmail, dotted.split(":", 1)[1], None)
    target: Any = client
    for name in dotted.split("."):
        target = getattr(target, name, None)
    return target


def test_every_mailbox_operation_has_a_python_method(client: Groundmail) -> None:
    if not OPENAPI.exists():
        pytest.skip("the API contract lives in the monorepo, next to this package")
    operations = _mailbox_operations()
    assert len(operations) >= len(OPERATION_METHODS), "parsed fewer /mailboxes operations than expected"

    missing = [op for op in operations if op not in OPERATION_METHODS and op not in SKIPPED_OPERATIONS]
    assert not missing, f"/mailboxes operations with no Python method: {missing}"

    unresolved = {op: dotted for op, dotted in OPERATION_METHODS.items() if not callable(_resolve(client, dotted))}
    assert not unresolved, f"mapped to methods that don't exist: {unresolved}"

    stale = sorted(set(OPERATION_METHODS) - set(operations))
    assert not stale, f"mapped operations no longer in the API contract: {stale}"
