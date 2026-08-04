# Syntropy Edge hub-agent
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
RUN apk add --no-cache ca-certificates wget \
 && adduser -D -u 10001 syntropy
WORKDIR /app
COPY --from=builder /out/hub-agent /app/hub-agent
USER syntropy
EXPOSE 8090
CMD ["/app/hub-agent"]
