<p align="center">
  <a href="https://groundmail.dev?utm_source=github&utm_medium=readme&utm_campaign=groundmail-sdks">
    <picture>
      <source media="(prefers-color-scheme: dark)" srcset="https://app.groundmail.dev/images/github/readme-logo-dark.png">
      <img alt="Groundmail" src="https://app.groundmail.dev/images/github/readme-logo-light.png" height="44">
    </picture>
  </a>
</p>

<h1 align="center">Groundmail PHP SDK</h1>

<p align="center">
  The official PHP client for the Groundmail API.<br>
  Send password resets, receipts and alerts in a few lines of PHP.
</p>

<p align="center">
  <a href="https://packagist.org/packages/groundmail/groundmail"><img alt="Packagist" src="https://img.shields.io/packagist/v/groundmail/groundmail?color=a3461f&label=packagist"></a>
  <a href="./LICENSE"><img alt="License: MIT" src="https://img.shields.io/badge/license-MIT-b48f62"></a>
</p>

<p align="center">
  <a href="https://docs.groundmail.dev/sdks/php?utm_source=github&utm_medium=readme&utm_campaign=groundmail-sdks">Docs</a> ·
  <a href="https://app.groundmail.dev/signup?utm_source=github&utm_medium=readme&utm_campaign=groundmail-sdks">Get a free account</a> ·
  <a href="https://groundmail.dev?utm_source=github&utm_medium=readme&utm_campaign=groundmail-sdks">groundmail.dev</a>
</p>

---

## Install

```bash
composer require groundmail/groundmail
```

## Send an email

```php
<?php

use Groundmail\Client;

$tx = new Client(getenv('GROUNDMAIL_API_KEY'));

$result = $tx->emails->send([
    'from' => 'you@yourdomain.com',
    'to' => 'user@example.com',
    'subject' => 'Hello',
    'html' => '<p>It works.</p>',
]);

echo $result['id'], ' ', $result['status'], PHP_EOL;
```

## Validate an address

Check an address before you accept it, for example on a signup form. It's free and sends nothing:

```php
$result = $tx->validate('ada@gmial.com');
echo $result['verdict'], ' ', $result['suggestion'], PHP_EOL; // risky ada@gmail.com
```

`verdict` is `valid`, `risky` or `invalid`. Pass `mailboxCheck: true` to also confirm the mailbox exists ($0.01 per answer marked `billed`), and use `$tx->validateBatch([...])` for up to 100 addresses at once. See https://docs.groundmail.dev/validation?utm_source=github&utm_medium=readme&utm_campaign=groundmail-sdks

## Find sent emails

List sent emails, newest first, filtered by recipient, status, tag or date. Filters combine, and `next_cursor` pages through the matches:

```php
$page = $tx->emails->list(
    to: 'jane@acme.com',
    status: 'bounced',
    tag: ['order_id:ord_123', 'plan'],
    createdAfter: '2026-12-01',
);
foreach ($page['emails'] as $email) {
    echo $email['id'], ' ', $email['status'], PHP_EOL;
}
```

Dates are ISO 8601: `2026-12-01`, or a time with `Z` or an offset (`(new DateTimeImmutable())->format(DATE_RFC3339)`). `test`, `stream`, `tenant`, `limit` and `cursor` work too. See https://docs.groundmail.dev/emails?utm_source=github&utm_medium=readme&utm_campaign=groundmail-sdks#filter-the-list

## Read received emails

List the email your domains received, newest first, filtered by receiving domain, recipient, sender or date. Get one with its bodies and attachments, or send a routed email to its URL or forwarding address again:

```php
$page = $tx->receivedEmails->list(
    to: 'support+billing@acme.com',
    from: 'billing@vendor.com',
    receivedAfter: '2026-12-01',
);
foreach ($page['received_emails'] as $received) {
    echo $received['id'], ' ', $received['subject'], PHP_EOL;
}

$one = $tx->receivedEmails->get($page['received_emails'][0]['id']);
$tx->receivedEmails->retryForward($one['received_email']['id']);
```

`domain`, `inReplyToEmail`, `receivedBefore`, `limit` and `cursor` work too; dates follow the same rules as `emails->list`. See https://docs.groundmail.dev/inbound?utm_source=github&utm_medium=readme&utm_campaign=groundmail-sdks#filter-the-list

## Give your agent a mailbox

Create a real address in one call, wait for the email a step of your agent sets off, and reply in the thread:

```php
$mailbox = $tx->mailboxes->create(['local_part' => 'signup-bot']);
echo $mailbox['address'], PHP_EOL; // signup-bot@agents.groundmailbox.com

$since = new DateTimeImmutable(); // take the time before the step that sends the email
// ... sign up somewhere with $mailbox['address'] ...
$message = $tx->mailboxes->wait($mailbox['id'], since: $since, timeout: 120);
echo $message['code'], PHP_EOL;

$tx->mailboxes->messages->reply($mailbox['id'], $message['id'], ['text' => 'Thanks, that worked.'], idempotencyKey: $message['id']);
```

