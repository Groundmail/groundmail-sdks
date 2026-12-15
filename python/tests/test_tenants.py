from __future__ import annotations

import io
import json
import urllib.error
from email.message import Message
from typing import Any, Callable
from unittest.mock import MagicMock, patch

import pytest

from groundmail import Groundmail, GroundmailError, TenantDomainsResource, TenantsResource

BASE = "https://api.example.com"
# External ids are chosen by the customer: `/` and a space must stay inside one path segment.
TENANT = "acme/co 1"
ENCODED_TENANT = "acme%2Fco%201"
DOMAIN = "mail.acme.com"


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


def test_client_has_tenants_and_their_domains(client: Groundmail) -> None:
    assert isinstance(client.tenants, TenantsResource)
    assert isinstance(client.tenants.domains, TenantDomainsResource)


def test_list_sends_every_filter(client: Groundmail) -> None:
    page = {"data": [{"id": "tnt_1"}], "has_more": True, "next_cursor": "cur_2"}
    result, request = _call(lambda: client.tenants.list(limit=25, cursor="cur_1", status="paused"), page)
    assert result == page
    assert request.method == "GET"
    assert request.full_url == f"{BASE}/tenants?limit=25&cursor=cur_1&status=paused"
    assert request.data is None
    assert request.get_header("Authorization") == "Bearer gm_test_key"


def test_list_without_options_sends_no_query(client: Groundmail) -> None:
    _, request = _call(lambda: client.tenants.list(), {"data": []})
    assert request.full_url == f"{BASE}/tenants"


def test_create_sends_the_body_with_extra_fields(client: Groundmail) -> None:
    tenant = {"tenant": {"id": "tnt_1", "external_id": "cust_8412"}}
    result, request = _call(
        lambda: client.tenants.create(
            external_id="cust_8412",
            name="Acme Inc",
            default_from_domain=DOMAIN,
            daily_limit=None,
            metadata={"plan": "pro"},
        ),
        tenant,
    )
    assert result == tenant
    assert request.method == "POST"
    assert request.full_url == f"{BASE}/tenants"
    assert _body(request) == {
        "external_id": "cust_8412",
        "name": "Acme Inc",
        "default_from_domain": DOMAIN,
        "daily_limit": None,
        "metadata": {"plan": "pro"},
    }


def test_get_encodes_the_tenant(client: Groundmail) -> None:
    tenant = {"tenant": {"id": "tnt_1"}}
    result, request = _call(lambda: client.tenants.get(TENANT), tenant)
    assert result == tenant
    assert request.method == "GET"
    assert request.full_url == f"{BASE}/tenants/{ENCODED_TENANT}"
    assert request.data is None


def test_update_patches_the_tenant(client: Groundmail) -> None:
    _, request = _call(lambda: client.tenants.update(TENANT, name="Acme", default_from_domain=None))
    assert request.method == "PATCH"
    assert request.full_url == f"{BASE}/tenants/{ENCODED_TENANT}"
    assert _body(request) == {"name": "Acme", "default_from_domain": None}


def test_pause_with_reason(client: Groundmail) -> None:
    _, request = _call(lambda: client.tenants.pause(TENANT, reason="Customer asked us to stop"))
    assert request.method == "PATCH"
    assert request.full_url == f"{BASE}/tenants/{ENCODED_TENANT}"
    assert _body(request) == {"status": "paused", "reason": "Customer asked us to stop"}


def test_pause_without_reason_omits_it(client: Groundmail) -> None:
    _, request = _call(lambda: client.tenants.pause(TENANT))
    assert request.method == "PATCH"
    assert _body(request) == {"status": "paused"}


def test_resume_sets_active(client: Groundmail) -> None:
    _, request = _call(lambda: client.tenants.resume(TENANT))
    assert request.method == "PATCH"
    assert request.full_url == f"{BASE}/tenants/{ENCODED_TENANT}"
    assert _body(request) == {"status": "active"}


def test_delete(client: Groundmail) -> None:
    deleted = {"deleted": True, "id": "tnt_1"}
    result, request = _call(lambda: client.tenants.delete(TENANT), deleted)
    assert result == deleted
    assert request.method == "DELETE"
    assert request.full_url == f"{BASE}/tenants/{ENCODED_TENANT}"
    assert request.data is None


def test_stats_with_days(client: Groundmail) -> None:
    stats = {"stats": {"sent": 10}, "ramp": None}
    result, request = _call(lambda: client.tenants.stats(TENANT, days=30), stats)
    assert result == stats
    assert request.method == "GET"
    assert request.full_url == f"{BASE}/tenants/{ENCODED_TENANT}/stats?days=30"


def test_stats_without_days_sends_no_query(client: Groundmail) -> None:
    _, request = _call(lambda: client.tenants.stats(TENANT))
    assert request.full_url == f"{BASE}/tenants/{ENCODED_TENANT}/stats"


def test_domains_list(client: Groundmail) -> None:
    page = {"data": [{"name": DOMAIN}]}
    result, request = _call(lambda: client.tenants.domains.list(TENANT), page)
    assert result == page
    assert request.method == "GET"
    assert request.full_url == f"{BASE}/tenants/{ENCODED_TENANT}/domains"
    assert request.data is None


def test_domains_assign(client: Groundmail) -> None:
    _, request = _call(lambda: client.tenants.domains.assign(TENANT, DOMAIN), {"domain": {"name": DOMAIN}})
    assert request.method == "POST"
    assert request.full_url == f"{BASE}/tenants/{ENCODED_TENANT}/domains"
    assert _body(request) == {"domain": DOMAIN}


def test_domains_unassign_encodes_both_segments(client: Groundmail) -> None:
    _, request = _call(lambda: client.tenants.domains.unassign(TENANT, "dom/1?x#y"))
    assert request.method == "DELETE"
    assert request.full_url == f"{BASE}/tenants/{ENCODED_TENANT}/domains/dom%2F1%3Fx%23y"
    assert request.data is None


@pytest.mark.parametrize(
    "call",
    [
        lambda c: c.tenants.list(),
        lambda c: c.tenants.create(external_id="cust_1"),
        lambda c: c.tenants.get(TENANT),
        lambda c: c.tenants.update(TENANT, name="x"),
        lambda c: c.tenants.pause(TENANT),
        lambda c: c.tenants.resume(TENANT),
        lambda c: c.tenants.delete(TENANT),
        lambda c: c.tenants.stats(TENANT),
        lambda c: c.tenants.domains.list(TENANT),
        lambda c: c.tenants.domains.assign(TENANT, DOMAIN),
        lambda c: c.tenants.domains.unassign(TENANT, DOMAIN),
    ],
)
def test_not_found_raises_groundmail_error(client: Groundmail, call: Callable[[Groundmail], Any]) -> None:
    error = _http_error(404, {"error": {"code": "not_found", "message": "Tenant not found"}})
    with patch("urllib.request.urlopen", side_effect=error):
        with pytest.raises(GroundmailError) as raised:
            call(client)
    assert raised.value.status == 404
    assert raised.value.code == "not_found"
