"""Tests for the MailZeno Python SDK. All HTTP is mocked; no network calls."""

import base64
import json

import httpx
import pytest

from mailzeno import AsyncMailZeno, MailZeno, MailZenoError

SUCCESS = {
    "success": True,
    "messageId": "msg_01JEXAMPLE",
    "accepted": ["user@example.com"],
    "rejected": [],
    "response": "250 OK",
}

SEND_KWARGS = dict(
    from_="Acme <hello@acme.com>",
    to="user@example.com",
    subject="Welcome",
    html="<p>Hello</p>",
)


def make_client(handler, **overrides):
    overrides.setdefault("retry_delay", 0)
    return MailZeno(
        "mz_test_key", transport=httpx.MockTransport(handler), **overrides
    )


def capture(payloads, status=200, body=None):
    def handler(request):
        payloads.append(
            {
                "url": str(request.url),
                "headers": dict(request.headers),
                "json": json.loads(request.content),
            }
        )
        return httpx.Response(status, json=body if body is not None else SUCCESS)

    return handler


def test_send_success():
    seen = []
    client = make_client(capture(seen))
    result = client.emails.send(**SEND_KWARGS, idempotency_key="key-1")

    assert result.success is True
    assert result.message_id == "msg_01JEXAMPLE"
    assert result.accepted == ["user@example.com"]
    assert seen[0]["url"] == "https://api.mailzeno.dev/v1/emails"
    assert seen[0]["headers"]["authorization"] == "Bearer mz_test_key"
    assert seen[0]["headers"]["idempotency-key"] == "key-1"
    assert seen[0]["json"] == {
        "from": "Acme <hello@acme.com>",
        "to": "user@example.com",
        "subject": "Welcome",
        "html": "<p>Hello</p>",
    }


def test_send_template():
    seen = []
    client = make_client(capture(seen))
    client.emails.send(
        from_="Acme <hello@acme.com>",
        to=["user@example.com"],
        subject="Your receipt",
        template_key="receipt",
        variables={"name": "Sam"},
    )
    assert seen[0]["json"]["templateKey"] == "receipt"
    assert seen[0]["json"]["variables"] == {"name": "Sam"}
    assert "html" not in seen[0]["json"]


def test_template_and_html_rejected():
    client = make_client(capture([]))
    with pytest.raises(ValueError):
        client.emails.send(**SEND_KWARGS, template_id="tpl_1")


def test_attachment_bytes_encoded_and_validated():
    seen = []
    client = make_client(capture(seen))
    client.emails.send(
        **SEND_KWARGS,
        attachments=[
            {
                "filename": "invoice.pdf",
                "content": b"%PDF-fake",
                "content_type": "application/pdf",
            }
        ],
    )
    attachment = seen[0]["json"]["attachments"][0]
    assert attachment["content"] == base64.b64encode(b"%PDF-fake").decode()
    assert attachment["contentType"] == "application/pdf"

    too_many = [{"filename": f"f{i}.txt", "content": b"x"} for i in range(6)]
    with pytest.raises(ValueError):
        client.emails.send(**SEND_KWARGS, attachments=too_many)

    with pytest.raises(ValueError):
        client.emails.send(
            **SEND_KWARGS,
            attachments=[{"filename": "bad.bin", "content": "not!base64"}],
        )

    oversized = b"x" * (3 * 1024 * 1024 + 1)
    with pytest.raises(ValueError, match="3 MB total limit"):
        client.emails.send(
            **SEND_KWARGS,
            attachments=[{"filename": "big.bin", "content": oversized}],
        )

    # The limit is on the combined size: two 2 MB files exceed it together.
    two_mb = b"x" * (2 * 1024 * 1024)
    with pytest.raises(ValueError, match="3 MB total limit"):
        client.emails.send(
            **SEND_KWARGS,
            attachments=[
                {"filename": "a.bin", "content": two_mb},
                {"filename": "b.bin", "content": two_mb},
            ],
        )

    # Attachments within the combined limit are accepted.
    one_mb = b"x" * (1024 * 1024)
    client.emails.send(
        **SEND_KWARGS,
        attachments=[
            {"filename": "a.bin", "content": one_mb},
            {"filename": "b.bin", "content": one_mb},
        ],
    )
    assert len(seen[-1]["json"]["attachments"]) == 2


def test_tracking_false_payload():
    seen = []
    client = make_client(capture(seen))
    client.emails.send(**SEND_KWARGS, tracking=False)
    assert seen[0]["json"]["tracking"] is False

    client.emails.send(**SEND_KWARGS, tracking={"opens": True, "clicks": False})
    assert seen[1]["json"]["tracking"] == {"opens": True, "clicks": False}


def test_retry_on_5xx_then_success():
    attempts = []

    def handler(request):
        attempts.append(1)
        if len(attempts) < 3:
            return httpx.Response(503, json={"error": "Unavailable"})
        return httpx.Response(200, json=SUCCESS)

    client = make_client(handler)
    result = client.emails.send(**SEND_KWARGS)
    assert result.success is True
    assert len(attempts) == 3


def test_retry_on_429_respects_retry_after():
    attempts = []

    def handler(request):
        attempts.append(1)
        if len(attempts) == 1:
            return httpx.Response(
                429, json={"error": "Slow down"}, headers={"Retry-After": "0"}
            )
        return httpx.Response(200, json=SUCCESS)

    client = make_client(handler)
    assert client.emails.send(**SEND_KWARGS).success is True
    assert len(attempts) == 2


def test_no_retry_on_4xx_and_error_parsing():
    attempts = []

    def handler(request):
        attempts.append(1)
        return httpx.Response(
            401,
            json={"error": "Invalid API key", "code": "unauthorized"},
            headers={"x-request-id": "req_123"},
        )

    client = make_client(handler)
    with pytest.raises(MailZenoError) as excinfo:
        client.emails.send(**SEND_KWARGS)
    assert len(attempts) == 1
    error = excinfo.value
    assert error.message == "Invalid API key"
    assert error.status == 401
    assert error.code == "unauthorized"
    assert error.request_id == "req_123"


def test_network_error_retried_then_raises():
    attempts = []

    def handler(request):
        attempts.append(1)
        raise httpx.ConnectError("boom", request=request)

    client = make_client(handler)
    with pytest.raises(MailZenoError):
        client.emails.send(**SEND_KWARGS)
    assert len(attempts) == 3  # initial attempt + 2 retries


def test_api_key_required():
    with pytest.raises(MailZenoError):
        MailZeno("")


async def test_async_send():
    seen = []
    client = AsyncMailZeno(
        "mz_test_key",
        transport=httpx.MockTransport(capture(seen)),
        retry_delay=0,
    )
    result = await client.emails.send(**SEND_KWARGS)
    assert result.message_id == "msg_01JEXAMPLE"
    await client.close()