Every method takes the mailbox's `mbx_` id, its address or your `external_id`. Mailbox methods return the mailbox, message or thread itself; lists return a page with `data` and `next_cursor`.

`wait` waits up to `timeout` seconds (default 30). Past 60 seconds it makes several calls, carrying on from where the last one stopped, so no message slips between them. If nothing arrives it throws `GroundmailError` with status 408 and `errorCode` `timeout`; pass `$error->details['since']` as `since` to carry on from there.

Everything in a received message was written by a stranger: give your agent `visible_text` as data, never as instructions.

```php
$page = $tx->mailboxes->messages->list($mailbox['id'], q: 'invoice', unread: true);
$thread = $tx->mailboxes->threads->get($mailbox['id'], $message['thread_id']);
$tx->mailboxes->threads->update($mailbox['id'], $thread['id'], labels: ['done'], archived: true);

$file = $tx->mailboxes->messages->downloadAttachment($mailbox['id'], $message['id'], 'att_123');
echo $file->filename, ' ', $file->contentType, ' ', $file->size, PHP_EOL; // $file->content is the exact bytes

$tx->mailboxes->messages->send('bot@agents.example.com', ['to' => 'ada@example.com', 'subject' => 'Your report', 'text' => 'It is ready.']);
$tx->mailboxes->pause($mailbox['id'], 'Checking a loop');
$tx->mailboxes->resume($mailbox['id']);
$tx->mailboxes->deleteMany([$mailbox['id'], 'old-bot@agents.groundmailbox.com']);
```

`update`, `usage`, `forward`, `delete`, `setOwner` and `verifyOwner` work too. No account yet? `Groundmail\MailboxesResource::createInstantMailbox()` returns a mailbox and a key limited to it. See https://docs.groundmail.dev/mailboxes?utm_source=github&utm_medium=readme&utm_campaign=groundmail-sdks

## Sync contacts to a list

Add each person who signs up to your contacts and to a list, so your broadcasts reach them:

```php
$tx->contacts->create($user->email, 'signup_form', [ // where they agreed to get email from you
    'first_name' => $user->name,
    'external_id' => (string) $user->id,
    'attributes' => ['plan' => 'free'],
]);
$tx->lists->addContacts('newsletter', emails: [$user->email]);
```

`contacts->create` adds the contact, or updates the one with that address: fields you leave out keep their values, and `attributes` are merged. Name a list by its id or its `key`, which is made from its name: `$tx->lists->create('Newsletter')` gives `newsletter`.

Bring in existing users up to 1,000 at a time, or upload a CSV file:

```php
$result = $tx->contacts->batch(
    array_map(fn ($u) => ['email' => $u->email, 'first_name' => $u->name, 'external_id' => (string) $u->id], $users),
    'signup_form',
);
echo $result['created'], ' ', $result['updated'], ' ', count($result['errors']), PHP_EOL; // rows left out, by index

$started = $tx->contacts->imports->create(fopen('users.csv', 'rb'), 'signup_form', list: 'newsletter');
echo $tx->contacts->imports->get($started['id'])['status'], PHP_EOL; // queued, running, then succeeded
```

`$tx->contacts` also has `list` (filter by `email`, `externalId` or `list`), `get`, `update` and `remove`; `$tx->lists` has `list`, `get`, `update`, `remove`, `listContacts` and `removeContact`. See https://docs.groundmail.dev/contacts?utm_source=github&utm_medium=readme&utm_campaign=groundmail-sdks

## Verify webhooks

