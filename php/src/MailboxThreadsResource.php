<?php

declare(strict_types=1);

namespace Groundmail;

/** A mailbox's conversations. Takes the mailbox's `mbx_` id, address or `external_id`. */
final class MailboxThreadsResource
{
    public function __construct(private readonly HttpClient $http)
    {
    }

    /**
     * Threads, newest activity first, as a page with `data` and `next_cursor`. Held and
     * archived threads only when asked for.
     *
     * @return array<string, mixed>
     */
    public function list(
        string $mailbox,
        ?string $label = null,
        ?string $participant = null,
        ?bool $unread = null,
        ?bool $archived = null,
        string|\DateTimeInterface|null $since = null,
        ?bool $includeHeld = null,
        ?int $limit = null,
        ?string $cursor = null,
    ): array {
        return $this->http->request('GET', MailboxRequests::path($mailbox, 'threads').$this->http->query([
            'label' => $label,
            'participant' => $participant,
            'unread' => $unread,
            'archived' => $archived,
            'since' => MailboxRequests::isoTime($since),
            'include_held' => $includeHeld,
            'limit' => $limit,
            'cursor' => $cursor,
        ]));
    }

    /**
     * One thread with its messages, oldest first.
     *
     * @return array<string, mixed>
     */
    public function get(string $mailbox, string $threadId, ?bool $includeHeld = null): array
    {
        $path = MailboxRequests::path($mailbox, 'threads', $threadId).$this->http->query(['include_held' => $includeHeld]);

        return MailboxRequests::unwrap($this->http->request('GET', $path), 'thread');
    }

    /**
     * Replace its labels, or mark it read or archived. Returns the thread.
     *
     * @param list<string>|null $labels
     *
     * @return array<string, mixed>
     */
    public function update(string $mailbox, string $threadId, ?array $labels = null, ?bool $read = null, ?bool $archived = null): array
    {
        $body = MailboxRequests::withoutNulls(['labels' => $labels, 'read' => $read, 'archived' => $archived]);

        return MailboxRequests::unwrap($this->http->request('PATCH', MailboxRequests::path($mailbox, 'threads', $threadId), $body), 'thread');
    }
}
