# Statistics, health and activity

Typesense knows how it is doing right now, but keeps no history. Galley reads it regularly and keeps that history itself, in plain files under the data directory (`GALLEY_DATA_DIR`, `/data` in the image). Without a data directory Galley records nothing: the Statistics, Activity and Search proxy pages are off, and so is the health on the Overview.

## Statistics

Typesense only says how many requests per second it served over the last ten seconds; it keeps no history. Galley records that history itself so the Statistics page can show any date range.

- Every 10 seconds, Galley reads `/stats.json` on every node and `/metrics.json` every 30 seconds, with the cluster's admin key.
- It keeps one line per minute in `<GALLEY_DATA_DIR>/stats/<cluster>/<day>.jsonl` and deletes days older than the retention.
- Counts are close to the real ones, not exact. Nothing is recorded while Galley is stopped.
- Size: about 4 MB per day for a 3-node cluster with 30 busy collections, so about 350 MB for 90 days.
- The page is shown to keys with `stats.json:list` (viewer, editor and admin all have it).

## Multi-node clusters

List every node in `GALLEY_CLUSTER_<ID>_NODES` so that Galley reads each one, and so that the Overview shows one card per node. `URL` stays the address used for everything else, usually the load-balanced service. In Kubernetes, use the pod addresses behind the headless service, e.g. `http://typesense-0.typesense-headless:8108,http://typesense-1.typesense-headless:8108,…`.

## Health

The **Overview** page says whether the cluster is fine now: a status for the cluster and for each node (healthy, degraded, unhealthy, with the reasons), each figure now with its last hour. It comes from what Galley collects for the statistics, so it needs them on.

- A node is **unhealthy** when it does not answer, when `/health` is not ok (not ready, or lagging behind the leader), when it turns requests away (overloaded), or past the critical CPU, memory or disk threshold.
- It is **degraded** past the warning thresholds, when write batches stay pending for minutes, or when its search latency is over twice its median of the last hour.
- The cluster takes the worst status of its nodes, and is unhealthy without a leader or without a quorum.
- CPU is the machine's: Typesense has no CPU limit, the machine is what saturates. Memory is a share of the container's limit when Galley reads the containers (below), of the machine's memory otherwise. The thresholds are `DefaultThresholds` in [internal/stats/health.go](../internal/stats/health.go).

On the **Statistics** page, every chart shows the cluster or one line per node, chart by chart or all at once.

## Container CPU and memory

Typesense reports the CPU of the whole machine it runs on, shared with every other pod there, and the memory of its own process. To chart what each node's container uses instead, the same figures as `kubectl top`, give Galley one of:

- **Kubernetes** (Galley in the same cluster): `GALLEY_CLUSTER_<ID>_KUBERNETES_NAMESPACE`. Galley asks metrics-server for each node's pod, the first label of the node's host name (`typesense-0.typesense-headless…` is the pod `typesense-0`), and reads the memory limit from the pod. Its service account needs `get` on `pods` in the `""` and `metrics.k8s.io` API groups of that namespace.
- **Docker** (local development): `GALLEY_CLUSTER_<ID>_DOCKER_SOCKET`, with the socket mounted in Galley's container. The container of a node is the one holding the address its host name resolves to. The socket gives full control of Docker: never on a shared host.

Galley reads them every 30 seconds, with `/metrics.json`. The CPU is in cores, the memory is the working set (page cache left out), the figure Kubernetes checks the limit against. Without either setting, the charts show the machine's CPU and the Typesense process memory, and say so.

For Kubernetes, the Role Galley's service account needs in the namespace of the Typesense pods:

```yaml
apiVersion: rbac.authorization.k8s.io/v1
kind: Role
metadata:
  name: galley-read-typesense
  namespace: typesense
rules:
  - apiGroups: [""]
    resources: [pods]
    verbs: [get]
  - apiGroups: [metrics.k8s.io]
    resources: [pods]
    verbs: [get]
```

Bind it to Galley's service account with a RoleBinding in the same namespace.

## Activity

Galley already sees every write, since it forwards them: with `GALLEY_DATA_DIR` set, it appends each one to `<data dir>/activity/<cluster>/<day>.jsonl` with who made it, the request, the status and the first 4 KB of the body (never an import's documents, nor the value of a created key), plus every sign-in. Searches and reads are not recorded, so the cost is one small file append per write. The Activity page shows it to the keys that may read the statistics (`stats.json:list`). The same lines still go to the server logs.

## Search proxy

When a proxy sits in front of Typesense, Galley can also chart its traffic: see [Search proxy metrics](search-proxy.md).
