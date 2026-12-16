# Development

Galley is a Go server (standard library only) and a SvelteKit UI, built as static files and embedded in the binary with `go:embed`.

## What you need

- **Docker.** Go runs in a container through the Makefile, so you do not need Go installed. If you have Go 1.27 or later, the usual `go` commands work too.
- **Node 22 or later**, for the UI.

## Running it locally

The quickest way is the demo, which builds Galley from your working copy:

```bash
docker compose -f examples/demo/compose.yaml up --build
```

To work on the code with hot reload, point Galley at a Typesense of your own through a local configuration:

```bash
cp config.example.json config.local.json   # set a cluster and a session secret
cd web && npm ci && cd ..
make dev-api   # the Go server on :8120
make dev-web   # the UI with hot reload on http://localhost:5173, /api proxied to :8120
```

`config.local.json` is ignored by git.

## Tests

| Command | What it runs | Needs |
|---|---|---|
| `make test` | Go unit tests | Docker |
| `make lint` | `go vet`, `gofmt`, `svelte-check` | Docker, Node |
| `make test-integration` | Go tests against a real Typesense, started and removed for the run | Docker |
| `cd web && npm test` | UI unit tests (Vitest) | Node |
| `cd e2e && npm test` | browser tests (Playwright) against a running Galley, the demo by default | Node, the demo running |

For the end-to-end tests, once:

```bash
cd e2e && npm ci && npx playwright install chromium
```

then, with the demo running, `npm test`. `GALLEY_URL`, `GALLEY_ADMIN_KEY` and `GALLEY_CLUSTER` point them at another Galley.

`make test-integration TYPESENSE_VERSION=31.0.rc30` runs the integration tests against another Typesense version. They can also run against any test instance:

```bash
TYPESENSE_URL=http://localhost:8108 TYPESENSE_API_KEY=<admin key> go test -tags integration ./internal/server/
```

They create everything under random names and delete it afterwards, but use a test instance all the same.

The CI runs all of the above on every pull request, see [.github/workflows/ci.yml](../.github/workflows/ci.yml).

## Where things are

| Path | What it holds |
|---|---|
| `cmd/galley` | the entry point: configuration, statistics, activity, HTTP server |
| `internal/server` | HTTP server, sessions, the Typesense proxy and its allowlist, key creation |
| `internal/access` | roles and the key description convention |
| `internal/stats` | statistics collector and storage, health, container and search proxy metrics |
| `internal/activity` | the activity log |
| `internal/config` | configuration from the environment or a JSON file |
| `internal/ui` | embeds the built UI |
| `web/` | the UI: SvelteKit, Tailwind, shadcn-svelte |
| `e2e/` | Playwright tests |
| `examples/demo` | the demo: Typesense, sample data and Galley |
| `docs/` | this documentation, and the [design notes](SPEC.md) |

A few rules the code follows:

- **The Go server only uses the standard library.** A new dependency needs a very good reason.
- **Typesense enforces permissions; the UI only hides.** Never rely on the UI to protect something.
- **A new Typesense endpoint goes on the allowlist** in `internal/server/proxy.go`, with a test, or Galley refuses it.
- **Components in `web/src/lib/components/ui`** come from shadcn-svelte: change them as little as possible.

## Building

```bash
make image                 # the Docker image galley:dev
make image VERSION=0.6.0   # with a version, shown in the UI and by -version
```

## Releasing

1. Move the *Unreleased* entries of [CHANGELOG.md](../CHANGELOG.md) under a new version heading, with the date, and merge it.
2. Tag the commit on `main` and push the tag:

   ```bash
   git tag -a v0.6.0 -m "Galley v0.6.0"
   git push origin v0.6.0
   ```

The [release workflow](../.github/workflows/release.yml) then creates the GitHub release of that tag, with that version's section of the changelog as its notes, and publishes the image `ghcr.io/xhr-consulting/galley:0.6.0` (with `0.6` and `latest`) for amd64 and arm64. A tag with a suffix, such as `v0.7.0-rc.1`, makes a pre-release and does not move `latest`.

To build the image of a tag that is already pushed, run the *Release* workflow by hand from the Actions tab with that tag: it builds and publishes the image only.

Versions follow [Semantic Versioning](https://semver.org). Before 1.0, a minor version may change the configuration or the data directory; the changelog then says what to do.
