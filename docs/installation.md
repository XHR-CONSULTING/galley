# Installation

Galley is one binary that serves the UI and talks to your Typesense clusters. It needs:

- network access to each Typesense cluster it manages, Typesense **30.2** or later;
- an **admin key** for each cluster (`"actions": ["*"]`), used only to recognise keys, create and revoke them, and collect statistics;
- a **session secret** of at least 32 characters, which encrypts the session cookies;
- optionally a **data directory**, where the statistics and the activity log are kept.

Generate the session secret once and keep it with your other secrets. Changing it signs everyone out.

```bash
openssl rand -base64 48
```

Every setting is described in [Configuration](configuration.md).

## Docker

Galley is not published to an image registry: you build the image from a release, in one command, and Docker fetches the sources from GitHub. Pick the latest version on the [releases page](https://github.com/XHR-CONSULTING/galley/releases).

```bash
docker build -t galley:0.6.0 --build-arg VERSION=v0.6.0 https://github.com/XHR-CONSULTING/galley.git#v0.6.0
```

Then run it:

```bash
docker run -d --name galley -p 8120:8120 \
  -e GALLEY_SESSION_SECRET='<your session secret>' \
  -e GALLEY_CLUSTERS=main \
  -e GALLEY_CLUSTER_MAIN_URL=http://typesense.example.com:8108 \
  -e GALLEY_CLUSTER_MAIN_API_KEY='<your Typesense admin key>' \
  -v galley-data:/data \
  galley:0.6.0
```

Open <http://localhost:8120> and sign in with the admin key, then follow [the first sign-in](access.md#the-first-sign-in).

Typesense running on your own machine? From inside the container, `localhost` is the container itself: use `http://host.docker.internal:8108` (on Linux, also add `--add-host=host.docker.internal:host-gateway`).

The image runs as a non-root user, listens on `0.0.0.0:8120`, and keeps its data in `/data`: mount a volume there so the statistics survive a restart.

## Docker Compose

```yaml
services:
  galley:
    build:
      context: https://github.com/XHR-CONSULTING/galley.git#v0.6.0
      args: { VERSION: v0.6.0 }
    image: galley:0.6.0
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

The secrets come from a `.env` file next to the compose file, or from your shell. For a complete example with a Typesense and sample data, see [examples/demo](../examples/demo/compose.yaml).

## Kubernetes

Build the image as above, push it to the registry your cluster pulls from, then deploy it. A minimal setup: a Secret, a Deployment with a volume for the statistics, and a Service. Put your usual Ingress and TLS in front of it.

```yaml
apiVersion: v1
kind: Secret
metadata:
  name: galley
stringData:
  GALLEY_SESSION_SECRET: "<your session secret>"
  GALLEY_CLUSTER_MAIN_API_KEY: "<your Typesense admin key>"
---
apiVersion: v1
kind: PersistentVolumeClaim
metadata:
  name: galley-data
spec:
  accessModes: [ReadWriteOnce]
  resources:
    requests:
      storage: 1Gi
---
apiVersion: apps/v1
kind: Deployment
metadata:
  name: galley
spec:
  replicas: 1          # one replica while statistics are on, see below
  strategy:
    type: Recreate     # the volume is ReadWriteOnce
  selector:
    matchLabels: { app: galley }
  template:
    metadata:
      labels: { app: galley }
    spec:
      containers:
        - name: galley
          image: registry.example.com/galley:0.6.0   # built from v0.6.0 and pushed to your registry
          ports: [{ containerPort: 8120 }]
          env:
            - { name: GALLEY_CLUSTERS, value: main }
            - { name: GALLEY_CLUSTER_MAIN_URL, value: "http://typesense.typesense.svc:8108" }
            # One URL per node, so that the Overview shows each of them:
            # - { name: GALLEY_CLUSTER_MAIN_NODES, value: "http://typesense-0.typesense-headless.typesense.svc:8108,http://typesense-1.typesense-headless.typesense.svc:8108" }
          envFrom:
            - secretRef: { name: galley }
          readinessProbe:
            httpGet: { path: /api/session, port: 8120 }
          resources:
            requests: { cpu: 50m, memory: 64Mi }
            limits: { memory: 256Mi }
          volumeMounts:
            - { name: data, mountPath: /data }
      volumes:
        - name: data
          persistentVolumeClaim: { claimName: galley-data }
---
apiVersion: v1
kind: Service
metadata:
  name: galley
spec:
  selector: { app: galley }
  ports: [{ port: 80, targetPort: 8120 }]
```

- **One replica while statistics are on.** Each replica would record its own copy. Without statistics (`GALLEY_DATA_DIR` set to an empty value), any number of replicas works: sessions live in the cookie.
- To chart the CPU and memory of each Typesense container, as `kubectl top` shows them, see [Container CPU and memory](statistics.md#container-cpu-and-memory). It needs a small Role for Galley's service account.

## Without Docker

You need Node 22 or later and Go 1.27 or later. Build the UI, then the binary, which embeds it:

```bash
git clone --branch v0.6.0 https://github.com/XHR-CONSULTING/galley.git
cd galley
(cd web && npm ci && npm run build)
CGO_ENABLED=0 go build -trimpath -ldflags="-s -w -X main.version=v0.6.0" -o galley ./cmd/galley
```

and run it:

```bash
GALLEY_SESSION_SECRET='<your session secret>' \
GALLEY_CLUSTERS=main \
GALLEY_CLUSTER_MAIN_URL=http://localhost:8108 \
GALLEY_CLUSTER_MAIN_API_KEY='<your Typesense admin key>' \
GALLEY_DATA_DIR=./data \
./galley
```

The binary listens on `127.0.0.1:8120` by default; set `GALLEY_LISTEN=0.0.0.0:8120` to reach it from other machines. `./galley -version` prints its version.

To work on Galley itself, see [Development](development.md).

## Upgrading

Read the [changelog](../CHANGELOG.md) for the versions in between, then build the new version and replace the image or the binary. The data directory and the configuration are kept from one version to the next; a version that changes them says so in the changelog.
