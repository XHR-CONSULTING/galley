# Configuration

Galley is configured with environment variables, or with a JSON file if you prefer. Nothing is stored in a database: restart Galley to apply a change.

## Environment variables

`<ID>` is the cluster id in upper case, with `-` replaced by `_`: cluster `prod-eu` reads `GALLEY_CLUSTER_PROD_EU_URL`.

| Variable | Required | Default | |
|---|---|---|---|
| `GALLEY_SESSION_SECRET` | yes | | at least 32 characters |
| `GALLEY_CLUSTERS` | yes | | cluster ids, comma-separated: `local,staging,prod` |
| `GALLEY_CLUSTER_<ID>_URL` | yes | | Typesense URL, e.g. `http://typesense:8108` |
| `GALLEY_CLUSTER_<ID>_API_KEY` | yes | | an admin key of that cluster (`actions: ["*"]`) |
| `GALLEY_CLUSTER_<ID>_NAME` | | the id | name shown in the UI |
| `GALLEY_CLUSTER_<ID>_ENV` | | `dev` | `dev`, `staging` or `prod`: colour of the dot next to the cluster's name wherever several clusters are listed (cluster switcher, command palette, keys) |
| `GALLEY_CLUSTER_<ID>_READ_ONLY` | | `false` | `true` refuses every write on this cluster, whatever the key allows |
| `GALLEY_CLUSTER_<ID>_NODES` | | the URL | URLs of each node of a multi-node cluster, comma-separated (see [Statistics](statistics.md#multi-node-clusters)) |
| `GALLEY_CLUSTER_<ID>_SEARCH_PROXY` | | | `/metrics` URL of the search proxy in front of the cluster, e.g. `http://search-proxy:9090/metrics` (see [Search proxy metrics](search-proxy.md)) |
| `GALLEY_CLUSTER_<ID>_SEARCH_PROXY_PREFIX` | | `search_proxy_` | prefix of the proxy's metric names, see [Search proxy metrics](search-proxy.md) |
| `GALLEY_CLUSTER_<ID>_KUBERNETES_NAMESPACE` | | | namespace of the Typesense pods, to chart each node's container CPU and memory (see [Container CPU and memory](statistics.md#container-cpu-and-memory)) |
| `GALLEY_CLUSTER_<ID>_KUBERNETES_CONTAINER` | | `typesense` | name of the Typesense container in those pods |
| `GALLEY_CLUSTER_<ID>_DOCKER_SOCKET` | | | Docker socket, to chart the containers on a Docker host instead (local development) |
| `GALLEY_SESSION_TTL` | | `12h` | how long a sign-in lasts (Go duration: `30m`, `8h`…) |
| `GALLEY_DATA_DIR` | | `/data` in the image, none for the binary | where the statistics and the activity log are kept; empty turns both off |
| `GALLEY_STATS_RETENTION_DAYS` | | `90` | how many days of statistics are kept |
| `GALLEY_API_PASSTHROUGH` | | | cluster id whose raw Typesense API is served under `/api` (e.g. `/api/collections`), so that scripts and tools reach Typesense at Galley's address; the caller sends its own `X-TYPESENSE-API-KEY`, and these calls are not in the audit log |
| `GALLEY_ACTIVITY_RETENTION_DAYS` | | `90` | how many days of the activity log are kept |
| `GALLEY_DISABLED_FEATURES` | | | optional features to turn off, comma-separated (see [Optional features](#optional-features)) |
| `GALLEY_CLUSTER_<ID>_MANAGED` | | | what an outside process rewrites on this cluster, comma-separated: `synonyms`, `curations`, `presets`, `stopwords`, `documents` (see [Managed resources](#managed-resources)) |
| `GALLEY_CLUSTER_<ID>_MANAGED_NOTE` | | | where they are maintained, shown with the warning, e.g. `published by the indexer` |
| `GALLEY_LISTEN` | | `0.0.0.0:8120` in the image, `127.0.0.1:8120` for the binary | listen address |

A minimal configuration is a session secret and one cluster:

```bash
GALLEY_SESSION_SECRET='<at least 32 characters, see Installation>'
GALLEY_CLUSTERS=main
GALLEY_CLUSTER_MAIN_URL=http://typesense:8108
GALLEY_CLUSTER_MAIN_API_KEY='<admin key>'
```

## JSON file

Start Galley with `-config /path/to/config.json` and it reads the file instead of the environment. `${VAR}` placeholders are replaced from the environment, so the secrets can stay out of the file.

```json
{
  "listen": "127.0.0.1:8120",
  "session_secret": "${GALLEY_SESSION_SECRET}",
  "session_ttl": "12h",
  "data_dir": "/data",
  "disabled_features": [],
  "clusters": [
    { "id": "local", "name": "Local", "env": "dev", "url": "http://localhost:8108", "api_key": "${TYPESENSE_LOCAL_KEY}" },
    { "id": "prod", "name": "Production", "env": "prod", "url": "https://typesense.example.com", "api_key": "${TYPESENSE_PROD_KEY}",
      "read_only": true, "managed": ["synonyms", "presets"], "managed_note": "published by the indexer" }
  ]
}
```

The keys are `listen`, `session_secret`, `session_ttl`, `data_dir`, `stats_retention_days`, `activity_retention_days`, `disabled_features`, `api_passthrough` and `clusters`. Each cluster takes `id`, `name`, `env`, `url`, `api_key`, `read_only`, `nodes`, `search_proxy`, `search_proxy_prefix`, `kubernetes_namespace`, `kubernetes_container`, `docker_socket`, `managed` and `managed_note`, with the same meaning as the variables above. See also [config.example.json](../config.example.json).

## Several clusters

List them in `GALLEY_CLUSTERS`, each with its own variables. They are told apart by their name, and `ENV` (`dev`, `staging` or `prod`) colours the dot next to that name wherever several clusters are listed.

A person signs in once, with one key. Galley creates the same key value on every cluster an admin picks, with a role that can differ per cluster: editor on staging, viewer on prod. See [Access and roles](access.md).

## Read-only clusters

`GALLEY_CLUSTER_<ID>_READ_ONLY=true` refuses every write on that cluster, whatever the signed-in key allows, the admin key included. Searches and reads still work. It is handy for a production cluster that is only ever changed by a deploy.

## Optional features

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

## Managed resources

When an outside process rewrites part of a cluster, such as an indexer that publishes the synonyms on each rebuild, a change made in Galley does not last. Declare it, and Galley warns on these pages and in the dialogs that change them. Changing them stays possible, for a fix that cannot wait; the fix dialogs also offer to copy the change as JSON, to add it where it is maintained.

```
GALLEY_CLUSTER_PROD_MANAGED=synonyms,curations,presets
GALLEY_CLUSTER_PROD_MANAGED_NOTE=published by the indexer
```

## Serving the Typesense API under /api

`GALLEY_API_PASSTHROUGH=<cluster id>` forwards every `/api/<path>` that Galley does not serve itself to that cluster, unchanged. Scripts and tools can then reach Typesense at Galley's address, without knowing where it runs.

The caller sends its own `X-TYPESENSE-API-KEY`: Galley adds no key, so Typesense decides what the call may do. A read-only cluster stays read-only through it. These calls are not written to the activity log.
