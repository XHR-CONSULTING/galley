# Galley — design

Target: Typesense **30.2** or later.

## 1. Goal

Galley is a self-hosted admin UI for Typesense. One Galley instance belongs to one organisation and points at its own Typesense clusters.

It covers day-to-day work (searching, reading and fixing documents, tuning relevance, switching an alias) and administration (schemas, bulk imports, API keys, analytics rules, monitoring). The UI shows what the signed-in key allows and hides the rest.

## 2. Principles

1. **Typesense enforces permissions.** Every call goes out with the signed-in person's own Typesense key. Even with a bug in Galley, a read-only key cannot change anything.
2. **Nothing heavy to run**: no database, no passwords, no SMTP. One Go binary configured by environment variables (or a JSON file).
3. **No key in JavaScript.** The key is typed once, at sign-in. It then lives in an encrypted `HttpOnly` cookie and only the backend uses it.
4. **Server-side allowlist.** The backend only forwards the Typesense endpoints it knows (`internal/server/proxy.go`). It is a safety net on top of the key's permissions, and what makes the per-cluster `read_only` flag possible.
5. **Destructive actions are confirmed by typing the target's name**, and every write is written to the audit log.

## 3. Access and identity

### 3.1 Model

- **One person = one Typesense key**, created from Galley by an admin.
- **Signing in = pasting your key.** Galley checks the key, finds its owner and permissions, then opens a session.
- Galley has no accounts of its own: Typesense keys are the accounts.

### 3.2 Configuration

See [configuration.md](configuration.md) for every setting. Per cluster: `URL`, `API_KEY`, and optionally `NAME`, `ENV` (`dev`, `staging`, `prod`), `READ_ONLY` and `NODES`.

The cluster `api_key` is an admin key (`actions: ["*"]`). Galley uses it only to:
- identify keys (`GET /keys`) and allow the first sign-in (§3.6);
- create and revoke keys from the Access page;
- collect statistics (`/stats.json`, `/metrics.json` on every node, §5).

It is never used for an action made on behalf of a person. `read_only: true` blocks every write on the cluster, whatever the key allows.

### 3.3 Key description convention

Typesense only stores `description`, `actions`, `collections`, `expires_at` and a `value_prefix` (the first 4 characters) on a key. The description tells who the key belongs to:

| Kind | Description | Example |
|---|---|---|
| Person | `galley:user:<email>` | `galley:user:alice@example.com` |
| Application | `galley:app:<name>` | `galley:app:indexer`, `galley:app:front-search` |
| Other | anything else | A key created outside Galley: shown as "unidentified" |

The role is not written in the description. Galley reads the real permissions from `actions` and `collections` and shows the name of the role that matches exactly, or "custom".

### 3.4 Sign-in

1. The person pastes their key.
2. On each cluster, Galley lists the keys with the admin key and keeps the one whose `value_prefix` matches.
3. **Galley checks the key** with a call made with it, to an endpoint its `actions` allow (for example `GET /collections` with `collections:list`). A 401 refuses the sign-in: the prefix alone proves nothing.
4. The session cookie (AES-GCM with a key derived from `session_secret`, `HttpOnly`, `Secure` behind HTTPS, `SameSite=Strict`) holds the key and its expiry. It survives restarts and works across replicas.
5. Clusters where the key does not exist are not shown.

Errors:
- **Expired key**: sign-in refused, with the expiry date.
- **Ambiguous prefix** (several keys share a `value_prefix` on a cluster): refused on that cluster, asking an admin to issue a new key. Galley avoids it for the keys it creates (§3.7).
- **Key revoked during a session**: the next call gets a 401 from Typesense, Galley checks the key again and ends the session. A 401 for a forbidden action becomes a 403 and the session goes on.

### 3.5 Roles

A role is only a template applied when a key is created. Once the key exists, only its `actions` matter. Action names come from the Typesense 30.2 documentation (`api/api-keys.md`): Typesense does **not** validate them, so a typo gives a permission that matches nothing.

| Role | For | Actions |
|---|---|---|
| **viewer** | people | read everything Galley shows: collections, documents (search, get, export), aliases, synonyms, curations, stopwords, presets, `metrics.json`, `stats.json`, `debug` |
| **curator** | people | viewer, plus synonyms, curations, stopwords and presets; no document or alias write |
| **editor** | people | viewer, plus document writes and imports, `aliases:upsert`, synonyms, curations, stopwords |
| **admin** | people, applications | `*` |
| **search only** | applications | `documents:search` |
| **indexing** | applications | `documents:*` |

`collections` defaults to `["*"]` and can be narrowed (names or regexes such as `products_.*`). The UI hides what the key does not allow; that is comfort, Typesense remains the real barrier.

### 3.6 First sign-in

A cluster's bootstrap key (`--api-key`) is not listed by `GET /keys`. When the pasted key is **equal** to a cluster's configured `api_key` (constant-time comparison), Galley opens an admin session on that cluster as the "instance key". That is how the first admin signs in to create everyone's keys.

### 3.7 Access page

