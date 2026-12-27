<?php

declare(strict_types=1);

namespace MailZeno;

/**
 * Per-message tracking switches. Pass tracking: false on the request to
 * disable both open and click tracking.
 */
final class TrackingOptions
{
    public function __construct(
        public readonly ?bool $opens = null,
        public readonly ?bool $clicks = null,
    ) {
    }

    /** @return array<string, bool> */
    public function toArray(): array
    {
        $out = [];
        if ($this->opens !== null) {
            $out['opens'] = $this->opens;
        }
        if ($this->clicks !== null) {
            $out['clicks'] = $this->clicks;
        }
        return $out;
    }
}
