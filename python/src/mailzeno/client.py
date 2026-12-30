"""MailZeno API client (sync and async)."""

from __future__ import annotations

import asyncio
import base64
import binascii
import random
import time
from typing import Any, Dict, List, Mapping, Optional, Sequence, Union

import httpx

from .errors import MailZenoError
from .types import Attachment, SendEmailResponse, TrackingOptions

__version__ = "0.1.1"

DEFAULT_BASE_URL = "https://api.mailzeno.dev"
MAX_ATTACHMENTS = 5
MAX_ATTACHMENT_TOTAL_BYTES = 3 * 1024 * 1024  # 3 MB total, decoded


def _build_payload(
    *,
    from_: str,
    to: Union[str, Sequence[str]],
    subject: str,
    html: Optional[str],
    text: Optional[str],
    template_id: Optional[str],
    template_key: Optional[str],
    variables: Optional[Mapping[str, Any]],
    attachments: Optional[Sequence[Attachment]],
    tracking: Union[bool, TrackingOptions, None],
    smtp_id: Optional[str],
) -> Dict[str, Any]:
    if not from_:
        raise ValueError("from_ is required")
    if not to:
        raise ValueError("to is required")
    if not subject:
        raise ValueError("subject is required")
    if template_id and template_key:
        raise ValueError("pass only one of template_id and template_key")
    template_mode = bool(template_id or template_key)
    if template_mode and (html is not None or text is not None):
        raise ValueError("html/text cannot be combined with a template")
    if not template_mode and html is None and text is None:
        raise ValueError("one of html, text, template_id or template_key is required")
    if variables is not None and not template_mode:
        raise ValueError("variables can only be used with a template")

    payload: Dict[str, Any] = {
        "from": from_,
        "to": to if isinstance(to, str) else list(to),
        "subject": subject,
    }
    if html is not None:
        payload["html"] = html
    if text is not None:
        payload["text"] = text
    if template_id:
        payload["templateId"] = template_id
    if template_key:
        payload["templateKey"] = template_key
    if variables is not None:
        payload["variables"] = dict(variables)
    if smtp_id:
        payload["smtpId"] = smtp_id
    if attachments:
        payload["attachments"] = _build_attachments(attachments)
    if tracking is not None:
        payload["tracking"] = _build_tracking(tracking)
    return payload


def _build_attachments(attachments: Sequence[Attachment]) -> List[Dict[str, Any]]:
    if len(attachments) > MAX_ATTACHMENTS:
        raise ValueError(f"at most {MAX_ATTACHMENTS} attachments are allowed")
    built: List[Dict[str, Any]] = []
    total_bytes = 0
    for attachment in attachments:
        filename = attachment.get("filename")
        content = attachment.get("content")
        if not filename:
            raise ValueError("each attachment needs a filename")
        if content is None:
            raise ValueError(f"attachment {filename!r} needs content")
        if isinstance(content, (bytes, bytearray)):
            raw = bytes(content)
            encoded = base64.b64encode(raw).decode("ascii")
        else:
            encoded = content
            try:
                raw = base64.b64decode(encoded, validate=True)
            except (binascii.Error, ValueError):
                raise ValueError(
                    f"attachment {filename!r} content is not valid base64"
                ) from None
        total_bytes += len(raw)
        if total_bytes > MAX_ATTACHMENT_TOTAL_BYTES:
            raise ValueError("attachments exceed the 3 MB total limit")
        item: Dict[str, Any] = {"filename": filename, "content": encoded}
        content_type = attachment.get("content_type")
        if content_type:
            item["contentType"] = content_type
        built.append(item)
    return built


def _build_tracking(tracking: Union[bool, TrackingOptions]) -> Any:
    if tracking is False:
        return False
    if tracking is True:
        return {"opens": True, "clicks": True}
    unknown = set(tracking) - {"opens", "clicks"}
    if unknown:
        raise ValueError(f"unknown tracking options: {sorted(unknown)}")
    return {key: bool(value) for key, value in tracking.items()}


class _BaseClient:
    def __init__(
        self,
        api_key: str,
        *,
        base_url: str = DEFAULT_BASE_URL,
        timeout: float = 10.0,
        max_retries: int = 2,
        retry_delay: float = 0.5,
    ) -> None:
        if not api_key:
            raise MailZenoError("MailZeno API key is required")
        self._api_key = api_key
        self._base_url = base_url.rstrip("/")
        self._timeout = timeout
        self._max_retries = max(0, max_retries)
        self._retry_delay = retry_delay

    def _headers(self, idempotency_key: Optional[str]) -> Dict[str, str]:
        headers = {
            "Authorization": f"Bearer {self._api_key}",
            "Content-Type": "application/json",
            "User-Agent": f"mailzeno-python/{__version__}",
        }
        if idempotency_key:
            headers["Idempotency-Key"] = idempotency_key
        return headers

    def _retry_wait(self, response: Optional[httpx.Response], attempt: int) -> float:
        if response is not None:
            retry_after = response.headers.get("retry-after")
            if retry_after:
                try:
                    return min(float(retry_after), 30.0)
                except ValueError:
                    pass
        return self._retry_delay * (attempt + 1) + random.uniform(0, 0.2)

    @staticmethod
    def _should_retry(response: httpx.Response) -> bool:
        return response.status_code >= 500 or response.status_code == 429

    @staticmethod
    def _parse_response(response: httpx.Response) -> Dict[str, Any]:
        try:
            data = response.json()
        except ValueError:
            data = None
        if not isinstance(data, dict):
            data = {}
        if response.is_success:
            return data
        raise MailZenoError(
            data.get("error") or "MailZeno API request failed",
            status=response.status_code,
            code=data.get("code"),
            request_id=response.headers.get("x-request-id"),
        )


