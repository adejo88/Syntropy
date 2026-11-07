# syntax=docker/dockerfile:1
# Syntropy system console — Vite build, nginx on 8080.
# Context is the repo root so brand tokens can be copied when that file exists.

FROM node:22-alpine AS build
WORKDIR /src/apps/admin
COPY apps/admin/package.json apps/admin/package-lock.json ./
RUN npm ci
COPY apps/admin/ ./
RUN --mount=type=bind,source=.,target=/ctx,ro \
	if [ -f /ctx/Syntropy-Blue-Brand/Web/brand-tokens.css ]; then \
		cp /ctx/Syntropy-Blue-Brand/Web/brand-tokens.css /tmp/brand-tokens.css; \
	fi
ARG VITE_API_ORIGIN=https://api.syntropy.com.ng
ENV VITE_API_ORIGIN=$VITE_API_ORIGIN
ENV SYNTROPY_BRAND_TOKENS=/tmp/brand-tokens.css
RUN npm run build

FROM nginx:1.27-alpine
LABEL org.opencontainers.image.title="Syntropy Admin" \
	org.opencontainers.image.vendor="Salanium Technologies" \
	org.opencontainers.image.source="https://github.com/salanium/syntropy"
RUN apk add --no-cache wget
COPY apps/admin/nginx.conf /etc/nginx/conf.d/default.conf
COPY --from=build /src/apps/admin/dist /usr/share/nginx/html
EXPOSE 8080
