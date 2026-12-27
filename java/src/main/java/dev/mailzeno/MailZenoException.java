package dev.mailzeno;

/** Typed error raised for non-2xx MailZeno API responses. */
public class MailZenoException extends RuntimeException {
    private final int statusCode;
    private final String code;
    private final String requestId;

    public MailZenoException(String message, int statusCode, String code, String requestId) {
        super(message);
        this.statusCode = statusCode;
        this.code = code;
        this.requestId = requestId;
    }

    public MailZenoException(String message, Throwable cause) {
        super(message, cause);
        this.statusCode = 0;
        this.code = null;
        this.requestId = null;
    }

    /** HTTP status code, or 0 for network/transport failures. */
    public int statusCode() { return statusCode; }

    /** Machine-readable error code from the API, may be null. */
    public String code() { return code; }

    /** Value of the x-request-id response header, may be null. */
    public String requestId() { return requestId; }
}
