# Troubleshooting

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
| The page does not load | Check the logs (`docker logs galley`). Galley refuses to start with an invalid configuration and says why. |
| "missing X-Requested-With header" | A write was sent without the header the UI adds, typically from a script. Scripts should call Typesense directly, or through [the /api passthrough](configuration.md#serving-the-typesense-api-under-api). |
| Search proxy page shows nothing | Galley counts from its second reading of `/metrics`: wait a minute. Check the URL from inside Galley's container, and the prefix of the metric names. See [Search proxy metrics](search-proxy.md). |

Still stuck? [Open an issue](https://github.com/XHR-CONSULTING/galley/issues/new/choose) with the version (`galley -version` or the menu at the bottom left), the message and what you expected.
