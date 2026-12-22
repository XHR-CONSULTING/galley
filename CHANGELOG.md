# Changelog

Every change users will notice, version by version. The format follows [Keep a Changelog](https://keepachangelog.com/en/1.1.0/), and versions follow [Semantic Versioning](https://semver.org).

## [Unreleased]

## [0.6.2] - 2026-12-22

### Added

- Each release publishes its image on the GitHub Container Registry, `ghcr.io/xhr-consulting/galley`, for amd64 and arm64, from 0.6.0 on, except 0.6.1.
- Images are signed, and come with the list of what they contain (SBOM). Check that an image was built from this repository with `gh attestation verify oci://ghcr.io/xhr-consulting/galley:0.6.2 --repo XHR-CONSULTING/galley`.

## [0.6.1] - 2026-12-22

No image was published for this version: use 0.6.2, which is the same Galley.

## [0.6.0] - 2026-12-16

The first version published on GitHub, under the Apache License 2.0.

### Added

- `search_proxy_prefix` (`GALLEY_CLUSTER_<ID>_SEARCH_PROXY_PREFIX`) sets the prefix of the search proxy's metric names. It stays `search_proxy_` by default, so nothing changes for existing setups. The metrics Galley reads are now documented in [docs/search-proxy.md](docs/search-proxy.md), for any proxy to provide them.
- A demo in one command: `docker compose -f examples/demo/compose.yaml up --build` starts Typesense with sample books and Galley in front of it.
- A release page on GitHub for every version, with its notes from this changelog.
- The version shows under the sidebar and on the sign-in page.
- Documentation in [docs/](docs/), and contribution and security guides.

### Changed

- Search proxy page: endpoints are shown as their label says, without a `/search/` path in front, and results Galley does not know are charted under their own name instead of being left out.
- New key form: a resource with its read actions and some write actions shows as *Custom* rather than *Read*. The editor role therefore shows Aliases as Custom: it may upsert aliases, not delete them.

### Fixed

- New key form: choosing a dangerous write action by action, such as `collections:delete`, now shows the warning that the key can delete collections and every document in them.
- Importing from a file: documents with `"id": null` overwrote one another under the id `"null"`. Typesense now generates their ids.
- Cluster pages had two `main` landmarks, one inside the other.

## [0.5.0] - 2026-12-16

### Added

- Activity: a log of every write made through Galley, with its body, and of every sign-in, kept per day in the data directory (`activity_retention_days`, 90 days by default).
- Stemming: a page to manage stemming dictionaries.
- Analytics: fix a search without results from its row, by adding a synonym or pinning results, and see the collections no rule watches.
- Search Lab: save the current parameters as a preset.
- Documents: delete everything a filter selects, after confirming the count.
- Access: generate a scoped search key in the browser.
- Collections: create a collection from a JSON, JSONL or CSV sample, with the types detected, and import its documents.
- `disabled_features` (`GALLEY_DISABLED_FEATURES`) turns off any of the features above.
- `managed` and `managed_note` on a cluster declare what an outside process rewrites, such as synonyms published by an indexer. Their pages warn that a change will not last.
- A Curator role: viewer, plus synonyms, curations, stopwords and presets, without document or alias writes.

### Changed

- The environment of a cluster is a coloured dot next to its name, instead of a strip at the top of the page and a badge.
- With a single cluster, the sidebar shows its name and health without a menu.
- Revoking a key asks for its owner's name, like every other deletion, rather than its 4-character prefix. Spaces around the typed name no longer block the confirmation.

## [0.4.1] - 2026-11-27

### Fixed

- Charts: the hovered column was 48 px to the left of the cursor. It now follows the cursor, also when the data refreshes or the chart is resized.
- Charts on touch screens: a tap shows the tooltip, a sideways drag moves it, and the page still scrolls up and down.
- Charts: a value between two gaps in a line chart was not drawn. It is now a dot.
- Charts: midnight showed as 24:00 in some browsers, and a daily point showed a range such as "Nov 26, 2026 – 27".

## [0.4.0] - 2026-11-25

### Fixed

- Long node names, such as Kubernetes host names, pushed the node cards and charts out of the page and made it scroll sideways on a phone. They now wrap after their dots.

## [0.3.0] - 2026-11-25

### Added

- Health on the Overview: a status for the cluster and for each node (healthy, degraded, unhealthy, with the reasons), each figure with its last hour.
- The CPU and memory of each node's container, as `kubectl top` shows them, from metrics-server (`kubernetes_namespace`) or Docker (`docker_socket`).
- Statistics: every chart shows the cluster or one line per node, and new *Pending writes* and *Overloaded* charts.

### Changed

- Nodes no longer configured are left out of the statistics, and so are the latencies over 10 minutes that Typesense sometimes reports.

## [0.2.0] - 2026-11-23

### Added

- `api_passthrough` (`GALLEY_API_PASSTHROUGH`) serves the raw Typesense API of one cluster under `/api`, so that scripts and tools can reach Typesense at Galley's address. Callers send their own key.

## [0.1.0] - 2026-11-23

The first version: a self-hosted admin UI for Typesense, where everyone signs in with their own API key.

### Added

- Sign-in with a Typesense key, kept in an encrypted `HttpOnly` cookie. Typesense enforces what each key may do.
- Overview, collections, documents, Search Lab, aliases, synonyms, curations, stopwords, presets, analytics and access, with one key per person or application.
- Statistics recorded by Galley every minute, over any date range, with multi-search, imports, writes and deletes counted apart.
- A Search proxy page, charting the Prometheus metrics of a proxy in front of a cluster.
- Read-only clusters, confirmation by typing the name of what is deleted, an audit line for every write.
- Configuration by environment variables or a JSON file.

[Unreleased]: https://github.com/XHR-CONSULTING/galley/compare/v0.6.2...HEAD
[0.6.2]: https://github.com/XHR-CONSULTING/galley/compare/v0.6.1...v0.6.2
[0.6.1]: https://github.com/XHR-CONSULTING/galley/compare/v0.6.0...v0.6.1
[0.6.0]: https://github.com/XHR-CONSULTING/galley/compare/v0.5.0...v0.6.0
[0.5.0]: https://github.com/XHR-CONSULTING/galley/compare/v0.4.1...v0.5.0
[0.4.1]: https://github.com/XHR-CONSULTING/galley/compare/v0.4.0...v0.4.1
[0.4.0]: https://github.com/XHR-CONSULTING/galley/compare/v0.3.0...v0.4.0
[0.3.0]: https://github.com/XHR-CONSULTING/galley/compare/v0.2.0...v0.3.0
[0.2.0]: https://github.com/XHR-CONSULTING/galley/compare/v0.1.0...v0.2.0
[0.1.0]: https://github.com/XHR-CONSULTING/galley/releases/tag/v0.1.0
