# Syntropy Edge hub-agent (peers + CoA + host WireGuard apply)
# syntax=docker/dockerfile:1

FROM golang:1.25-alpine AS builder
WORKDIR /src
ENV GOTOOLCHAIN=auto
RUN apk add --no-cache git ca-certificates
COPY go.mod go.sum ./
RUN go mod download
COPY . .
RUN CGO_ENABLED=0 GOOS=linux go build -trimpath -ldflags="-s -w" -o /out/hub-agent ./cmd/hub-agent

FROM alpine:3.21
LABEL org.opencontainers.image.title="Syntropy Edge" \
	org.opencontainers.image.vendor="Salanium Technologies" \
	org.opencontainers.image.source="https://github.com/salanium/syntropy"
# wireguard-tools: `wg set` against host interface when network_mode=host
RUN apk add --no-cache ca-certificates wget wireguard-tools \
 && adduser -D -u 10001 syntropy
WORKDIR /app
COPY --from=builder /out/hub-agent /app/hub-agent
# CAP_NET_ADMIN is granted by compose; run as root so wg can touch host ifaces
# (host network + NET_ADMIN). Non-root is fine for lab without ApplyHost.
USER root
EXPOSE 8090
CMD ["/app/hub-agent"]
