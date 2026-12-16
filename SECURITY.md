# Security policy

Galley holds Typesense keys, admin keys included, so security reports matter a lot to us.

## Reporting a vulnerability

Please **do not open a public issue**. Report it privately through GitHub instead: on the repository's **Security** tab, choose [Report a vulnerability](https://github.com/XHR-CONSULTING/galley/security/advisories/new).

Include what an attacker could do, the steps to reproduce it, and the Galley and Typesense versions. We will acknowledge the report within a few working days, keep you informed, and credit you in the advisory unless you prefer otherwise.

## Supported versions

Fixes go into the latest minor version. Before 1.0, upgrade to the latest release to get them.

## What is in scope

Anything that lets someone do more than their own Typesense key allows, read a key they should not, act on behalf of someone else, or get around a read-only cluster. How Galley protects keys is described in [docs/security.md](docs/security.md).
