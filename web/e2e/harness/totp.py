"""RFC 6238 TOTP codes (SHA-1, 6 digits, 30 s), standard library only."""

import base64
import hashlib
import hmac
import struct
import time


def totp(secret_b32: str, at: float | None = None, step: int = 30, digits: int = 6) -> str:
    """Return the code for `secret_b32` at time `at` (default: now)."""
    secret = secret_b32.strip().replace(" ", "").upper()
    key = base64.b32decode(secret + "=" * (-len(secret) % 8))
    counter = int((time.time() if at is None else at) // step)
    digest = hmac.new(key, struct.pack(">Q", counter), hashlib.sha1).digest()
    offset = digest[-1] & 0x0F
    code = (struct.unpack(">I", digest[offset : offset + 4])[0] & 0x7FFFFFFF) % (10**digits)
    return str(code).zfill(digits)


def fresh_totp(secret_b32: str, used: set[str] | None = None) -> str:
    """Return a code that was not used yet, waiting for the next window if needed.

    The server rejects a replayed code, so two logins in the same 30 s window
    must not reuse it.
    """
    used = used if used is not None else set()
    while True:
        code = totp(secret_b32)
        remaining = 30 - (time.time() % 30)
        if code not in used and remaining > 3:
            used.add(code)
            return code
        time.sleep(remaining + 0.5)
