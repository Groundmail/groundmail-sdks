"""Tenants: one per customer of your platform, each with its own domains, suppression list,
stats, pause switch and daily limit. Every method takes the tenant's external id (your id
for the customer) or its Groundmail id.
"""

from __future__ import annotations

from typing import Any

from groundmail.http import HttpClient
from groundmail.resources import _path_segment


def _tenant_path(tenant: str, *rest: str) -> str:
    """`/tenants/<tenant>/...`, each part encoded so an id like `acme/co 1` stays one segment."""
    return "/".join(["/tenants", *(_path_segment(part) for part in (tenant, *rest))])


class TenantDomainsResource:
    """The domains a tenant owns. Only that tenant can send from them."""

    def __init__(self, http: HttpClient) -> None:
        self._http = http

    def list(self, tenant: str) -> dict[str, Any]:
        """The tenant's domains, in `data`."""
        return self._http.request("GET", _tenant_path(tenant, "domains"))

    def assign(self, tenant: str, domain: str) -> dict[str, Any]:
        """Gives an existing domain of the account (name or id) to the tenant. Returns `domain`."""
        return self._http.request("POST", _tenant_path(tenant, "domains"), body={"domain": domain})

    def unassign(self, tenant: str, domain: str) -> dict[str, Any]:
        """Gives the tenant's domain (name or id) back to the whole account. The domain itself stays."""
        return self._http.request("DELETE", _tenant_path(tenant, "domains", domain))


class TenantsResource:
    """One tenant per customer of your platform. Responses are returned as the API sends them."""

    def __init__(self, http: HttpClient) -> None:
        self._http = http
        self.domains = TenantDomainsResource(http)

    def list(
        self,
        *,
        limit: int | None = None,
        cursor: str | None = None,
        status: str | None = None,
    ) -> dict[str, Any]:
        """A page of tenants (`data`, `has_more`, `next_cursor`), optionally only `active` or `paused` ones."""
        params = {"limit": limit, "cursor": cursor, "status": status}
        return self._http.request("GET", f"/tenants{self._http.query(params)}")

    def create(self, *, external_id: str, **params: Any) -> dict[str, Any]:
        """Creates a tenant and returns `tenant`.

        `external_id` is your id for this customer. Also takes `name`, `default_from_domain`,
        `stream_policy`, `daily_limit` and `metadata`; other fields are sent as given.
        """
        return self._http.request("POST", "/tenants", body={"external_id": external_id, **params})

    def get(self, tenant: str) -> dict[str, Any]:
        """One tenant, as `tenant`."""
        return self._http.request("GET", _tenant_path(tenant))

    def update(self, tenant: str, **params: Any) -> dict[str, Any]:
        """Changes `name`, `default_from_domain`, `stream_policy`, `daily_limit`, `metadata` or `status`.

        `None` clears a field. Returns `tenant`.
        """
        return self._http.request("PATCH", _tenant_path(tenant), body=params)

    def pause(self, tenant: str, reason: str | None = None) -> dict[str, Any]:
        """Stops the tenant's new sends until you resume it. `reason` is kept with the pause."""
        return self.update(tenant, status="paused", **({"reason": reason} if reason else {}))

    def resume(self, tenant: str) -> dict[str, Any]:
        """Lets a tenant you paused send again.

        A tenant Groundmail paused (`pause_source` `automated` or `admin`) can't be resumed
        this way: contact support.
        """
        return self.update(tenant, status="active")

    def delete(self, tenant: str) -> dict[str, Any]:
        """Deletes a tenant and its suppression list.

        Its domains go back to the account, its emails keep their history, and API keys
        limited to it stop working.
        """
        return self._http.request("DELETE", _tenant_path(tenant))

    def stats(self, tenant: str, *, days: int | None = None) -> dict[str, Any]:
        """Email counts and rates over the last `days` (1 to 90, default 7), plus the tenant's ramp today."""
        return self._http.request("GET", f"{_tenant_path(tenant, 'stats')}{self._http.query({'days': days})}")
