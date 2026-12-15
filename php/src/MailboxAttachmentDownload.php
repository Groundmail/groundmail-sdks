<?php

declare(strict_types=1);

namespace Groundmail;

/** An attachment's exact bytes, its content type and the sender's filename (null if not given). */
final class MailboxAttachmentDownload
{
    public function __construct(
        public readonly string $content,
        public readonly string $contentType,
        public readonly ?string $filename,
        public readonly int $size,
    ) {
    }
}
