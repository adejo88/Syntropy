# Syntropy Gate / Pulse — Next.js standalone (served behind Caddy in compose)
# syntax=docker/dockerfile:1

FROM node:22-alpine AS deps
WORKDIR /app
RUN apk add --no-cache libc6-compat wget
COPY package.json package-lock.json ./
RUN npm ci

FROM deps AS dev
WORKDIR /app
COPY . .
ENV NODE_ENV=development
ENV NEXT_TELEMETRY_DISABLED=1
ENV PORT=3000
ENV HOSTNAME=0.0.0.0
ENV WATCHPACK_POLLING=true
EXPOSE 3000
CMD ["npm", "run", "dev"]

FROM node:22-alpine AS builder
WORKDIR /app
COPY --from=deps /app/node_modules ./node_modules
COPY . .
ENV NEXT_TELEMETRY_DISABLED=1
# Browser: same-origin (Caddy fronts web+api). Absolute URL only for split hosts.
ARG NEXT_PUBLIC_SYNTROPY_API_BASE=same-origin
ENV NEXT_PUBLIC_SYNTROPY_API_BASE=$NEXT_PUBLIC_SYNTROPY_API_BASE
# Server-side rewrite target inside Docker network (not the public URL).
ARG SYNTROPY_API_PROXY_TARGET=http://api:8080
ENV SYNTROPY_API_PROXY_TARGET=$SYNTROPY_API_PROXY_TARGET
RUN npm run build

FROM node:22-alpine AS runner
LABEL org.opencontainers.image.title="Syntropy Web" \
	org.opencontainers.image.vendor="Salanium Technologies" \
	org.opencontainers.image.source="https://github.com/salanium/syntropy"
WORKDIR /app
ENV NODE_ENV=production
ENV NEXT_TELEMETRY_DISABLED=1
RUN apk add --no-cache wget \
 && addgroup -g 10001 -S nodejs && adduser -S nextjs -u 10001
COPY --from=builder /app/public ./public
COPY --from=builder --chown=nextjs:nodejs /app/.next/standalone ./
COPY --from=builder --chown=nextjs:nodejs /app/.next/static ./.next/static
USER nextjs
EXPOSE 3000
ENV PORT=3000
ENV HOSTNAME=0.0.0.0
# Runtime proxy target (standalone rewrites baked at build; keep env for tooling)
ENV NEXT_PUBLIC_SYNTROPY_API_BASE=same-origin
ENV SYNTROPY_API_PROXY_TARGET=http://api:8080
CMD ["node", "server.js"]
