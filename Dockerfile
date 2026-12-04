# syntax=docker/dockerfile:1
#
# One image with both Go services: `errand` (API + relayer + indexer + agent)
# and `aevumair` (the flight merchant). The first argument picks the binary:
#
#   docker run IMAGE errand serve      (the default command)
#   docker run IMAGE aevumair serve
#
# Migrations are embedded in the binaries. The image holds no configuration
# and no secret: everything comes from the environment (see deploy/).

# Go version from go.mod's toolchain line.
ARG GO_VERSION=1.27.4
ARG ALPINE_VERSION=3.23

FROM golang:${GO_VERSION}-alpine AS build
WORKDIR /src
ENV CGO_ENABLED=0 GOFLAGS=-trimpath GOTOOLCHAIN=local
COPY go.mod go.sum ./
RUN --mount=type=cache,target=/go/pkg/mod go mod download
COPY agent ./agent
COPY api ./api
COPY cmd ./cmd
COPY core ./core
COPY merchants ./merchants
RUN --mount=type=cache,target=/go/pkg/mod --mount=type=cache,target=/root/.cache/go-build \
    go build -ldflags="-s -w" -o /out/errand ./cmd/errand && \
    go build -ldflags="-s -w" -o /out/aevumair ./cmd/aevumair

# Alpine rather than distroless: busybox wget serves the container healthchecks
# (neither binary has a healthcheck subcommand).
FROM alpine:${ALPINE_VERSION}
RUN apk add --no-cache ca-certificates tzdata && \
    addgroup -S -g 10001 errand && adduser -S -D -H -u 10001 -G errand errand
COPY --from=build /out/errand /out/aevumair /usr/local/bin/
# Public contract addresses and start block (no secrets).
COPY contracts/script/deployments/44005.json /app/deployments/44005.json
ENV ERRAND_DEPLOYMENTS=/app/deployments/44005.json
WORKDIR /app
USER 10001:10001
EXPOSE 8080 8090
# No entrypoint: the command names the binary (both are on PATH), and in exec
# form it runs as PID 1 and receives SIGTERM directly.
CMD ["errand", "serve"]
