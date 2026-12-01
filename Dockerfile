# Multi-stage build for a tiny final image
FROM golang:1.24-alpine AS builder

RUN apk add --no-cache git ca-certificates

# VERSION is injected by CI on release (see .github/workflows/release.yml);
# defaults to "dev" for local builds.
ARG VERSION=dev

WORKDIR /build
COPY go.mod go.sum ./
RUN go mod download

COPY . .
RUN CGO_ENABLED=0 GOOS=linux \
    go build -ldflags="-s -w -X github.com/cookog/seedprune/internal/version.version=${VERSION}" \
      -o /seedprune ./cmd/seedprune

# Final stage (pinned for reproducible builds)
FROM alpine:3.21
RUN apk add --no-cache ca-certificates tzdata \
    && addgroup -S seedprune \
    && adduser -S -G seedprune -s /sbin/nologin seedprune
COPY --from=builder /seedprune /usr/local/bin/seedprune

# The app only reads config and makes outbound HTTP calls — no root needed.
USER seedprune

# Default config path
ENV SEEDPRUNE_CONFIG=/config/config.yml

ENTRYPOINT ["/usr/local/bin/seedprune"]
CMD ["--config", "/config/config.yml"]
