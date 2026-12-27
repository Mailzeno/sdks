"""Typed errors raised by the MailZeno Python SDK."""

from __future__ import annotations

from typing import Optional


class MailZenoError(Exception):
    """An error returned by, or while calling, the MailZeno API.

    Attributes:
        message: Human-readable error message.
        status: HTTP status code, when the API responded.
        code: Machine-readable error code from the API, when present.
        request_id: Value of the ``x-request-id`` response header, when present.
    """

    def __init__(
        self,
        message: str,
        *,
        status: Optional[int] = None,
        code: Optional[str] = None,
        request_id: Optional[str] = None,
    ) -> None:
        super().__init__(message)
        self.message = message
        self.status = status
        self.code = code
        self.request_id = request_id

    def __repr__(self) -> str:  # pragma: no cover - debugging aid
        return (
            f"MailZenoError({self.message!r}, status={self.status!r}, "
            f"code={self.code!r}, request_id={self.request_id!r})"
        )
