# Running in production

- **Put it behind HTTPS.** Galley sets the cookie `Secure` when the request arrives over TLS or with `X-Forwarded-Proto: https`.
- **Keep it on the internal network**, or behind an SSO proxy (Cloudflare Access, oauth2-proxy…). Galley's sign-in is a Typesense key, not a password; a proxy in front adds a second lock without changing anything in Galley.
- **Run a single replica** when statistics are on: two replicas would each record their own copy. Without statistics (`GALLEY_DATA_DIR` empty), any number of replicas works, as sessions live in the cookie.
- **Mount a volume on `/data`** (a PersistentVolumeClaim in Kubernetes) so the statistics and the activity log survive restarts.
- **Store the session secret and admin keys as secrets**, not in the manifest.
- **Collect the logs.** Galley logs JSON on stdout: one `audit` line per write (who, which cluster, method, path, status) and one line per sign-in.
- **Health check:** `GET /api/session` answers 200 without signing in.
- **Pin the version.** Deploy a fixed image tag such as `ghcr.io/xhr-consulting/galley:0.6.0`, never `latest`, and read the [changelog](../CHANGELOG.md) before upgrading.
- **Declare what is managed elsewhere.** If a deploy or an indexer rewrites synonyms, curations or presets, list them in `GALLEY_CLUSTER_<ID>_MANAGED` so Galley warns that a change made by hand will not last. See [Managed resources](configuration.md#managed-resources).
- **Make production read-only** if it is only ever changed by a deploy: `GALLEY_CLUSTER_<ID>_READ_ONLY=true`.

## Resources

Galley is light: around 15 MB of memory with one small cluster, and almost no CPU, most of it to read the statistics every 10 seconds. A limit of 256 MB leaves plenty of room. The statistics take about 4 MB per day for a 3-node cluster with 30 busy collections, so about 350 MB for the default 90 days of retention.

## Logs

Galley writes JSON lines on stdout:

- one `audit` line per write made through Galley: who, which cluster, method, path, status and duration;
- one line per sign-in, successful or not;
- a warning when a cluster, a node or a search proxy stops answering, and an info line when it is back.
