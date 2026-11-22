FROM node:26-alpine AS web
WORKDIR /src/web
COPY web/package.json web/package-lock.json ./
RUN npm ci
COPY web/ ./
RUN npm run build

FROM golang:1.27-alpine AS build
ARG VERSION=dev
WORKDIR /src
COPY go.mod ./
COPY cmd ./cmd
COPY internal ./internal
COPY --from=web /src/internal/ui/dist ./internal/ui/dist
RUN mkdir -p /out/data && CGO_ENABLED=0 go build -trimpath -ldflags="-s -w -X main.version=${VERSION}" -o /galley ./cmd/galley

FROM gcr.io/distroless/static-debian12:nonroot
COPY --from=build /galley /galley
# Statistics: mount a volume here to keep them across restarts.
COPY --from=build --chown=65532:65532 /out/data /data
VOLUME /data
ENV GALLEY_DATA_DIR=/data
EXPOSE 8120
ENTRYPOINT ["/galley"]
ENV GALLEY_LISTEN=0.0.0.0:8120
