# Search proxy metrics

Many teams put a small service between their front end and Typesense: it caches popular searches, applies a preset, hides the search key, or rate-limits. Typesense then only sees part of the traffic, and its own statistics no longer tell how searches feel to users.

If that proxy exposes a few Prometheus metrics, Galley reads them and shows a **Search proxy** page next to the cluster: requests by status, latency of the proxy next to Typesense's, calls to Typesense by result, searches without hits and replicas answering.

## Turning it on

```sh
GALLEY_CLUSTER_PROD_SEARCH_PROXY=http://search-proxy:9090/metrics
# Optional: the prefix of the metric names, search_proxy_ by default
GALLEY_CLUSTER_PROD_SEARCH_PROXY_PREFIX=search_proxy_
```

or, in the JSON configuration, `search_proxy` and `search_proxy_prefix` on the cluster.

- Galley reads the URL every 10 seconds, together with the statistics, and stores what each counter grew by in the same daily files. The first reading is only a starting point.
- **Every address the host name resolves to is read.** In Kubernetes, point it at a headless service (`clusterIP: None`) so that each replica is read, not one at random.
- A replica that restarts starts its counters again from zero: Galley notices and counts from zero too.
- The page is only shown to keys that may read the statistics.

## The metrics

Galley reads the [Prometheus text format](https://prometheus.io/docs/instrumenting/exposition_formats/). Every metric is optional: Galley shows what it finds and ignores the rest. `<prefix>` below stands for `search_proxy_` or the prefix you configured.

| Metric | Type | Labels | Shown as |
|---|---|---|---|
| `<prefix>requests_total` | counter | `endpoint`, `method`, `code` | requests by status, requests by endpoint |
| `<prefix>request_duration_seconds` | histogram | `le` (other labels are summed) | proxy latency, median and 95th percentile |
| `<prefix>typesense_requests_total` | counter | `operation`, `result` | calls to Typesense by result |
| `<prefix>typesense_request_duration_seconds` | histogram | `operation`, `le` | Typesense latency per operation, 95th percentile |
| `<prefix>no_hits_total` | counter | any (summed) | searches without hits |
| `<prefix>stale_presets_total` | counter | any (summed) | a notice when the proxy served settings it could not refresh |

Labels:

- `endpoint` is free text, shown as is: a collection, a route name, a front end… Use `unknown` for requests that matched no endpoint; Galley shows them as *other paths*.
- `code` is the HTTP status the proxy answered, as three digits.
- `operation` is free text. Galley gives a friendly name to `search`, `multi_search` and `preset`, and shows the 95th percentile of `search` on the latency chart.
- `result` is free text. Galley knows `ok`, `refused` (Typesense answered 4xx), `not_found`, `error` (Typesense answered 5xx) and `unreachable` (no answer); other values are charted under their own name.

Quantiles are computed from the histogram buckets over the range on screen, the same way `histogram_quantile` does in PromQL.

## Example

A proxy written with any Prometheus client library would expose something like:

```text
# TYPE search_proxy_requests_total counter
search_proxy_requests_total{endpoint="products",method="GET",code="200"} 18234
search_proxy_requests_total{endpoint="products",method="GET",code="502"} 3
# TYPE search_proxy_request_duration_seconds histogram
search_proxy_request_duration_seconds_bucket{le="0.005"} 9120
search_proxy_request_duration_seconds_bucket{le="0.01"} 15011
search_proxy_request_duration_seconds_bucket{le="0.05"} 18190
search_proxy_request_duration_seconds_bucket{le="+Inf"} 18237
search_proxy_request_duration_seconds_sum 121.4
search_proxy_request_duration_seconds_count 18237
# TYPE search_proxy_typesense_requests_total counter
search_proxy_typesense_requests_total{operation="search",result="ok"} 6120
search_proxy_typesense_requests_total{operation="search",result="unreachable"} 3
# TYPE search_proxy_typesense_request_duration_seconds histogram
search_proxy_typesense_request_duration_seconds_bucket{operation="search",le="0.01"} 5900
search_proxy_typesense_request_duration_seconds_bucket{operation="search",le="+Inf"} 6123
# TYPE search_proxy_no_hits_total counter
search_proxy_no_hits_total 412
```

Galley only fetches `/metrics`: it never sends traffic through the proxy, and the proxy needs no Galley-specific code beyond these names.
