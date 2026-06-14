# Multi-stage build for a tiny final image
FROM golang:1.22-alpine AS builder

RUN apk add --no-cache git ca-certificates

WORKDIR /build
COPY go.mod go.sum ./
RUN go mod download

COPY . .
RUN CGO_ENABLED=0 GOOS=linux go build -ldflags="-s -w" -o /seedprune ./cmd/seedprune

# Final stage
FROM alpine:latest
RUN apk add --no-cache ca-certificates tzdata
COPY --from=builder /seedprune /usr/local/bin/seedprune

# Default config path
ENV SEEDPRUNE_CONFIG=/config/config.yml

ENTRYPOINT ["/usr/local/bin/seedprune"]
CMD ["--config", "/config/config.yml"]
