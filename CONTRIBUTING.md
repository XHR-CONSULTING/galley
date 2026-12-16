# Contributing to Galley

Thank you for taking the time. Bug reports, ideas, documentation fixes and code are all welcome.

## Reporting a bug or asking for a feature

[Open an issue](https://github.com/XHR-CONSULTING/galley/issues/new/choose). For a bug, the most useful details are the Galley version (shown at the bottom of the user menu, or `galley -version`), the Typesense version, what you did, what you expected and what happened instead, with the message if there was one.

**Security issues are the exception**: report them privately, as explained in [SECURITY.md](SECURITY.md).

## Before writing code

For anything bigger than a small fix, open an issue first and say what you want to change. It avoids writing something that does not fit, and someone may already be on it.

Galley tries to stay small and easy to run. A change is easier to accept when it:

- keeps the Go server on the standard library only;
- lets Typesense enforce permissions, and never relies on the UI to protect something;
- works with every role, and hides what a key cannot do;
- can be turned off when not everyone wants it (see the optional features in [docs/configuration.md](docs/configuration.md#optional-features));
- comes with tests and, when it changes what users see or configure, with documentation.

## Setting up

[docs/development.md](docs/development.md) explains how to run Galley locally and every test suite. In short:

```bash
docker compose -f examples/demo/compose.yaml up --build   # a running Galley with sample data
make test lint                                           # Go tests, go vet, gofmt, svelte-check
make test-integration                                    # against a real Typesense
cd web && npm test                                       # UI unit tests
cd e2e && npm test                                       # browser tests, against the demo
```

## Pull requests

- One subject per pull request, branched from `main`.
- Write commit messages that say what changes and why, as the history does: a short summary line, then a body when the reason is not obvious.
- Add a line under *Unreleased* in [CHANGELOG.md](CHANGELOG.md) when users will notice the change.
- The CI must pass. A maintainer reviews every pull request; expect questions, they are not a no.

By contributing, you agree that your contribution is licensed under the [Apache License 2.0](LICENSE), like the rest of Galley.
