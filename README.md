<div align="center">

# Galley

**A self-hosted admin UI for [Typesense](https://typesense.org), where everyone signs in with their own API key.**

[![CI](https://github.com/XHR-CONSULTING/galley/actions/workflows/ci.yml/badge.svg)](https://github.com/XHR-CONSULTING/galley/actions/workflows/ci.yml)
[![Release](https://img.shields.io/github/v/release/XHR-CONSULTING/galley?sort=semver)](https://github.com/XHR-CONSULTING/galley/releases)
[![License](https://img.shields.io/badge/license-Apache%202.0-blue)](LICENSE)

<picture>
  <source media="(prefers-color-scheme: dark)" srcset="docs/images/documents-dark.png">
  <img alt="The documents of a collection in Galley: a search box, facets on the left, the matching documents in a table" src="docs/images/documents.png">
</picture>

</div>

Galley is a web interface for Typesense: browse collections, search and fix documents, tune relevance, switch an alias, import data, hand out API keys, and watch how the cluster is doing.

It is built for teams. Nobody shares an admin key, everyone signs in with a key of their own, and Galley keeps a log of who changed what.

- **No accounts to manage.** A Typesense API key *is* the account. An admin creates one key per person from Galley; that person signs in by pasting it.
- **Typesense enforces the permissions.** Every request goes out with the signed-in person's own key. A viewer key cannot delete anything, even through a bug in Galley.
- **The key never reaches the browser's JavaScript.** It lives in an encrypted, `HttpOnly` cookie and only the server uses it.
- **One small binary.** No database, no Redis, no email. Configured with environment variables, running in a 20 MB Docker image.

## Try it in one minute

You need Docker. This starts Typesense with 60 public-domain books, and Galley in front of it:

```bash
git clone https://github.com/XHR-CONSULTING/galley.git
cd galley
docker compose -f examples/demo/compose.yaml up --build
```

Open <http://localhost:8120> and sign in with the key `galley-demo-admin-key`. When you are done, `docker compose -f examples/demo/compose.yaml down -v` removes everything.

## What you can do with it

| | |
|---|---|
| **Overview** | Is the cluster healthy right now? Nodes, Raft leader, CPU, memory, disk, searches per second, latency |
| **Collections** | Create a collection from a form, a JSON schema or a sample file (JSONL, JSON or CSV, types detected), duplicate one, add or drop fields |
| **Documents** | Search with every facet, open a document, edit it, delete it or everything a filter matches, import and export JSONL |
| **Search Lab** | Try a search with any parameter, see the request, the `curl` command and the raw response, save it as a preset |
| **Aliases** | Point an alias at a new collection after checking its document count: reindex without downtime |
| **Relevance** | Synonyms, curations (pinned or hidden results), stopwords, presets and stemming dictionaries |
| **Analytics** | Popular queries and queries without results, and a one-click fix for the latter: a synonym or pinned results |
| **Statistics** | History of requests, latency, indexing, CPU and memory per node, over any date range. Typesense keeps none: Galley records it |
| **Activity** | Every change made through Galley and every sign-in: who, when, what |
| **Access** | One key per person or application, with a role per cluster. Revoke a key, or generate a scoped search key in the browser |

Several clusters (dev, staging, prod…) can live in one Galley. A cluster can be made read-only, and destructive actions ask you to type the name of what you are deleting.

<table>
  <tr>
    <td><img alt="Overview: health of the cluster and of each node" src="docs/images/overview.png"></td>
    <td><img alt="Statistics: requests and latency over time" src="docs/images/statistics.png"></td>
  </tr>
  <tr>
    <td><img alt="Search Lab: a search with its parameters and results" src="docs/images/search-lab.png"></td>
    <td><img alt="Access: one key per person, with a role per cluster" src="docs/images/access.png"></td>
  </tr>
</table>

## How it works

```
  Browser                      Galley                              Typesense
 ─────────                  ────────────                        ───────────
  UI          ──────────▶   1. reads the encrypted cookie
                               → the person's own API key
  cookie: encrypted         2. checks the call is on the
  Typesense key                allowlist and the cluster
  (HttpOnly)                   is not read-only
                            3. forwards it with that key  ──────▶  checks the key's
                            4. logs every write                     permissions and
                                                                    answers
```

You sign in by pasting your Typesense key. Galley finds which key it is with the cluster's admin key, reads who you are from its description (`galley:user:alice@example.com`) and what you may do from its actions, and hides what your key cannot do. Typesense refuses it anyway.

The admin key in the configuration is only used to recognise keys at sign-in, to create and revoke keys from the Access page, and to collect statistics. It never makes a request on someone's behalf. More in [Access and roles](docs/access.md) and [Security](docs/security.md).

## Install

Build the image of the latest release with Docker, which fetches the sources from GitHub:

```bash
docker build -t galley:0.6.0 --build-arg VERSION=v0.6.0 https://github.com/XHR-CONSULTING/galley.git#v0.6.0
```

then run it, with the URL and the admin key of your Typesense:

```bash
docker run -d --name galley -p 8120:8120 \
  -e GALLEY_SESSION_SECRET="$(openssl rand -base64 48)" \
  -e GALLEY_CLUSTERS=main \
  -e GALLEY_CLUSTER_MAIN_URL=http://typesense.example.com:8108 \
  -e GALLEY_CLUSTER_MAIN_API_KEY='<your Typesense admin key>' \
  -v galley-data:/data \
  galley:0.6.0
```

Then open <http://localhost:8120> and sign in with the admin key, once, to create a key for each person. A new session secret is generated each time this command runs, which signs everyone out: for a lasting setup, generate it once and keep it with your secrets.

Docker Compose, Kubernetes and running without Docker are covered in [Installation](docs/installation.md). Galley needs Typesense **30.2** or later.

## Documentation

- [Installation](docs/installation.md): Docker, Compose, Kubernetes, without Docker
- [Configuration](docs/configuration.md): every setting, optional features, read-only and managed clusters
- [Access and roles](docs/access.md): the first sign-in, keys for people and applications, roles
- [Statistics, health and activity](docs/statistics.md): what Galley records, and how to read container metrics
- [Search proxy metrics](docs/search-proxy.md): charting a proxy that sits in front of Typesense
- [Running in production](docs/production.md) and [Security](docs/security.md)
- [Troubleshooting](docs/troubleshooting.md)
- [Development](docs/development.md) and the [design notes](docs/SPEC.md)

## Contributing

Bug reports, ideas and pull requests are welcome. [CONTRIBUTING.md](CONTRIBUTING.md) explains how to run Galley locally, the tests, and what makes a change easy to accept. Please report security issues privately, as described in [SECURITY.md](SECURITY.md).

## License

Galley is licensed under the [Apache License 2.0](LICENSE). Copyright 2026 XHR.

Galley is an independent project, not affiliated with Typesense, Inc.
