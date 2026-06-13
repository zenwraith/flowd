# syntax=docker/dockerfile:1.6
#
# Multi-stage build for flowd Go services. Build the variant you want with:
#   docker build --build-arg SERVICE=apiserver -t flowd-api .
#   docker build --build-arg SERVICE=webhook   -t flowd-webhook .
#   docker build --build-arg SERVICE=worker    -t flowd-worker .

ARG GO_VERSION=1.25

# ---------- builder ----------
FROM golang:${GO_VERSION}-bookworm AS builder
WORKDIR /src

# Cache dependencies first.
COPY go.mod go.sum ./
RUN go mod download

# Build the requested service binary.
COPY . .
ARG SERVICE=apiserver
RUN CGO_ENABLED=0 GOOS=linux go build -trimpath -ldflags="-s -w" \
    -o /out/server ./cmd/${SERVICE}

# ---------- runtime ----------
FROM gcr.io/distroless/static-debian12:nonroot
COPY --from=builder /out/server /server
USER nonroot:nonroot
# Cloud Run injects PORT (default 8080); the binaries listen on it.
ENTRYPOINT ["/server"]
