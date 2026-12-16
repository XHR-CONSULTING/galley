# Security

Galley stands between people and Typesense, holding their keys. This page explains how it protects them, and what it does not do. To report a vulnerability, see [SECURITY.md](../SECURITY.md).

## The model

- Each person's requests go out with their own key: Typesense decides what is allowed.
- The key lives in a cookie encrypted with AES-GCM, `HttpOnly` and `SameSite=Strict`, out of reach of the page's JavaScript.
- The server forwards only the Typesense endpoints it knows ([internal/server/proxy.go](../internal/server/proxy.go)), refuses writes on read-only clusters, and requires the `X-Requested-With: galley` header on every write, which blocks cross-site requests.
- Failed sign-ins are limited to 20 per minute per client address.
- Accepted limits: signing out deletes the cookie, but a copied cookie works until it expires (revoking the key ends it at once). A lost key cannot be reset: revoke it and create a new one.

## The admin key

Each cluster's admin key is the most sensitive secret Galley holds. It is used only to:

- recognise a key at sign-in (`GET /keys`, which only returns the first 4 characters of each key);
- create and revoke keys from the Access page, for someone whose own key allows it;
- read `/stats.json`, `/metrics.json` and `/health` for the statistics.

It is never used for a request made on someone's behalf, never sent to the browser, and never written to the logs. Anyone who signs in with it is "Instance key", with every right: use it once to create the first keys, then keep it in your secrets.

## What Galley does not do

- **No single sign-on.** A key is the only credential. If you need SSO or a second factor, put an authenticating proxy in front of Galley (oauth2-proxy, Cloudflare Access, your ingress's auth…). It adds a lock without changing anything in Galley.
- **No password reset.** A lost key is revoked and replaced.
- **No protection from a compromised admin.** An admin key can do everything on its cluster, through Galley or directly.

The full design is in the [design notes](SPEC.md).
