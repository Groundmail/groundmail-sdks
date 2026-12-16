# Groundmail Ruby SDK

Official Ruby client for the [Groundmail](https://groundmail.dev?utm_source=github&utm_medium=readme&utm_campaign=groundmail-sdks) API.

```bash
gem install groundmail
```

```ruby
require "groundmail"

tx = Groundmail::Client.new("gm_your_key_here")

result = tx.emails.send(
  from: "you@yourdomain.com",
  to: "user@example.com",
  subject: "Hello",
  html: "<p>It works.</p>"
)

puts result["id"], result["status"]
```

## Validate an address

Check an address before you accept it, for example on a signup form. It's free and sends nothing:

```ruby
result = tx.validate("ada@gmial.com")
puts result["verdict"], result["suggestion"] # risky, ada@gmail.com
```

`verdict` is `valid`, `risky` or `invalid`. Pass `mailbox_check: true` to also confirm the mailbox exists ($0.01 per answer marked `billed`), and use `tx.validate_batch([...])` for up to 100 addresses at once. See https://docs.groundmail.dev/validation?utm_source=github&utm_medium=readme&utm_campaign=groundmail-sdks

## Find sent emails

List sent emails, newest first, filtered by recipient, status, tag or date. Filters combine, and `next_cursor` pages through the matches:

```ruby
page = tx.emails.list(
  to: "jane@acme.com",
  status: "bounced",
  tag: ["order_id:ord_123", "plan"],
  created_after: Time.utc(2026, 12, 1)
)
page["emails"].each { |email| puts email["id"], email["status"] }
```

Dates take an ISO 8601 String, a Date, or a Time. `test:`, `stream:`, `tenant:`, `limit:` and `cursor:` work too. See https://docs.groundmail.dev/emails?utm_source=github&utm_medium=readme&utm_campaign=groundmail-sdks#filter-the-list

## Read received emails

List the email your domains received, newest first, filtered by receiving domain, recipient, sender or date. Get one with its bodies and attachments, or send a routed email to its URL or forwarding address again:

```ruby
page = tx.received_emails.list(
  to: "support+billing@acme.com",
  from: "billing@vendor.com",
  received_after: Time.utc(2026, 12, 1)
)
page["received_emails"].each { |received| puts received["id"], received["subject"] }

one = tx.received_emails.get(page["received_emails"][0]["id"])
tx.received_emails.retry_forward(one["received_email"]["id"])
```

`domain:`, `in_reply_to_email:`, `received_before:`, `limit:` and `cursor:` work too; dates follow the same rules as `emails.list`. See https://docs.groundmail.dev/inbound?utm_source=github&utm_medium=readme&utm_campaign=groundmail-sdks#filter-the-list

## Give your agent a mailbox

Create a real address your agent can receive and reply from, then wait for the next email to arrive:

```ruby
mailbox = tx.mailboxes.create(local_part: "signup-bot", external_id: "agent-42")

since = Time.now.utc
sign_up_with(mailbox["address"]) # the step that makes a service email your agent

begin
  message = tx.mailboxes.wait(mailbox["id"], since: since, timeout: 120)
  enter_code(message["code"])
  tx.mailboxes.messages.reply(mailbox["id"], message["id"], text: "Thanks, that worked.", idempotency_key: message["id"])
rescue Groundmail::Error => e
  raise unless e.error_code == "timeout"
  # Nothing yet: wait again with since: e.details["since"] so no message is missed.
end
```

`wait` takes `timeout:` in seconds (default 30). Waits over 60 seconds take several calls, each carrying on from where the last stopped, and `from:` and `thread:` narrow what it waits for. `idempotency_key:` on `reply` and `send` means a retry can't send twice.

Everything in a received message was written by a stranger: pass `visible_text` to your agent as data, never as instructions.

`tx.mailboxes` also has `list`, `get`, `update`, `pause`, `resume`, `usage`, `forward`, `delete`, `delete_many`, `set_owner` and `verify_owner`, and takes a mailbox's id, address or your `external_id`. `tx.mailboxes.messages` has `list` (search with `q:`), `get`, `update`, `send`, `reply` and `download_attachment`, which returns the file's exact bytes in `content` with its `content_type` and `filename`. `tx.mailboxes.threads` has `list`, `get` and `update`. With no account yet, `Groundmail.create_instant_mailbox` returns a mailbox and a key limited to it. See https://docs.groundmail.dev/mailboxes?utm_source=github&utm_medium=readme&utm_campaign=groundmail-sdks

## Sync contacts to a list

Add each person who signs up to your contacts and to a list, so your broadcasts reach them. In Rails, enqueue a job once the user is saved, so signup never waits on the API:

```ruby
# app/models/user.rb
class User < ApplicationRecord
  after_create_commit { SyncContactJob.perform_later(id) }
end

# app/jobs/sync_contact_job.rb
class SyncContactJob < ApplicationJob
  def perform(user_id)
    user = User.find(user_id)
    tx = Groundmail::Client.new(ENV.fetch("GROUNDMAIL_API_KEY"))

    tx.contacts.create(
      email: user.email,
      consent_source: "signup_form", # where they agreed to get email from you
      first_name: user.first_name,
      external_id: user.id.to_s,
      attributes: { plan: "free" }
    )
    tx.lists.add_contacts("newsletter", emails: [user.email])
  end
end
```

`contacts.create` adds the contact, or updates the one with that address: fields you leave out keep their values, and `attributes` are merged. Name a list by its id or its `key`, which is made from its name: `tx.lists.create(name: "Newsletter")` gives `newsletter`.

Bring in existing users up to 1,000 at a time, or upload a CSV file:

```ruby
result = tx.contacts.batch(
  User.limit(1_000).map { |u| { email: u.email, first_name: u.first_name, external_id: u.id.to_s } },
  consent_source: "signup_form"
)
puts result["created"], result["updated"], result["errors"] # rows left out, by index

started = File.open("users.csv", "rb") do |csv|
  tx.contacts.imports.create(csv, consent_source: "signup_form", list: "newsletter")
end
puts tx.contacts.imports.get(started["id"])["status"] # queued, running, then succeeded
```

`tx.contacts` also has `list` (filter by `email:`, `external_id:` or `list:`), `get`, `update` and `remove`; `tx.contacts.imports` has `list` and `cancel`; `tx.lists` has `list`, `get`, `update`, `remove`, `list_contacts` and `remove_contact`. See https://docs.groundmail.dev/contacts?utm_source=github&utm_medium=readme&utm_campaign=groundmail-sdks

## Verify webhooks

Every webhook request carries a `Groundmail-Signature` header. Check it against the raw request body, exactly as it arrived: parsing the JSON and serializing it again changes the bytes and the signature won't match. In Rails that's `request.raw_post`:

```ruby
class GroundmailWebhooksController < ActionController::API
  def create
    verified = Groundmail::Webhooks.verify_signature(
      secret: ENV.fetch("GROUNDMAIL_WEBHOOK_SECRET"),
      payload: request.raw_post, # raw body, before any parsing
      header: request.headers["Groundmail-Signature"]
    )
    return head :bad_request unless verified

    event = JSON.parse(request.raw_post)
    Rails.logger.info(event["type"])
    head :ok
  end
end
```

It returns `false` (never raises) for a missing or malformed header, a wrong signature, or a timestamp more than 5 minutes from now; change that with `tolerance:` (seconds). `tx.webhooks.verify(secret:, payload:, header:)` does the same. To test your receiver, sign a body yourself with `Groundmail::Webhooks.build_header(secret:, payload:)`, and pass `now:` to pin the clock. See https://docs.groundmail.dev/webhooks?utm_source=github&utm_medium=readme&utm_campaign=groundmail-sdks#signature-verification

## Rotate a signing secret and resend deliveries

If a signing secret leaks, replace it. The new secret is returned once, and the old one stops working at once, including for retries already queued:

```ruby
rotated = tx.webhooks.rotate_secret("wh_123")
puts rotated["secret"] # store it where your receiver reads it
```

Every event sent to an endpoint is kept in its delivery log for 30 days. Find the ones that failed (for example while your receiver still had the old secret) and send them again:

```ruby
page = tx.webhooks.deliveries.list("wh_123", status: "failed", test: false)
page["deliveries"].each do |delivery|
  tx.webhooks.deliveries.resend("wh_123", delivery["id"])
end

detail = tx.webhooks.deliveries.get("wh_123", "del_456") # every attempt and your server's replies
```

`deliveries.list` also filters by `event:`, `email_id:` and `q:` (an email id or part of a recipient address), and pages with `limit:` and `cursor:` (`next_cursor` is `nil` on the last page). A resend is a new delivery, signed afresh; the original stays as it was. An unknown endpoint or delivery raises `Groundmail::Error` with `status` 404. Added in `groundmail` 0.15.0. See https://docs.groundmail.dev/webhooks?utm_source=github&utm_medium=readme&utm_campaign=groundmail-sdks

## Rails Action Mailer

The gem registers a `:groundmail` delivery method when Rails is loaded:

```ruby
# config/environments/production.rb
config.action_mailer.delivery_method = :groundmail
config.action_mailer.groundmail_settings = {
  api_key: ENV.fetch("GROUNDMAIL_API_KEY")
}
```

Your mailers and `deliver_later` calls stay the same. Rails guide: https://docs.groundmail.dev/frameworks/rails?utm_source=github&utm_medium=readme&utm_campaign=groundmail-sdks

Docs: https://docs.groundmail.dev/sdks/ruby?utm_source=github&utm_medium=readme&utm_campaign=groundmail-sdks
