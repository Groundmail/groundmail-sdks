<?php

declare(strict_types=1);

namespace Groundmail;

/** A mailbox's messages. Takes the mailbox's `mbx_` id, address or `external_id`. */
final class MailboxMessagesResource
{
    public function __construct(private readonly HttpClient $http)
    {
    }

    /**
     * Messages without their bodies, newest first, as a page with `data` and
     * `next_cursor`. `$q` searches the subject, sender and visible text.
     *
     * @return array<string, mixed>
     */
    public function list(
        string $mailbox,
        ?string $q = null,
        ?string $from = null,
        ?string $thread = null,
        ?string $label = null,
        ?bool $unread = null,
        string|\DateTimeInterface|null $since = null,
        ?bool $includeHeld = null,
        ?int $limit = null,
        ?string $cursor = null,
    ): array {
        return $this->http->request('GET', MailboxRequests::path($mailbox, 'messages').$this->http->query([
            'q' => $q,
            'from' => $from,
            'thread' => $thread,
            'label' => $label,
            'unread' => $unread,
            'since' => MailboxRequests::isoTime($since),
            'include_held' => $includeHeld,
            'limit' => $limit,
            'cursor' => $cursor,
        ]));
    }

    /**
     * One message with its bodies, code, links, attachments and sender checks.
     *
     * @return array<string, mixed>
     */
    public function get(string $mailbox, string $messageId): array
    {
        return MailboxRequests::unwrap($this->http->request('GET', MailboxRequests::path($mailbox, 'messages', $messageId)), 'message');
    }

    /**
     * Replace its labels, or mark it read or unread. Returns the message.
     *
     * @param list<string>|null $labels
     *
     * @return array<string, mixed>
     */
    public function update(string $mailbox, string $messageId, ?array $labels = null, ?bool $read = null): array
    {
        $body = MailboxRequests::withoutNulls(['labels' => $labels, 'read' => $read]);

        return MailboxRequests::unwrap($this->http->request('PATCH', MailboxRequests::path($mailbox, 'messages', $messageId), $body), 'message');
    }

    /**
     * Email someone first, from a mailbox on your own domain (hosted addresses can only
     * reply). `$params` takes `to`, `subject`, `cc`, `text`, `html`, `markdown` and
     * `attachments`. First contact goes through the cold-outreach check, counts toward the
     * new-recipient limits and carries one-click unsubscribe. With `$idempotencyKey`, a
     * retry with the same key doesn't send twice.
     *
     * @param array<string, mixed> $params
     *
     * @return array<string, mixed>
     */
    public function send(string $mailbox, array $params, ?string $idempotencyKey = null): array
    {
        [$body, $headers] = MailboxRequests::bodyAndIdempotencyHeaders($params, $idempotencyKey);

        return $this->http->request('POST', MailboxRequests::path($mailbox, 'messages'), $body, $headers);
    }

    /**
     * Reply in the thread, to the message's `Reply-To` or else its `From`. `$params`
     * takes `text`, `html`, `markdown`, `reply_all` and `attachments`; threading headers
     * and the `Re:` subject are built for you. A sender who failed DMARC can't be replied
     * to. With `$idempotencyKey`, a retry with the same key doesn't send twice.
     *
     * @param array<string, mixed> $params
     *
     * @return array<string, mixed>
     */
    public function reply(string $mailbox, string $messageId, array $params, ?string $idempotencyKey = null): array
    {
        [$body, $headers] = MailboxRequests::bodyAndIdempotencyHeaders($params, $idempotencyKey);

        return $this->http->request('POST', MailboxRequests::path($mailbox, 'messages', $messageId, 'reply'), $body, $headers);
    }

    /** An attachment's exact bytes. They came from a stranger: never run or render them. */
    public function downloadAttachment(string $mailbox, string $messageId, string $attachmentId): MailboxAttachmentDownload
    {
        $response = $this->http->requestBytes('GET', MailboxRequests::path($mailbox, 'messages', $messageId, 'attachments', $attachmentId));

        return new MailboxAttachmentDownload(
            $response->content,
            $response->contentType ?? MailboxRequests::DEFAULT_CONTENT_TYPE,
            $response->filename,
            strlen($response->content),
        );
    }
}
