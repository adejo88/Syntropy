# Syntropy Core — multi-stage build (api + worker)
# syntax=docker/dockerfile:1

FROM golang:1.25-alpine AS builder
LABEL org.opencontainers.image.title="Syntropy Core" \
	org.opencontainers.image.vendor="Salanium Technologies" \
	org.opencontainers.image.source="https://github.com/salanium/syntropy"
WORKDIR /src
# go.mod pins 1.27.4. The image toolchain fetches that release.
ENV GOTOOLCHAIN=go1.27.4
RUN apk add --no-cache git ca-certificates patch
COPY go.mod go.sum ./
COPY scripts/prepare-authula.sh scripts/prepare-authula.sh
COPY internal/identity/authula/v1.51.0-session-and-outage.patch /tmp/authula.patch
RUN sh scripts/prepare-authula.sh /tmp/authula.patch && go mod download
COPY . .
RUN CGO_ENABLED=0 GOOS=linux go build -trimpath -ldflags="-s -w" -o /out/api ./cmd/api \
 && CGO_ENABLED=0 GOOS=linux go build -trimpath -ldflags="-s -w" -o /out/worker ./cmd/worker \
 && CGO_ENABLED=0 GOOS=linux go build -trimpath -ldflags="-s -w" -o /out/provision-admin ./cmd/provision-admin

FROM alpine:3.21 AS runtime
LABEL org.opencontainers.image.title="Syntropy Core" \
	org.opencontainers.image.vendor="Salanium Technologies" \
	org.opencontainers.image.source="https://github.com/salanium/syntropy"
RUN apk add --no-cache ca-certificates tzdata wget \
 && adduser -D -u 10001 syntropy
WORKDIR /app
COPY --from=builder /out/api /app/api
COPY --from=builder /out/worker /app/worker
COPY --from=builder /out/provision-admin /app/provision-admin
USER syntropy
EXPOSE 8080
CMD ["/app/api"]
