"""Groundmail Python SDK — transactional email API client."""

from groundmail.broadcasts import BroadcastsResource
from groundmail.client import Groundmail
from groundmail.contacts import ContactImportsResource, ContactsResource, ListsResource
from groundmail.errors import GroundmailError
from groundmail.http import RawResponse
from groundmail.mailboxes import (
    MAILBOX_WAIT_MAX_SECONDS,
    MailboxAttachmentDownload,
    MailboxesResource,
    MailboxMessagesResource,
    MailboxThreadsResource,
    create_instant_mailbox,
)
from groundmail.resources import WebhookDeliveriesResource, WebhooksResource
from groundmail.tenants import TenantDomainsResource, TenantsResource
from groundmail.webhooks import build_signature_header, sign_webhook_payload, verify_webhook_signature

__all__ = [
    "BroadcastsResource",
    "ContactImportsResource",
    "ContactsResource",
    "Groundmail",
    "GroundmailError",
    "ListsResource",
    "MAILBOX_WAIT_MAX_SECONDS",
    "MailboxAttachmentDownload",
    "MailboxMessagesResource",
    "MailboxThreadsResource",
    "MailboxesResource",
    "RawResponse",
    "TenantDomainsResource",
    "TenantsResource",
    "WebhookDeliveriesResource",
    "WebhooksResource",
    "build_signature_header",
    "create_instant_mailbox",
    "sign_webhook_payload",
    "verify_webhook_signature",
]
DEFAULT_API_BASE_URL = "https://api.groundmail.dev"
