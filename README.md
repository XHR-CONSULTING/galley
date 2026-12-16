# Galley

**A self-hosted admin UI for [Typesense](https://typesense.org), where everyone signs in with their own API key.**

Galley is a web interface for Typesense: browse collections, search and fix documents, tune relevance, switch an alias, import data, create API keys, and watch how the cluster is doing. It is built for teams that need to know who did what, and that don't want an admin key sitting in a browser.

- **No accounts to manage.** A Typesense API key *is* the account. An admin creates one key per person from Galley; that person signs in by pasting it.
- **Typesense enforces the permissions.** Every request goes out with the signed-in person's own key. A viewer key cannot delete anything, even through a bug in Galley.
- **The key never reaches the browser's JavaScript.** It is kept in an encrypted, `HttpOnly` cookie and only the server uses it.
- **One small binary.** No database, no Redis, no email. Configured with environment variables, shipped as a 20 MB Docker image.

## Contents

- [What you can do with it](#what-you-can-do-with-it)
- [How it works](#how-it-works)
- [Install](#install)
- [First sign-in and creating keys](#first-sign-in-and-creating-keys)
- [Configuration](#configuration)
- [Statistics](#statistics)
- [Running in production](#running-in-production)
- [Security](#security)
- [Troubleshooting](#troubleshooting)
- [Develop](#develop)

## What you can do with it

| Page | What it is for |
|---|---|
| **Overview** | Is the cluster healthy right now? Nodes up, Raft leader and followers, CPU of each core, memory, disk, searches per second, latency |
| **Collections** | Create a collection from a form, a JSON schema or a sample file (JSONL, JSON, CSV: the types are detected), duplicate one, add or drop fields, delete |
| **Documents** | Search a collection with every facet, open a document, edit it, delete it or every document matching a filter, import and export JSONL |
| **Search Lab** | Try a search with any parameter and see the request, the matching `curl` command and the raw response, then save it as a preset. Handy to debug a query before putting it in code |
| **Aliases** | Point an alias at a new collection (with a document-count check before switching), the usual way to reindex without downtime |
| **Synonyms, Curations, Stopwords, Presets** | Tune relevance: synonyms, pinned or hidden results for a query, words to ignore, saved search parameters |
| **Stemming** | Dictionaries mapping irregular words to their root (`mice` → `mouse`), for the fields that set `stem_dictionary` |
| **Analytics** | Typesense's own analytics rules: popular queries, queries with no results, counters. Fix a search without results from its row: add a synonym or pin results |
| **Statistics** | History of requests, indexing, latency, CPU and memory per node, over any date range (Typesense keeps none; Galley records it) |
| **Activity** | Every change made through Galley and every sign-in: who, when, what, with the body of the request |
| **Access** | Create one key per person or application, with a role per cluster, and revoke them. Generate a scoped search key in the browser |

Several clusters (dev, staging, prod…) can live in one Galley, each told apart by its name; a cluster can be made read-only, and destructive actions ask you to type the name of what you are deleting.

## How it works

```
  Browser                      Galley (Go)                         Typesense
 ─────────                  ───────────────                     ───────────
  UI (SvelteKit)  ──────▶   /api/...                            
                            1. reads the encrypted cookie         
  cookie: encrypted            → the person's own API key        
  Typesense key             2. checks the call is on the          
  (HttpOnly)                   allowlist and the cluster          
                               is not read-only                   
                            3. forwards it with that key  ──────▶  checks the key's
                            4. writes an audit line for            permissions and
                               every write                         answers
```

**Signing in.** You paste your Typesense key. Galley asks each cluster which key starts with the same 4 characters (with the cluster's admin key, `GET /keys`), then makes one real call with your key to prove it is valid. It reads who you are from the key's description, `galley:user:alice@example.com`, and what you may do from its actions. The UI then hides what your key cannot do; Typesense refuses it anyway.

**The admin key in the configuration** is only used to find which key someone signs in with, to create and revoke keys from the Access page, and to collect statistics. It is never used for a person's requests.

**Roles** are templates applied when a key is created. Typesense only stores the actions, so you can also create a key with custom actions.

| Role | For | Can |
|---|---|---|
| Viewer | people | read everything: collections, documents, settings, metrics |
| Curator | people | viewer + write synonyms, curations, stopwords, presets; no document or alias write |
| Editor | people | viewer + write documents, aliases, synonyms, curations, stopwords |
| Admin | people, applications | everything (`*`) |
| Search only | applications | `documents:search`, for a front end |
| Indexing | applications | `documents:*`, for an indexer |

A key can have a different role on each cluster: editor on staging, viewer on prod.

## Install

You need Docker and network access from the Galley container to your Typesense cluster.

### 1. Build the image

```bash
git clone <this repository> galley
cd galley
docker build -t galley .
```

### 2. Generate a session secret

It encrypts the session cookies. Keep it stable: changing it signs everyone out.

```bash
openssl rand -base64 48
```

### 3. Run it

Replace the URL and the admin key with those of your Typesense cluster.

```bash
docker run -d --name galley -p 8120:8120 \
  -e GALLEY_SESSION_SECRET='<the secret from step 2>' \
  -e GALLEY_CLUSTERS=main \
  -e GALLEY_CLUSTER_MAIN_URL=http://typesense.example.com:8108 \
  -e GALLEY_CLUSTER_MAIN_API_KEY='<your Typesense admin key>' \
  -v galley-data:/data \
  galley
```

Typesense running on your own machine? Use `http://host.docker.internal:8108` as the URL (on Linux, also add `--add-host=host.docker.internal:host-gateway`).

### 4. Open it

Go to <http://localhost:8120> and sign in with the Typesense admin key. Check the logs with `docker logs galley` if the page does not load.

### With Docker Compose

```yaml
services:
  galley:
    build: ./galley            # or image: <your registry>/galley:<tag>
    ports: ["8120:8120"]
    environment:
      GALLEY_SESSION_SECRET: ${GALLEY_SESSION_SECRET}
      GALLEY_CLUSTERS: local,prod
      GALLEY_CLUSTER_LOCAL_URL: http://typesense:8108
      GALLEY_CLUSTER_LOCAL_API_KEY: ${TYPESENSE_LOCAL_ADMIN_KEY}
      GALLEY_CLUSTER_PROD_NAME: Production
      GALLEY_CLUSTER_PROD_ENV: prod
      GALLEY_CLUSTER_PROD_URL: https://typesense.example.com
      GALLEY_CLUSTER_PROD_API_KEY: ${TYPESENSE_PROD_ADMIN_KEY}
      GALLEY_CLUSTER_PROD_READ_ONLY: "true"
    volumes:
      - galley-data:/data

volumes:
  galley-data:
```

## First sign-in and creating keys

1. **Sign in with a cluster's admin key** (the `API_KEY` from the configuration). You are signed in as "instance key", with every right. This is only to get started.
2. **Open Access → New key.** Enter a person's email, pick a role for each cluster, optionally restrict the collections and set an expiry date.
3. **Copy the key.** It is shown once only. Galley creates the same key value on every cluster you picked.
4. **Send it to the person**, through a password manager rather than chat. They sign in with it, and from then on the audit log names them.
5. **Stop using the admin key** for day-to-day work. Keep it in your secrets.

For an application (a front end, an indexer), pick the Application tab: its key is described as `galley:app:<name>` and shows up separately.

To change someone's role, create a new key and revoke the old one: Typesense keys cannot be edited.

## Configuration

Everything is set with environment variables. `<ID>` is the cluster id in upper case, with `-` replaced by `_`: cluster `prod-eu` reads `GALLEY_CLUSTER_PROD_EU_URL`.

| Variable | Required | Default | |
|---|---|---|---|
| `GALLEY_SESSION_SECRET` | yes | | at least 32 characters |
| `GALLEY_CLUSTERS` | yes | | cluster ids, comma-separated: `local,staging,prod` |
| `GALLEY_CLUSTER_<ID>_URL` | yes | | Typesense URL, e.g. `http://typesense:8108` |
| `GALLEY_CLUSTER_<ID>_API_KEY` | yes | | an admin key of that cluster (`actions: ["*"]`) |
| `GALLEY_CLUSTER_<ID>_NAME` | | the id | name shown in the UI |
| `GALLEY_CLUSTER_<ID>_ENV` | | `dev` | `dev`, `staging` or `prod`: colour of the dot next to the cluster's name wherever several clusters are listed (cluster switcher, command palette, keys) |
| `GALLEY_CLUSTER_<ID>_READ_ONLY` | | `false` | `true` refuses every write on this cluster, whatever the key allows |
| `GALLEY_CLUSTER_<ID>_NODES` | | the URL | URLs of each node of a multi-node cluster, comma-separated (see [Statistics](#statistics)) |
| `GALLEY_CLUSTER_<ID>_SEARCH_PROXY` | | | `/metrics` URL of the search proxy in front of the cluster, e.g. `http://search-proxy:9090/metrics` (see [Search proxy](#search-proxy)) |
| `GALLEY_CLUSTER_<ID>_SEARCH_PROXY_PREFIX` | | `search_proxy_` | prefix of the proxy's metric names, see [docs/search-proxy.md](docs/search-proxy.md) |
| `GALLEY_CLUSTER_<ID>_KUBERNETES_NAMESPACE` | | | namespace of the Typesense pods, to chart each node's container CPU and memory (see [Container CPU and memory](#container-cpu-and-memory)) |
| `GALLEY_CLUSTER_<ID>_KUBERNETES_CONTAINER` | | `typesense` | name of the Typesense container in those pods |
| `GALLEY_CLUSTER_<ID>_DOCKER_SOCKET` | | | Docker socket, to chart the containers on a Docker host instead (local development) |
| `GALLEY_SESSION_TTL` | | `12h` | how long a sign-in lasts (Go duration: `30m`, `8h`…) |
| `GALLEY_DATA_DIR` | | `/data` in the image | where statistics are stored; empty turns them off |
| `GALLEY_STATS_RETENTION_DAYS` | | `90` | how many days of statistics are kept |
| `GALLEY_API_PASSTHROUGH` | | | cluster id whose raw Typesense API is served under `/api` (e.g. `/api/collections`), so that scripts and tools reach Typesense at Galley's address; the caller sends its own `X-TYPESENSE-API-KEY`, and these calls are not in the audit log |
| `GALLEY_ACTIVITY_RETENTION_DAYS` | | `90` | how many days of the activity log are kept |
| `GALLEY_DISABLED_FEATURES` | | | optional features to turn off, comma-separated (see [Optional features](#optional-features)) |
| `GALLEY_CLUSTER_<ID>_MANAGED` | | | what an outside process rewrites on this cluster, comma-separated: `synonyms`, `curations`, `presets`, `stopwords`, `documents` (see [Managed resources](#managed-resources)) |
| `GALLEY_CLUSTER_<ID>_MANAGED_NOTE` | | | where they are maintained, shown with the warning, e.g. `published by the catalog indexer` |
| `GALLEY_LISTEN` | | `0.0.0.0:8120` in the image | listen address |

<details>
<summary>Using a JSON file instead</summary>

Start Galley with `-config /path/to/config.json` and it reads the file instead of the environment. `${VAR}` placeholders are replaced from the environment, so secrets can stay out of the file. See [config.example.json](config.example.json); the keys are `listen`, `session_secret`, `session_ttl`, `data_dir`, `stats_retention_days`, `activity_retention_days`, `disabled_features`, `api_passthrough` and `clusters` (`id`, `name`, `env`, `url`, `api_key`, `read_only`, `nodes`, `search_proxy`, `kubernetes_namespace`, `kubernetes_container`, `docker_socket`, `managed`, `managed_note`).

</details>

### Optional features

Every feature is on by default. List the ones you do not want in `GALLEY_DISABLED_FEATURES`, e.g. `GALLEY_DISABLED_FEATURES=delete_by_filter,scoped_keys`:

| Feature | What it adds |
|---|---|
| `activity` | the Activity page, the log of every change made through Galley (needs `GALLEY_DATA_DIR`) |
| `analytics_fixes` | *Add synonym* and *Pin results* on each search without results, in Analytics |
| `save_preset` | *Save as preset* in the Search Lab |
| `delete_by_filter` | *Delete these N* under the documents of a collection, when a filter is set. Galley refuses the call when it is off |
| `scoped_keys` | *Scoped search key* in Access: a key derived in the browser from a search key, with an embedded filter, expiry or cap on hits |
| `schema_from_file` | *Start from a file* when creating a collection: the fields and their types are read from a JSONL, JSON or CSV sample, and the documents imported |
| `stemming` | the Stemming page. Galley refuses the calls when it is off |

### Managed resources

When an outside process rewrites part of a cluster, such as an indexer that publishes the synonyms on each rebuild, a change made in Galley does not last. Declare it, and Galley warns on these pages and in the dialogs that change them. Changing them stays possible, for a fix that cannot wait; the fix dialogs also offer to copy the change as JSON, to add it where it is maintained.

```
GALLEY_CLUSTER_PROD_MANAGED=synonyms,curations,presets
GALLEY_CLUSTER_PROD_MANAGED_NOTE=published by the catalog indexer
```

### Activity

Galley already sees every write, since it forwards them: with `GALLEY_DATA_DIR` set, it appends each one to `<data dir>/activity/<cluster>/<day>.jsonl` with who made it, the request, the status and the first 4 KB of the body (never an import's documents, nor the value of a created key), plus every sign-in. Searches and reads are not recorded, so the cost is one small file append per write. The Activity page shows it to the keys that may read the statistics (`stats.json:list`). The same lines still go to the server logs.

## Statistics

Typesense only says how many requests per second it served over the last ten seconds; it keeps no history. Galley records that history itself so the Statistics page can show any date range.

- Every 10 seconds, Galley reads `/stats.json` on every node and `/metrics.json` every 30 seconds, with the cluster's admin key.
- It keeps one line per minute in `<GALLEY_DATA_DIR>/stats/<cluster>/<day>.jsonl` and deletes days older than the retention.
- Counts are close to the real ones, not exact. Nothing is recorded while Galley is stopped.
- Size: about 4 MB per day for a 3-node cluster with 30 busy collections, so about 350 MB for 90 days.
- The page is shown to keys with `stats.json:list` (viewer, editor and admin all have it).

**Multi-node cluster:** list every node in `GALLEY_CLUSTER_<ID>_NODES` so that Galley reads each one, and so that the Overview shows one card per node. `URL` stays the address used for everything else, usually the load-balanced service. In Kubernetes, use the pod addresses behind the headless service, e.g. `http://typesense-0.typesense-headless:8108,http://typesense-1.typesense-headless:8108,…`.

### Health

The **Overview** page says whether the cluster is fine now: a status for the cluster and for each node (healthy, degraded, unhealthy, with the reasons), each figure now with its last hour. It comes from what Galley collects for the statistics, so it needs them on.

- A node is **unhealthy** when it does not answer, when `/health` is not ok (not ready, or lagging behind the leader), when it turns requests away (overloaded), or past the critical CPU, memory or disk threshold.
- It is **degraded** past the warning thresholds, when write batches stay pending for minutes, or when its search latency is over twice its median of the last hour.
- The cluster takes the worst status of its nodes, and is unhealthy without a leader or without a quorum.
- CPU is the machine's: Typesense has no CPU limit, the machine is what saturates. Memory is a share of the container's limit when Galley reads the containers (below), of the machine's memory otherwise. The thresholds are `DefaultThresholds` in [internal/stats/health.go](internal/stats/health.go).

On the **Statistics** page, every chart shows the cluster or one line per node, chart by chart or all at once.

### Container CPU and memory

Typesense reports the CPU of the whole machine it runs on, shared with every other pod there, and the memory of its own process. To chart what each node's container uses instead, the same figures as `kubectl top`, give Galley one of:

- **Kubernetes** (Galley in the same cluster): `GALLEY_CLUSTER_<ID>_KUBERNETES_NAMESPACE`. Galley asks metrics-server for each node's pod, the first label of the node's host name (`typesense-0.typesense-headless…` is the pod `typesense-0`), and reads the memory limit from the pod. Its service account needs `get` on `pods` in the `""` and `metrics.k8s.io` API groups of that namespace.
- **Docker** (local development): `GALLEY_CLUSTER_<ID>_DOCKER_SOCKET`, with the socket mounted in Galley's container. The container of a node is the one holding the address its host name resolves to. The socket gives full control of Docker: never on a shared host.

Galley reads them every 30 seconds, with `/metrics.json`. The CPU is in cores, the memory is the working set (page cache left out), the figure Kubernetes checks the limit against. Without either setting, the charts show the machine's CPU and the Typesense process memory, and say so.

### Search proxy

When a search proxy sits in front of the cluster, set `GALLEY_CLUSTER_<ID>_SEARCH_PROXY` to its Prometheus `/metrics` URL: the **Search proxy** page then shows its requests by status, its latency (median and 95th percentile) next to Typesense's, its calls to Typesense by result, the searches without hits and the replicas answering. The metrics it reads, and how to name them in your own proxy, are in [docs/search-proxy.md](docs/search-proxy.md).

- Galley reads it with the statistics, every 10 seconds, and keeps what each counter grew by in the same files. The first reading is only a starting point.
- Every address the host resolves to is read. In Kubernetes, point it to a headless service (`clusterIP: None`) so that each replica is read, not one at random.
- A replica that restarts starts its counters again from zero: Galley counts from zero too.

## Running in production

- **Put it behind HTTPS.** Galley sets the cookie `Secure` when the request arrives over TLS or with `X-Forwarded-Proto: https`.
- **Keep it on the internal network**, or behind an SSO proxy (Cloudflare Access, oauth2-proxy…). Galley's sign-in is a Typesense key, not a password; a proxy in front adds a second lock without changing anything in Galley.
- **Run a single replica** when statistics are on: two replicas would each record their own copy. Without statistics (`GALLEY_DATA_DIR` empty), any number of replicas works, as sessions live in the cookie.
- **Mount a volume on `/data`** (a PersistentVolumeClaim in Kubernetes) so statistics survive restarts.
- **Store the session secret and admin keys as secrets**, not in the manifest.
- **Collect the logs.** Galley logs JSON on stdout: one `audit` line per write (who, which cluster, method, path, status) and one line per sign-in.
- **Health check:** `GET /api/session` answers 200 without signing in.

## Security

- Each person's requests go out with their own key: Typesense decides what is allowed.
- The key lives in a cookie encrypted with AES-GCM, `HttpOnly` and `SameSite=Strict`, out of reach of the page's JavaScript.
- The server forwards only the Typesense endpoints it knows ([internal/server/proxy.go](internal/server/proxy.go)), refuses writes on read-only clusters, and requires the `X-Requested-With: galley` header on every write, which blocks cross-site requests.
- Failed sign-ins are limited to 20 per minute per client address.
- Accepted limits: signing out deletes the cookie, but a copied cookie works until it expires (revoking the key ends it at once). A lost key cannot be reset: revoke it and create a new one.

The full design is in [docs/SPEC.md](docs/SPEC.md).

## Troubleshooting

| Message or symptom | Cause and fix |
|---|---|
| "This key is not valid on any cluster" | The key exists on no configured cluster, or it is wrong. Check for a missing character. |
| "this key has no read permission Galley can check it with" | Galley needs one read permission to check a key, such as `collections:list`. A search-only application key cannot sign in, on purpose. |
| "Galley could not list the keys of this cluster" | `GALLEY_CLUSTER_<ID>_API_KEY` is not an admin key, or Galley cannot reach the cluster. |
| "Typesense is unreachable" | The URL is wrong from inside the container. `localhost` there is the container itself: use the service name or `host.docker.internal`. |
| "Too many failed sign-ins" | 20 failures in a minute from the same address. Wait a minute. |
| Statistics page says statistics are off | `GALLEY_DATA_DIR` is empty. The image sets `/data` by default. |
| Overview shows one node only | Set `GALLEY_CLUSTER_<ID>_NODES`. |
| Everyone was signed out after a restart | `GALLEY_SESSION_SECRET` changed. |

## Develop

Requires Docker and Node 22+. Go runs inside Docker, so no local Go install is needed.

```bash
cp config.example.json config.local.json   # set a cluster and a session secret
make dev-api   # Go API on :8120
make dev-web   # UI with hot reload on http://localhost:5173, proxies /api to :8120
make test lint # Go tests, go vet, gofmt, svelte-check
make image     # builds galley:dev
```

Stack: Go standard library, SvelteKit (static, embedded in the binary with `go:embed`), Tailwind and shadcn-svelte.

| Path | Content |
|---|---|
| `cmd/galley` | entry point |
| `internal/server` | HTTP server, sessions, proxy allowlist, key creation |
| `internal/access` | roles and key descriptions |
| `internal/stats` | statistics collector and storage |
| `internal/config` | configuration from the environment or a JSON file |
| `web/` | the UI |