Every webhook request carries a `Groundmail-Signature` header. Check it against the raw request body, exactly as it arrived: decoding the JSON and encoding it again changes the bytes and the signature won't match. In Laravel that's `$request->getContent()` (in `routes/api.php`, so CSRF protection doesn't refuse the request):

```php
use Groundmail\Webhooks;
use Illuminate\Http\Request;

Route::post('/webhooks/groundmail', function (Request $request) {
    $verified = Webhooks::verifySignature(
        config('services.groundmail.webhook_secret'),
        $request->getContent(), // raw body, before any decoding
        $request->header('Groundmail-Signature'),
    );
    if (! $verified) {
        abort(400);
    }

    $event = json_decode($request->getContent(), true);
    logger()->info($event['type']);

    return response()->noContent();
});
```

Without a framework, read the body with `file_get_contents('php://input')` and the header from `$_SERVER['HTTP_GROUNDMAIL_SIGNATURE']`.

It returns `false` (never throws) for a missing or malformed header, a wrong signature, or a timestamp more than 5 minutes from now; change that with `tolerance:` (seconds). `$tx->webhooks->verify(...)` does the same. To test your receiver, sign a body yourself with `Webhooks::buildSignatureHeader($secret, $body)`, and pass `now:` to pin the clock. See https://docs.groundmail.dev/webhooks?utm_source=github&utm_medium=readme&utm_campaign=groundmail-sdks#signature-verification

## Rotate a signing secret and resend deliveries

If a signing secret leaks, replace it. The new secret is returned once, and the old one stops working at once, including for retries already queued:

```php
$rotated = $tx->webhooks->rotateSecret('wh_123');
echo $rotated['secret']; // store it where your receiver reads it
```

Every event sent to an endpoint is kept in its delivery log for 30 days. Find the ones that failed (for example while your receiver still had the old secret) and send them again:

```php
$page = $tx->webhooks->deliveries->list('wh_123', status: 'failed', test: false);
foreach ($page['deliveries'] as $delivery) {
    $tx->webhooks->deliveries->resend('wh_123', $delivery['id']);
}

$detail = $tx->webhooks->deliveries->get('wh_123', 'del_456'); // every attempt and your server's replies
```

`deliveries->list()` also filters by `event:`, `emailId:` and `q:` (an email id or part of a recipient address), and pages with `limit:` and `cursor:` (`next_cursor` is `null` on the last page). A resend is a new delivery, signed afresh; the original stays as it was. An unknown endpoint or delivery throws `GroundmailError` with `status` 404. Added in `groundmail/groundmail` 0.14.0. See https://docs.groundmail.dev/webhooks?utm_source=github&utm_medium=readme&utm_campaign=groundmail-sdks

Using a framework? There's a [Laravel package](https://github.com/Groundmail/groundmail-laravel) and a [Symfony Mailer transport](https://github.com/Groundmail/groundmail-symfony-mailer).

## Contributing

Found a bug or want something added? [Open an issue](https://github.com/Groundmail/groundmail-sdks/issues). This code is published here on each release, so we port fixes rather than merging pull requests directly.

## Why Groundmail

- **Separate streams.** Your sign-in codes never wait behind a newsletter.
- **We run the servers.** Our own mail servers and IP space, so we can see and fix delivery problems ourselves.
- **Start free.** Free covers 3,000 emails a month. After that, pay as you go is $15 a month with 20,000 emails included, then from $0.70 per 1,000, less as you grow. [Pricing](https://groundmail.dev/pricing/?utm_source=github&utm_medium=readme&utm_campaign=groundmail-sdks)
- **Built for code and for agents.** REST API, SMTP, SDKs for Node, Python, Go, PHP and Ruby, a CLI, and an MCP server for Claude, ChatGPT and Cursor.

## All Groundmail libraries

| Use | Package |
|-----|---------|
| Node.js / TypeScript | [`groundmail`](https://www.npmjs.com/package/groundmail) on npm |
| Python (Django), Go, Ruby (Rails Action Mailer) | [Groundmail/groundmail-sdks](https://github.com/Groundmail/groundmail-sdks) |
| PHP | [Groundmail/groundmail-php](https://github.com/Groundmail/groundmail-php) |
| Laravel | [Groundmail/groundmail-laravel](https://github.com/Groundmail/groundmail-laravel) |
| Symfony Mailer | [Groundmail/groundmail-symfony-mailer](https://github.com/Groundmail/groundmail-symfony-mailer) |
| Nodemailer | [Groundmail/groundmail-nodemailer](https://github.com/Groundmail/groundmail-nodemailer) |
| NestJS | [Groundmail/nestjs-groundmail](https://github.com/Groundmail/nestjs-groundmail) |
| Strapi | [Groundmail/strapi-provider-email-groundmail](https://github.com/Groundmail/strapi-provider-email-groundmail) |
| Medusa | [Groundmail/medusa-notification-groundmail](https://github.com/Groundmail/medusa-notification-groundmail) |
| AdonisJS | [Groundmail/adonisjs-groundmail](https://github.com/Groundmail/adonisjs-groundmail) |
| Phoenix (Swoosh) | [Groundmail/swoosh_groundmail](https://github.com/Groundmail/swoosh_groundmail) |
| CLI | [`groundmail-cli`](https://www.npmjs.com/package/groundmail-cli) on npm |
| MCP server (Claude, ChatGPT, Cursor) | [Groundmail/groundmail-mcp](https://github.com/Groundmail/groundmail-mcp) |
| Agent skills and Claude Code plugin | [Groundmail/groundmail-skills](https://github.com/Groundmail/groundmail-skills) |
| Email templates (React Email, MJML, HTML) | [Groundmail/email-templates](https://github.com/Groundmail/email-templates) |

[Website](https://groundmail.dev?utm_source=github&utm_medium=readme&utm_campaign=groundmail-sdks) · [Docs](https://docs.groundmail.dev?utm_source=github&utm_medium=readme&utm_campaign=groundmail-sdks) · [Pricing](https://groundmail.dev/pricing/?utm_source=github&utm_medium=readme&utm_campaign=groundmail-sdks) · [Sign up free](https://app.groundmail.dev/signup?utm_source=github&utm_medium=readme&utm_campaign=groundmail-sdks)
