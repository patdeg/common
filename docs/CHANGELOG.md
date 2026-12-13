# Changelog

## v1.30.0

All changes are additive: no existing exported identifier was removed or
changed. Upgrade notes for the `auth` changes are below.

### New packages

- **`sealbox`**: versioned AES-GCM field sealing. Blob layout
  `0x01 || nonce(12) || ciphertext || tag(16)`, caller-supplied AAD (not
  stored) so a blob copied elsewhere fails to open. `DeriveKey` derives
  32-byte subkeys with HKDF-SHA256 (empty salt, caller-chosen info string).
  `HMACHex` indexes secret values. Sentinel errors `ErrFormat`,
  `ErrIntegrity`, `ErrKeySize`. Byte-compatible with Python's
  `cryptography` package.
- **`hashchain`**: append-only SHA-256 linked chains over a canonical JSON
  form identical to Python's
  `json.dumps(obj, sort_keys=True, separators=(",", ":"), ensure_ascii=False)`.
  Floats are refused. `Genesis(prefix, chainID)` takes the application's
  own prefix. Streaming `Verifier` with stable failure reasons.
- **`sse`**: server-sent events writer (`Start`, `Event`, `Ping`), safe for
  concurrent use; compact JSON without HTML escaping; event names with
  line breaks are refused.
- **`staticver`**: serves a fixed set of static files under
  `?v=<sha256 prefix>` URLs, rewrites references inside CSS/manifest files,
  `immutable` caching for the current version and `no-cache` otherwise.

### Additions to existing packages

- **`web.StrictHeaders`** / `StrictHeadersConfig` / `StrictCSP`: a fixed,
  same-origin security header set that handlers cannot weaken; `no-store`
  everywhere except under an optional static prefix. The existing
  `SecurityHeadersMiddleware` is unchanged.
- **`auth`** (unreleased since v1.29.0):
  - `CurrentUser(r)` returns the authenticated email from the now
    HMAC-signed `user_email` cookie.
  - `GoogleLoginHandlerPrivate` (no analytics tracking) and the
    `DISABLE_TRACKING=true` environment switch for `GoogleLoginHandler`.
  - `GoogleProfile`; the callback also sets `user_name` and `user_picture`.
  - The Google userinfo call no longer uses App Engine `urlfetch`; the
    cookie `Secure` flag follows TLS / `X-Forwarded-Proto`.

### Upgrade notes

- **Set `AUTH_COOKIE_SECRET` in production** for any app that uses `auth`.
  Without it a random per-process key is used: every restart logs users
  out, and with several instances a session is only valid on the instance
  that issued it.
- The `user_email` cookie value is now `email|hmac`. Code that reads
  `r.Cookie("user_email")` directly gets that string and is not
  authenticated: call `auth.CurrentUser(r)` instead. Existing sessions are
  invalidated once (users sign in again).
