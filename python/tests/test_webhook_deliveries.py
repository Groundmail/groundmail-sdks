from __future__ import annotations

import io
import json
import urllib.error
from email.message import Message
from typing import Any, Callable
from unittest.mock import MagicMock, patch

import pytest

from groundmail import Groundmail, GroundmailError, WebhookDeliveriesResource

BASE = "https://api.example.com"
# Ids go into the path: `/` must stay inside one segment.
WEBHOOK = "wh/1"
ENCODED_WEBHOOK = "wh%2F1"
DELIVERY = "del/9 x"
ENCODED_DELIVERY = "del%2F9%20x"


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


def test_client_has_webhook_deliveries(client: Groundmail) -> None:
    assert isinstance(client.webhooks.deliveries, WebhookDeliveriesResource)


def test_rotate_secret_posts_and_returns_webhook_and_secret(client: Groundmail) -> None:
    body = {"webhook": {"id": "wh_1", "url": "https://example.com/hook"}, "secret": "whsec_new"}
    result, request = _call(lambda: client.webhooks.rotate_secret(WEBHOOK), body)
    assert request.method == "POST"
    assert request.full_url == f"{BASE}/webhooks/{ENCODED_WEBHOOK}/secret"
    assert request.data is None
    assert request.get_header("Authorization") == "Bearer gm_test_key"
    assert result["webhook"] == {"id": "wh_1", "url": "https://example.com/hook"}
    assert result["secret"] == "whsec_new"


def test_list_sends_every_filter(client: Groundmail) -> None:
    page = {"deliveries": [{"id": "del_1", "status": "failed"}], "has_more": True, "next_cursor": "cur_2"}
    result, request = _call(
        lambda: client.webhooks.deliveries.list(
            WEBHOOK,
            status="failed",
            event="email.bounced",
            email_id="msg_1",
            q="ada@example.com",
            test=False,
            limit=25,
            cursor="cur_1",
        ),
        page,
    )
    assert request.method == "GET"
    assert request.full_url == (
        f"{BASE}/webhooks/{ENCODED_WEBHOOK}/deliveries"
        "?limit=25&cursor=cur_1&status=failed&event=email.bounced&email_id=msg_1&q=ada%40example.com&test=false"
    )
    assert request.data is None
    assert result["deliveries"] == [{"id": "del_1", "status": "failed"}]
    assert result["next_cursor"] == "cur_2"


def test_list_sends_test_true_as_lowercase(client: Groundmail) -> None:
    _, request = _call(lambda: client.webhooks.deliveries.list(WEBHOOK, test=True), {"deliveries": []})
    assert request.full_url == f"{BASE}/webhooks/{ENCODED_WEBHOOK}/deliveries?test=true"


def test_list_without_filters_sends_no_query_and_returns_an_empty_page(client: Groundmail) -> None:
    page = {"deliveries": [], "has_more": False, "next_cursor": None}
    result, request = _call(lambda: client.webhooks.deliveries.list(WEBHOOK), page)
    assert request.full_url == f"{BASE}/webhooks/{ENCODED_WEBHOOK}/deliveries"
    assert result["deliveries"] == []
    assert result["next_cursor"] is None


def test_list_skips_empty_string_filters(client: Groundmail) -> None:
    _, request = _call(lambda: client.webhooks.deliveries.list(WEBHOOK, q="", email_id=""), {"deliveries": []})
    assert request.full_url == f"{BASE}/webhooks/{ENCODED_WEBHOOK}/deliveries"


def test_get_encodes_both_ids(client: Groundmail) -> None:
    body = {"delivery": {"id": "del_9", "attempts": [{"status_code": 500}]}}
    result, request = _call(lambda: client.webhooks.deliveries.get(WEBHOOK, DELIVERY), body)
    assert request.method == "GET"
    assert request.full_url == f"{BASE}/webhooks/{ENCODED_WEBHOOK}/deliveries/{ENCODED_DELIVERY}"
    assert result == body


def test_resend_posts_and_returns_the_new_delivery(client: Groundmail) -> None:
    body = {"delivery": {"id": "del_10", "status": "pending"}}
    result, request = _call(lambda: client.webhooks.deliveries.resend(WEBHOOK, DELIVERY), body)
    assert request.method == "POST"
    assert request.full_url == f"{BASE}/webhooks/{ENCODED_WEBHOOK}/deliveries/{ENCODED_DELIVERY}/resend"
    assert request.data is None
    assert result == body


@pytest.mark.parametrize(
    "call",
    [
        pytest.param(lambda c: c.webhooks.rotate_secret(WEBHOOK), id="rotate_secret"),
        pytest.param(lambda c: c.webhooks.deliveries.list(WEBHOOK), id="list"),
        pytest.param(lambda c: c.webhooks.deliveries.get(WEBHOOK, DELIVERY), id="get"),
        pytest.param(lambda c: c.webhooks.deliveries.resend(WEBHOOK, DELIVERY), id="resend"),
    ],
)
def test_not_found_raises_groundmail_error(client: Groundmail, call: Callable[[Groundmail], Any]) -> None:
    error = _http_error(404, {"error": {"code": "not_found", "message": "Delivery not found"}})
    with patch("urllib.request.urlopen", side_effect=error):
        with pytest.raises(GroundmailError) as raised:
            call(client)
    assert raised.value.status == 404
    assert raised.value.code == "not_found"
    assert raised.value.message == "Delivery not found"
