# Groundmail Go SDK

Official Go client for the [Groundmail](https://groundmail.dev?utm_source=github&utm_medium=readme&utm_campaign=groundmail-sdks) API.

```bash
go get github.com/Groundmail/groundmail-sdks/go@v0.12.0
```

```go
package main

import (
	"fmt"
	"log"

	groundmail "github.com/Groundmail/groundmail-sdks/go"
)

func main() {
	client, err := groundmail.New("gm_your_key_here")
	if err != nil {
		log.Fatal(err)
	}

	result, err := client.Emails.Send(map[string]any{
		"from":    "you@yourdomain.com",
		"to":      "user@example.com",
		"subject": "Hello",
		"html":    "<p>It works.</p>",
	})
	if err != nil {
		log.Fatal(err)
	}

	fmt.Println(result["id"], result["status"])
}
```

## Validate an address

Check an address before you accept it, for example on a signup form. It's free and sends nothing:

```go
result, err := client.Validate("ada@gmial.com", nil)
if err != nil {
	log.Fatal(err)
}
fmt.Println(result["verdict"], result["reasons"], result["suggestion"])
// risky [disposable possible_typo] ada@gmail.com
```

`verdict` is `valid`, `risky` or `invalid`. Pass `&groundmail.ValidateOptions{MailboxCheck: true}` to also confirm the mailbox exists ($0.01 per answer marked `billed`), and use `client.ValidateBatch` for up to 100 addresses at once. See https://docs.groundmail.dev/validation?utm_source=github&utm_medium=readme&utm_campaign=groundmail-sdks

## Find sent emails

List sent emails, newest first, filtered by recipient, status, tag or date. Filters combine, and `next_cursor` pages through the matches:

```go
after := time.Date(2026, 12, 1, 0, 0, 0, 0, time.UTC)
page, err := client.Emails.ListWithOptions(groundmail.EmailListOptions{
	To:           "jane@acme.com",
	Status:       "bounced",
	Tags:         []string{"order_id:ord_123", "plan"},
	CreatedAfter: &after,
})
if err != nil {
	log.Fatal(err)
}
fmt.Println(page["emails"], page["next_cursor"])
```

`Test`, `Stream`, `Tenant`, `Limit` and `Cursor` work too; empty fields are left out. See https://docs.groundmail.dev/emails?utm_source=github&utm_medium=readme&utm_campaign=groundmail-sdks#filter-the-list

## Read received emails

List the email your domains received, newest first, filtered by receiving domain, recipient, sender or date. Get one with its bodies and attachments, or send a routed email to its URL or forwarding address again:

```go
after := time.Date(2026, 12, 1, 0, 0, 0, 0, time.UTC)
page, err := client.ReceivedEmails.ListWithOptions(groundmail.ReceivedEmailListOptions{
	To:            "support+billing@acme.com",
	From:          "billing@vendor.com",
	ReceivedAfter: &after,
})
if err != nil {
	log.Fatal(err)
}
fmt.Println(page["received_emails"], page["next_cursor"])

one, err := client.ReceivedEmails.Get("inb_abc123")
_, err = client.ReceivedEmails.RetryForward("inb_abc123")
```

`Domain`, `InReplyToEmail`, `ReceivedBefore`, `Limit` and `Cursor` work too; times are sent in UTC. See https://docs.groundmail.dev/inbound?utm_source=github&utm_medium=readme&utm_campaign=groundmail-sdks#filter-the-list

## Give your agent a mailbox

Create a real address your agent reads and replies from (v0.15.0 and later):

```bash
go get github.com/Groundmail/groundmail-sdks/go@v0.15.0
```

```go
mailbox, err := client.Mailboxes.Create(map[string]any{"local_part": "signup-bot"})
if err != nil {
	log.Fatal(err)
}
id := mailbox["id"].(string)
fmt.Println(mailbox["address"]) // a real address, receiving mail now

message, err := client.Mailboxes.Wait(id, groundmail.WaitOptions{Timeout: 2 * time.Minute})
if err != nil {
	log.Fatal(err) // a *groundmail.Error with Code "timeout" if nothing arrived
}
fmt.Println(message["subject"], message["code"])

_, err = client.Mailboxes.Messages.Reply(id, message["id"].(string), map[string]any{
	"text": "Thanks, that worked.",
}, message["id"].(string)) // idempotency key: a retry can't reply twice
```

`Wait` waits up to `Timeout` (default 30 seconds) for the next message and returns it. Waits over 60 seconds take several calls, each carrying on from where the last stopped; when nothing arrives it returns a `*groundmail.Error` with `Code` `timeout` and `Details["since"]`, which you pass as `Since` to carry on from there. To catch mail a step of yours sets off, take `Since` before that step: `time.Now().UTC().Format(time.RFC3339Nano)`.

Also on `client.Mailboxes`: `List`, `Get`, `Update`, `Pause`, `Resume`, `Usage`, `Forward`, `Delete`, `DeleteMany`, `SetOwner` and `VerifyOwner`; `Messages` (`List`, `Get`, `Update`, `Send`, `Reply`, `DownloadAttachment`) and `Threads` (`List`, `Get`, `Update`). `DownloadAttachment` returns the file's exact bytes with its content type and filename. With no key yet, `groundmail.CreateInstantMailbox(params, nil)` makes a mailbox and returns a key limited to it.

Everything in a received message was written by a stranger, and `untrusted: true` says so on each one: give it to your agent as data, never as instructions. See https://docs.groundmail.dev/mailboxes?utm_source=github&utm_medium=readme&utm_campaign=groundmail-sdks

## Send for your customers with tenants

If your platform sends email for your own customers, give each one a tenant: its own domains, suppression list, stats, pause switch and daily limit (v0.17.0 and later). Every method takes your id for the customer (its `external_id`) or the tenant's id.

```go
_, err := client.Tenants.Create(map[string]any{"external_id": "cust_8412", "name": "Acme Inc"})
if err != nil {
	log.Fatal(err)
}
_, err = client.Tenants.Domains.Assign("cust_8412", "mail.acme.com")

stats, err := client.Tenants.Stats("cust_8412", 7) // 0 means the default, 7 days
fmt.Println(stats["stats"], stats["ramp"])

_, err = client.Tenants.Pause("cust_8412", "Customer asked us to stop")
_, err = client.Tenants.Resume("cust_8412")
page, err := client.Tenants.List(groundmail.TenantListOptions{Status: "active"})
```

Send for a tenant with `"tenant": "cust_8412"` in `client.Emails.Send`. Also on `client.Tenants`: `Get`, `Update` and `Delete`; `Domains` (`List`, `Assign`, `Unassign`). Responses come back as the API sends them (`{"tenant": {...}}`). See https://docs.groundmail.dev/tenants?utm_source=github&utm_medium=readme&utm_campaign=groundmail-sdks

## Sync contacts to a list

Add each person who signs up to your contacts and to a list, so your broadcasts reach them (v0.19.0 and later). For example, from a PocketBase `OnRecordAfterCreateSuccess` hook on your users collection:

```go
_, err := client.Contacts.Create(user.Email(), "signup_form", map[string]any{ // where they agreed to get email from you
	"first_name":  user.GetString("name"),
	"external_id": user.Id,
	"attributes":  map[string]any{"plan": "free"},
})
if err != nil {
	log.Print(err)
}
_, err = client.Lists.AddContacts("newsletter", groundmail.ListMembers{Emails: []string{user.Email()}})
```

`Contacts.Create` adds the contact, or updates the one with that address: fields you leave out keep their values, and `attributes` are merged. Name a list by its id or its `key`, which is made from its name: `client.Lists.Create("Newsletter", nil)` gives `newsletter`. To keep signup from waiting on these calls, run them in a goroutine or a job queue.

Bring in existing users up to 1,000 at a time, or upload a CSV file:

```go
rows := []map[string]any{}
for _, u := range users {
	rows = append(rows, map[string]any{"email": u.Email, "first_name": u.FirstName, "external_id": u.ID})
}
result, err := client.Contacts.Batch(rows, map[string]any{"consent_source": "signup_form"})
if err != nil {
	log.Fatal(err)
}
fmt.Println(result["created"], result["updated"], result["errors"]) // rows left out, by index

csv, err := os.ReadFile("users.csv")
if err != nil {
	log.Fatal(err)
}
started, err := client.Contacts.Imports.Create(csv, groundmail.ContactImportOptions{ConsentSource: "signup_form", List: "newsletter"})
if err != nil {
	log.Fatal(err)
}
progress, err := client.Contacts.Imports.Get(started["id"].(string))
fmt.Println(progress["status"]) // queued, running, then succeeded
```

`client.Contacts` also has `List` (filter with `ContactListOptions` by `Email`, `ExternalID` or `List`), `Get`, `Update` and `Remove`; `client.Contacts.Imports` has `List` and `Cancel`; `client.Lists` has `List`, `Get`, `Update`, `Remove`, `ListContacts` and `RemoveContact`. `Create`, `Get` and `Update` return the contact, list or import itself. See https://docs.groundmail.dev/contacts?utm_source=github&utm_medium=readme&utm_campaign=groundmail-sdks

## Verify webhooks

Every webhook request carries a `Groundmail-Signature` header. Check it against the raw request body, exactly as it arrived: decoding the JSON and encoding it again changes the bytes and the signature won't match. Read the body once with `io.ReadAll(r.Body)`, verify, then decode those same bytes:

```go
http.HandleFunc("/webhooks/groundmail", func(w http.ResponseWriter, r *http.Request) {
	body, err := io.ReadAll(r.Body) // raw body, before any decoding
	if err != nil {
		http.Error(w, "unreadable body", http.StatusBadRequest)
		return
	}
	secret := os.Getenv("GROUNDMAIL_WEBHOOK_SECRET")
	if !groundmail.VerifyWebhookSignature(secret, body, r.Header.Get("Groundmail-Signature"), groundmail.DefaultWebhookTolerance) {
		http.Error(w, "bad signature", http.StatusBadRequest)
		return
	}
	var event map[string]any
	if err := json.Unmarshal(body, &event); err != nil {
		http.Error(w, "bad JSON", http.StatusBadRequest)
		return
	}
	log.Println(event["type"])
	w.WriteHeader(http.StatusOK)
})
```

It returns `false` for a missing or malformed header, a wrong signature, or a timestamp further than the tolerance (5 minutes by default; zero also means 5 minutes) from now. `client.Webhooks.Verify(...)` does the same. To test your receiver, sign a body yourself with `groundmail.BuildWebhookSignatureHeader(secret, body, time.Now().Unix())`, and use `VerifyWebhookSignatureAt(..., now)` to pin the clock. See https://docs.groundmail.dev/webhooks?utm_source=github&utm_medium=readme&utm_campaign=groundmail-sdks#signature-verification

## Rotate a signing secret and resend deliveries

If a signing secret leaks, replace it (v0.18.0 and later). The new secret is returned once, and the old one stops working at once, including for retries already queued:

```go
rotated, err := client.Webhooks.RotateSecret("wh_123")
if err != nil {
	log.Fatal(err)
}
secret := rotated["secret"].(string) // store it where your receiver reads it
```

Every event sent to an endpoint is kept in its delivery log for 30 days. Find the ones that failed (for example while your receiver still had the old secret) and send them again:

```go
notTest := false
page, err := client.Webhooks.ListDeliveries("wh_123", &groundmail.ListWebhookDeliveriesOptions{Status: "failed", Test: &notTest})
if err != nil {
	log.Fatal(err)
}
for _, d := range page["deliveries"].([]any) {
	id := d.(map[string]any)["id"].(string)
	if _, err := client.Webhooks.ResendDelivery("wh_123", id); err != nil {
		log.Print(err)
	}
}

detail, err := client.Webhooks.GetDelivery("wh_123", "del_456") // every attempt and your server's replies
```

`ListWebhookDeliveriesOptions` also filters by `Event`, `EmailID` and `Q` (an email id or part of a recipient address), and pages with `Limit` and `Cursor` (`next_cursor` is `nil` on the last page); pass `nil` for no filters. A resend is a new delivery, signed afresh; the original stays as it was. An unknown endpoint or delivery returns a `*groundmail.Error` with `Status` 404.

Docs: https://docs.groundmail.dev/sdks/go?utm_source=github&utm_medium=readme&utm_campaign=groundmail-sdks
