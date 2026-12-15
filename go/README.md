# Groundmail Go SDK

Official Go client for the [Groundmail](https://groundmail.dev?utm_source=github&utm_medium=readme&utm_campaign=groundmail-sdks) API.

```bash
go get github.com/Groundmail/groundmail-sdks/go@v0.11.0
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

Docs: https://docs.groundmail.dev/sdks/go?utm_source=github&utm_medium=readme&utm_campaign=groundmail-sdks
