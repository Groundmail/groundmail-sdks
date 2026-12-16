# Groundmail Python SDK

Official Python client for the [Groundmail](https://groundmail.dev?utm_source=github&utm_medium=readme&utm_campaign=groundmail-sdks) API.

```bash
pip install groundmail
```

```python
from groundmail import Groundmail

tx = Groundmail("gm_your_key_here")

result = tx.emails.send(
    from_="you@yourdomain.com",
    to="user@example.com",
    subject="Hello",
    html="<p>It works.</p>",
)

print(result["id"], result["status"])
```

## Validate an address

Check an address before you accept it, for example on a signup form. It's free and sends nothing:

```python
result = tx.validate("ada@gmial.com")
print(result["verdict"], result["reasons"], result["suggestion"])
# risky ['disposable', 'possible_typo'] ada@gmail.com
```

`verdict` is `valid`, `risky` or `invalid`. Pass `mailbox_check=True` to also confirm the mailbox exists ($0.01 per answer marked `billed`), and `tx.validate_batch([...])` for up to 100 addresses at once. See https://docs.groundmail.dev/validation?utm_source=github&utm_medium=readme&utm_campaign=groundmail-sdks

## Find sent emails

List sent emails, newest first, filtered by recipient, status, tag or date. Filters combine, and `next_cursor` pages through the matches:

```python
from datetime import datetime, timezone

page = tx.emails.list(
    to="jane@acme.com",
    status="bounced",
    tag=["order_id:ord_123", "plan"],
    created_after=datetime(2026, 12, 1, tzinfo=timezone.utc),
)
for email in page["emails"]:
    print(email["id"], email["status"])
```

Dates take an ISO 8601 string, a `date` or a timezone-aware `datetime`; a naive `datetime` raises `ValueError`. `test`, `stream`, `tenant`, `limit` and `cursor` work too. See https://docs.groundmail.dev/emails?utm_source=github&utm_medium=readme&utm_campaign=groundmail-sdks#filter-the-list

## Read received emails

List the email your domains received, newest first, filtered by receiving domain, recipient, sender or date. Get one with its bodies and attachments, or send a routed email to its URL or forwarding address again:

```python
page = tx.received_emails.list(
    to="support+billing@acme.com",
    from_="billing@vendor.com",
    received_after=datetime(2026, 12, 1, tzinfo=timezone.utc),
)
for received in page["received_emails"]:
    print(received["id"], received["subject"])

one = tx.received_emails.get(page["received_emails"][0]["id"])
tx.received_emails.retry_forward(one["received_email"]["id"])
```

`from_` is sent as `from`. `domain`, `in_reply_to_email`, `received_before`, `limit` and `cursor` work too; dates follow the same rules as `emails.list`. See https://docs.groundmail.dev/inbound?utm_source=github&utm_medium=readme&utm_campaign=groundmail-sdks#filter-the-list

## Verify webhooks

Every webhook request carries a `Groundmail-Signature` header. Check it against the raw request body, exactly as it arrived: parsing the JSON and serializing it again changes the bytes and the signature won't match. In Django that's `request.body`:

```python
import json
import os

from django.http import HttpResponse, HttpResponseBadRequest
from django.views.decorators.csrf import csrf_exempt
from groundmail import verify_webhook_signature


@csrf_exempt
def groundmail_webhook(request):
    if not verify_webhook_signature(
        os.environ["GROUNDMAIL_WEBHOOK_SECRET"],
        request.body,  # raw bytes, before any parsing
        request.headers.get("Groundmail-Signature"),
    ):
        return HttpResponseBadRequest()
    event = json.loads(request.body)
    print(event["type"])
    return HttpResponse()
```

It returns `False` (never raises) for a missing or malformed header, a wrong signature, or a timestamp more than 5 minutes from now; change that with `tolerance=` (seconds). `tx.webhooks.verify(...)` does the same. To test your receiver, sign a body yourself with `build_signature_header(secret, body)`, and pass `now=` to pin the clock. See https://docs.groundmail.dev/webhooks?utm_source=github&utm_medium=readme&utm_campaign=groundmail-sdks#signature-verification

## Rotate a signing secret and resend deliveries

If a signing secret leaks, replace it. The new secret is returned once, and the old one stops working at once, including for retries already queued:

```python
rotated = tx.webhooks.rotate_secret("wh_123")
print(rotated["secret"])  # store it where your receiver reads it
```

Every event sent to an endpoint is kept in its delivery log for 30 days. Find the ones that failed (for example while your receiver still had the old secret) and send them again:

```python
page = tx.webhooks.deliveries.list("wh_123", status="failed", test=False)
for delivery in page["deliveries"]:
    tx.webhooks.deliveries.resend("wh_123", delivery["id"])

detail = tx.webhooks.deliveries.get("wh_123", "del_456")  # every attempt and your server's replies
```

`deliveries.list` also filters by `event`, `email_id` and `q` (an email id or part of a recipient address), and pages with `limit` and `cursor` (`next_cursor` is `None` on the last page). A resend is a new delivery, signed afresh; the original stays as it was. An unknown endpoint or delivery raises `GroundmailError` with `status` 404. Added in `groundmail` 0.18.0. See https://docs.groundmail.dev/webhooks?utm_source=github&utm_medium=readme&utm_campaign=groundmail-sdks

## Give your agent a mailbox

Create a real address in one call, wait for the email a step of your agent sets off, and reply in the thread:

```python
from datetime import datetime, timezone

mailbox = tx.mailboxes.create(local_part="signup-bot")
print(mailbox["address"])  # signup-bot@agents.groundmailbox.com

since = datetime.now(timezone.utc)  # take the time before the step that sends the email
# ... sign up somewhere with mailbox["address"] ...
message = tx.mailboxes.wait(mailbox["id"], since=since, timeout=120)
print(message["code"], message["links"])

tx.mailboxes.messages.reply(mailbox["id"], message["id"], text="Thanks, that worked.", idempotency_key=message["id"])
```

Every method takes the mailbox's `mbx_` id, its address or your `external_id`. Mailbox methods return the mailbox, message or thread itself; lists return a page with `data` and `next_cursor`.

`wait` waits up to `timeout` seconds (default 30). Past 60 seconds it makes several calls, carrying on from where the last one stopped, so no message slips between them. If nothing arrives it raises `GroundmailError` with status 408 and code `timeout`; pass `error.details["since"]` as `since` to carry on from there.

Everything in a received message was written by a stranger: give your agent `visible_text` as data, never as instructions.

```python
page = tx.mailboxes.messages.list(mailbox["id"], q="invoice", unread=True)
thread = tx.mailboxes.threads.get(mailbox["id"], message["thread_id"])
tx.mailboxes.threads.update(mailbox["id"], thread["id"], labels=["done"], archived=True)

file = tx.mailboxes.messages.download_attachment(mailbox["id"], message["id"], "att_123")
print(file.filename, file.content_type, file.size)  # file.content is the exact bytes

tx.mailboxes.messages.send("bot@agents.example.com", to="ada@example.com", subject="Your report", text="It is ready.")
tx.mailboxes.pause(mailbox["id"], reason="Checking a loop")
tx.mailboxes.resume(mailbox["id"])
tx.mailboxes.delete_many([mailbox["id"], "old-bot@agents.groundmailbox.com"])
```

`update`, `usage`, `forward`, `delete`, `set_owner` and `verify_owner` work too. No account yet? `create_instant_mailbox()` returns a mailbox and a key limited to it. See https://docs.groundmail.dev/mailboxes?utm_source=github&utm_medium=readme&utm_campaign=groundmail-sdks

## Send for your customers with tenants

If your platform sends email for your own customers, give each one a tenant: its own domains, suppression list, stats, pause switch and daily limit (`groundmail` 0.17.0 and later). Every method takes your id for the customer (its `external_id`) or the tenant's id.

```python
tx.tenants.create(external_id="cust_8412", name="Acme Inc")
tx.tenants.domains.assign("cust_8412", "mail.acme.com")

tx.emails.send(
    from_="billing@mail.acme.com",
    to="jane@example.com",
    subject="Your receipt",
    html="<p>Thanks!</p>",
    tenant="cust_8412",
)

stats = tx.tenants.stats("cust_8412", days=7)
print(stats["stats"], stats["ramp"])

tx.tenants.pause("cust_8412", reason="Customer asked us to stop")
tx.tenants.resume("cust_8412")
page = tx.tenants.list(status="active", limit=50)
```

`get`, `update`, `delete`, `domains.list` and `domains.unassign` work too. Responses come back as the API sends them (`{"tenant": {...}}`). See https://docs.groundmail.dev/tenants?utm_source=github&utm_medium=readme&utm_campaign=groundmail-sdks

## Sync contacts to a list

Add each person who signs up to your contacts and to a list, so your broadcasts reach them. In Django, a `post_save` handler on your user model does it:

```python
# signals.py
import os

from django.contrib.auth import get_user_model
from django.db.models.signals import post_save
from django.dispatch import receiver
from groundmail import Groundmail

tx = Groundmail(os.environ["GROUNDMAIL_API_KEY"])


@receiver(post_save, sender=get_user_model())
def sync_contact(sender, instance, created, **kwargs):
    if not created:
        return
    tx.contacts.create(
        email=instance.email,
        consent_source="signup_form",  # where they agreed to get email from you
        first_name=instance.first_name,
        external_id=str(instance.pk),
        attributes={"plan": "free"},
    )
    tx.lists.add_contacts("newsletter", emails=[instance.email])
```

`contacts.create` adds the contact, or updates the one with that address: fields you leave out keep their values, and `attributes` are merged. Name a list by its id or its `key`, which is made from its name: `tx.lists.create(name="Newsletter")` gives `newsletter`. To keep signup from waiting on these calls, run them from your task queue (Celery, RQ) instead.

Bring in existing users up to 1,000 at a time, or upload a CSV file:

```python
result = tx.contacts.batch(
    [{"email": u.email, "first_name": u.first_name, "external_id": str(u.pk)} for u in users],
    consent_source="signup_form",
)
print(result["created"], result["updated"], result["errors"])  # rows left out, by index

with open("users.csv", "rb") as csv:
    started = tx.contacts.imports.create(csv, consent_source="signup_form", list="newsletter")
print(tx.contacts.imports.get(started["id"])["status"])  # queued, running, then succeeded
```

`tx.contacts` also has `list` (filter by `email`, `external_id` or `list`), `get`, `update` and `remove`; `tx.lists` has `list`, `get`, `update`, `remove`, `list_contacts` and `remove_contact`. See https://docs.groundmail.dev/contacts?utm_source=github&utm_medium=readme&utm_campaign=groundmail-sdks

## Send a broadcast

Put your contacts on a list, write one email to it, check it, then send it now or later:

```python
from datetime import datetime, timezone

tx.lists.create(name="Newsletter")  # key: newsletter
tx.contacts.create(email="ada@example.com", consent_source="signup_form", first_name="Ada")
tx.lists.add_contacts("newsletter", emails=["ada@example.com"])

draft = tx.broadcasts.create(
    name="December update",
    lists=["newsletter"],
    from_="Acme <news@mail.acme.dev>",  # sent as `from`
    subject="What's new in December, {{contact.first_name}}",
    html='<p>Hi {{contact.first_name}}, here is what shipped.</p><p><a href="{{unsubscribe_url}}">Unsubscribe</a></p>',
)

print(tx.broadcasts.audience(draft["id"]))  # who it would reach now; sends nothing
tx.broadcasts.test(draft["id"], "you@acme.dev")  # up to 5 addresses, subject starts with [Test]

sent = tx.broadcasts.send(draft["id"])  # or scheduled_at=datetime(2026, 12, 20, 9, tzinfo=timezone.utc)
print(sent["status"])  # sending, scheduled or awaiting_approval
```

Only `name` is needed to save a draft; the rest is checked when you send it. `scheduled_at` can be up to 30 days ahead, as a `datetime` (one without a timezone is read as UTC) or an ISO 8601 string. A broadcast that would reach more than 5,000 people a day waits for a review (`awaiting_approval`) before it sends. `update` changes a draft and raises `GroundmailError` with status 409 once it has been sent or scheduled.

`tx.broadcasts` also has `list`, `get`, `remove`, `preview` (rendered for one contact, sends nothing), `pause`, `resume` (one paused for complaints can't be resumed), `cancel` and `recipients` (filter by `status`). See https://docs.groundmail.dev/broadcasts?utm_source=github&utm_medium=readme&utm_campaign=groundmail-sdks

## Azure managed identity (no API key)

On Azure, pass a token provider instead of a key. The client caches the token until shortly before it expires:

```python
from azure.identity import DefaultAzureCredential
from groundmail import Groundmail

credential = DefaultAzureCredential()
client = Groundmail(token_provider=lambda: credential.get_token("https://api.groundmail.dev/.default"))
```

Add the Groundmail app to your Entra tenant once (`az ad sp create --id 0146ad5c-4051-4703-aece-e4edf9805d8e`) and register the identity in the dashboard first: https://docs.groundmail.dev/authentication/azure-managed-identity?utm_source=github&utm_medium=readme&utm_campaign=groundmail-sdks

## Django

```bash
pip install 'groundmail[django]'
```

```python
EMAIL_BACKEND = "groundmail.django.EmailBackend"
# GROUNDMAIL_API_KEY in the environment
```

Docs: https://docs.groundmail.dev/sdks/python?utm_source=github&utm_medium=readme&utm_campaign=groundmail-sdks
