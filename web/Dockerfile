# syntax=docker/dockerfile:1

FROM --platform=$BUILDPLATFORM node:26-alpine AS build
WORKDIR /src

COPY package.json package-lock.json ./
RUN npm ci

COPY . .
RUN npm run build

FROM nginxinc/nginx-unprivileged:1.31-alpine
LABEL org.opencontainers.image.licenses="MIT" \
      org.opencontainers.image.source="https://github.com/bakaat/ModelShelf"

COPY --from=build --chown=101:101 /src/dist /usr/share/nginx/html
COPY --chown=101:101 docker/default.conf.template /etc/nginx/templates/default.conf.template
COPY --chmod=0755 docker/40-config-js.sh /docker-entrypoint.d/40-config-js.sh

ENV API_UPSTREAM=http://modelshelf-api:8080 \
    API_URL= \
    NGINX_ENTRYPOINT_LOCAL_RESOLVERS=1 \
    NGINX_ENVSUBST_FILTER=^(API_UPSTREAM|NGINX_LOCAL_RESOLVERS)$

USER 101
EXPOSE 8080

HEALTHCHECK --interval=30s --timeout=5s --start-period=5s --retries=3 \
    CMD wget -qO- http://127.0.0.1:8080/healthz >/dev/null || exit 1
