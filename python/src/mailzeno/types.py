"""Public types for the MailZeno Python SDK."""

from __future__ import annotations

from dataclasses import dataclass, field
from typing import Any, Dict, List, Optional, TypedDict, Union


class Attachment(TypedDict, total=False):
    """An email attachment.

    ``content`` is base64-encoded file content, or raw ``bytes`` which the
    SDK encodes for you.
    """

    filename: str
    content: Union[str, bytes]
    content_type: str


class TrackingOptions(TypedDict, total=False):
    """Per-message tracking switches. Pass ``tracking=False`` to disable both."""

    opens: bool
    clicks: bool


@dataclass
class SendEmailResponse:
    """Result of a successful ``emails.send`` call."""

    success: bool = True
    message_id: Optional[str] = None
    accepted: List[str] = field(default_factory=list)
    rejected: List[str] = field(default_factory=list)
    response: Optional[str] = None
    error: Optional[str] = None
    raw: Dict[str, Any] = field(default_factory=dict)

    @classmethod
    def from_dict(cls, data: Dict[str, Any]) -> "SendEmailResponse":
        return cls(
            success=bool(data.get("success", True)),
            message_id=data.get("messageId"),
            accepted=list(data.get("accepted") or []),
            rejected=list(data.get("rejected") or []),
            response=data.get("response"),
            error=data.get("error"),
            raw=data,
        )