class _SyncEmails:
    def __init__(self, client: "MailZeno") -> None:
        self._client = client

    def send(
        self,
        *,
        from_: str,
        to: Union[str, Sequence[str]],
        subject: str,
        html: Optional[str] = None,
        text: Optional[str] = None,
        template_id: Optional[str] = None,
        template_key: Optional[str] = None,
        variables: Optional[Mapping[str, Any]] = None,
        attachments: Optional[Sequence[Attachment]] = None,
        tracking: Union[bool, TrackingOptions, None] = None,
        smtp_id: Optional[str] = None,
        idempotency_key: Optional[str] = None,
    ) -> SendEmailResponse:
        payload = _build_payload(
            from_=from_, to=to, subject=subject, html=html, text=text,
            template_id=template_id, template_key=template_key,
            variables=variables, attachments=attachments,
            tracking=tracking, smtp_id=smtp_id,
        )
        return self._client._request(payload, idempotency_key)


class MailZeno(_BaseClient):
    """Synchronous MailZeno client.

    Example:
        >>> client = MailZeno(api_key="mz_live_...")
        >>> result = client.emails.send(
        ...     from_="Acme <hello@acme.com>",
        ...     to="user@example.com",
        ...     subject="Welcome",
        ...     html="<p>Hello</p>",
        ... )
    """

    def __init__(
        self,
        api_key: str,
        *,
        base_url: str = DEFAULT_BASE_URL,
        timeout: float = 10.0,
        max_retries: int = 2,
        retry_delay: float = 0.5,
        transport: Optional[httpx.BaseTransport] = None,
    ) -> None:
        super().__init__(
            api_key, base_url=base_url, timeout=timeout,
            max_retries=max_retries, retry_delay=retry_delay,
        )
        self._http = httpx.Client(timeout=timeout, transport=transport)
        self.emails = _SyncEmails(self)

    def _request(
        self, payload: Dict[str, Any], idempotency_key: Optional[str]
    ) -> SendEmailResponse:
        url = f"{self._base_url}/v1/emails"
        last_error: Optional[Exception] = None
        for attempt in range(self._max_retries + 1):
            try:
                response = self._http.post(
                    url, json=payload, headers=self._headers(idempotency_key)
                )
            except httpx.TransportError as exc:
                last_error = exc
                if attempt < self._max_retries:
                    time.sleep(self._retry_wait(None, attempt))
                    continue
                break
            if self._should_retry(response) and attempt < self._max_retries:
                time.sleep(self._retry_wait(response, attempt))
                continue
            return SendEmailResponse.from_dict(self._parse_response(response))
        if isinstance(last_error, httpx.TimeoutException):
            raise MailZenoError("Request timed out", status=408) from last_error
        raise MailZenoError("Network error") from last_error

    def close(self) -> None:
        self._http.close()

    def __enter__(self) -> "MailZeno":
        return self

    def __exit__(self, *exc: Any) -> None:
        self.close()


class _AsyncEmails:
    def __init__(self, client: "AsyncMailZeno") -> None:
        self._client = client

    async def send(
        self,
        *,
        from_: str,
        to: Union[str, Sequence[str]],
        subject: str,
        html: Optional[str] = None,
        text: Optional[str] = None,
        template_id: Optional[str] = None,
        template_key: Optional[str] = None,
        variables: Optional[Mapping[str, Any]] = None,
        attachments: Optional[Sequence[Attachment]] = None,
        tracking: Union[bool, TrackingOptions, None] = None,
        smtp_id: Optional[str] = None,
        idempotency_key: Optional[str] = None,
    ) -> SendEmailResponse:
        payload = _build_payload(
            from_=from_, to=to, subject=subject, html=html, text=text,
            template_id=template_id, template_key=template_key,
            variables=variables, attachments=attachments,
            tracking=tracking, smtp_id=smtp_id,
        )
        return await self._client._request(payload, idempotency_key)


class AsyncMailZeno(_BaseClient):
    """Asynchronous MailZeno client (``asyncio`` / ``httpx.AsyncClient``)."""

    def __init__(
        self,
        api_key: str,
        *,
        base_url: str = DEFAULT_BASE_URL,
        timeout: float = 10.0,
        max_retries: int = 2,
        retry_delay: float = 0.5,
        transport: Optional[httpx.AsyncBaseTransport] = None,
    ) -> None:
        super().__init__(
            api_key, base_url=base_url, timeout=timeout,
            max_retries=max_retries, retry_delay=retry_delay,
        )
        self._http = httpx.AsyncClient(timeout=timeout, transport=transport)
        self.emails = _AsyncEmails(self)

    async def _request(
        self, payload: Dict[str, Any], idempotency_key: Optional[str]
    ) -> SendEmailResponse:
        url = f"{self._base_url}/v1/emails"
        last_error: Optional[Exception] = None
        for attempt in range(self._max_retries + 1):
            try:
                response = await self._http.post(
                    url, json=payload, headers=self._headers(idempotency_key)
                )
            except httpx.TransportError as exc:
                last_error = exc
                if attempt < self._max_retries:
                    await asyncio.sleep(self._retry_wait(None, attempt))
                    continue
                break
            if self._should_retry(response) and attempt < self._max_retries:
                await asyncio.sleep(self._retry_wait(response, attempt))
                continue
            return SendEmailResponse.from_dict(self._parse_response(response))
        if isinstance(last_error, httpx.TimeoutException):
            raise MailZenoError("Request timed out", status=408) from last_error
        raise MailZenoError("Network error") from last_error

    async def close(self) -> None:
        await self._http.aclose()

    async def __aenter__(self) -> "AsyncMailZeno":
        return self

    async def __aexit__(self, *exc: Any) -> None:
        await self.close()