- **Tabs**: People (`galley:user:*`), Applications (`galley:app:*`), Unidentified (the rest).
- **Create a key**: email or app name, a role per cluster, collections, optional expiry.
  - Galley generates the value (32 random characters) and makes sure its 4-character prefix exists on none of the target clusters.
  - It creates the **same value** on every target cluster (Typesense accepts `value` on creation), with roles that may differ per cluster, for example editor on staging and viewer on prod.
  - The key is shown **once**, with a copy button.
- **Revoke**: `DELETE /keys/{id}` on each cluster, effective immediately.
- A key cannot be changed in Typesense: changing a role or an owner means creating a new key and revoking the old one.

### 3.8 Audit

Every write is logged as JSON on stdout: identity (email, app name or "instance key"), key prefix, cluster, environment, method, path, status, duration, remote address.

### 3.9 Accepted limits

- A lost key cannot be reset: revoke it and create a new one. Keep it in a password manager.
- A key shared between colleagues is a shared identity.
- Sessions are stateless: signing out deletes the cookie, but a copied cookie stays valid until its TTL. Revoking the key ends it at once.
- Failed sign-ins are limited to 20 per minute per client address (the proxy's address behind a reverse proxy).
- No SSO. A reverse proxy (Cloudflare Access, oauth2-proxy) can sit in front of Galley without changing this model.

## 4. Pages

| Page | Content |
|---|---|
| **Overview** | Cluster health, nodes up, version; CPU, Typesense memory, data volume, documents; live search, latency and write rates; one card per node with its Raft role and an htop-style view of each core, memory and disk |
| **Collections** | List and search; create from a form or a JSON schema, duplicate, change fields and metadata, delete; per collection: schema, documents, search settings, linked synonyms and curations |
| **Documents** | Search with every facet, view, create, edit, delete, JSONL import and export |
| **Search Lab** | Try a search on any collection and see the request, the `curl` command and the raw response |
| **Aliases** | Create, switch with a document-count check, delete |
| **Synonyms, Curations, Stopwords, Presets** | Edit each set, link it to collections, preview results before and after |
| **Analytics** | Rules (popular queries, queries without results, counters, logs), top searches, status, flush |
| **Statistics** | Requests by operation and collection, search latency, CPU and memory by node, over a date range (§5) |
| **Access** | §3.7 |

## 5. Statistics

Typesense keeps no history: `/stats.json` only gives the requests per second of each endpoint over the last ten seconds. When `GALLEY_DATA_DIR` is set, Galley:

- reads `/stats.json` on every node every 10 seconds and turns the rates into counts (rate × seconds since the previous read, gaps over 30 seconds are not filled);
- reads `/metrics.json` every 30 seconds for CPU, memory and disk;
- classifies each endpoint into an operation and, when it targets one, a collection: search, multi-search, import, document add (`POST documents`), partial update (`PATCH documents/<id>`), update by filter, document delete, delete by filter, get, export, collection, config, monitoring. A multi-search counts as one request, however many searches it holds. Data collected before the write operations were split keeps a single `write` operation;
- writes one line per minute and cluster to `<GALLEY_DATA_DIR>/stats/<cluster>/<YYYY-MM-DD>.jsonl` (UTC days) and removes days older than `GALLEY_STATS_RETENTION_DAYS` (90 by default).

Counts are close to the real ones, not exact. A query aggregates the minutes into at most 400 points, with days starting at the viewer's midnight. Measured with 3 nodes and 30 active collections: about 3.8 MB per day; reading 90 days takes about 1.6 s and 900 MB of memory.

The collector must run in a single replica, and the statistics are only shown to keys with `stats.json:list`.

## 6. Verified on Typesense 30.2

- **The bootstrap `--api-key` is not returned by `GET /keys`**, hence §3.6.
- **Typesense accepts a chosen `value`** on key creation (32 alphanumeric characters).
- **Typesense numbers keys from 0.** The instance key uses id -1 in sessions.
- **The probe check works**: `GET /collections?limit=1&exclude_fields=fields` answers 200. A search-only key cannot sign in, on purpose: it has no read permission Galley can check.
- **Typesense answers 401 for a forbidden action and for a revoked key alike.** Galley checks the key again to tell them apart (§3.4).
- **`/metrics.json` reports each core** (`system_cpu<N>_active_percentage`) and the disk of the filesystem that holds the data directory, not the size of the data.

Still to confirm:
- Linking a synonym set to a collection goes through `PATCH /collections/{name}` (`synonym_sets` field), but the documentation lists no `collections:update` action. Until then the UI only offers schema changes to keys with `collections:*` or `*`.
- `curation_sets` is missing from `CollectionSchema` in the OpenAPI spec while the 30.2 response contains it.

## 7. Not built yet

- Schema change tracking (`/operations/schema_changes`), update and delete by filter, stemming dictionaries.
- Conversation models and NL search models.
- Cluster operations: cache clear, compaction, snapshots, slow request log threshold, vote, `reset_peers`.
- SSO or OIDC, password accounts, email invitations.
- Search insights: suggesting synonyms from searches without results.

## Sources

- Typesense OpenAPI spec: `typesense/typesense-api-spec`, `openapi.yml` (v30.0).
- Key actions: `typesense/typesense-website`, `docs-site/content/30.2/api/api-keys.md`.
