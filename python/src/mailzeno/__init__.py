"""Official Python SDK for the MailZeno email API."""

from .client import AsyncMailZeno, MailZeno, __version__
from .errors import MailZenoError
from .types import Attachment, SendEmailResponse, TrackingOptions

__all__ = [
    "AsyncMailZeno",
    "Attachment",
    "MailZeno",
    "MailZenoError",
    "SendEmailResponse",
    "TrackingOptions",
    "__version__",
]
