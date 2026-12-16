# This dockerfile should be built with `make docker-build` from the stash root.

# Build Frontend
FROM node:24-alpine AS frontend
RUN apk add --no-cache make git
## cache node_modules separately
COPY ./ui/v2.5/package.json ./ui/v2.5/pnpm-lock.yaml /stash/ui/v2.5/
WORKDIR /stash
COPY Makefile /stash/
COPY ./graphql /stash/graphql/
COPY ./ui /stash/ui/
# pnpm install with npm
RUN npm install -g pnpm
RUN make pre-ui
RUN make generate-ui
ARG GITHASH
ARG STASH_VERSION
RUN BUILD_DATE=$(date +"%Y-%m-%d %H:%M:%S") make ui-only

# Build Backend
FROM golang:1.27.4-alpine AS backend
RUN apk add --no-cache make alpine-sdk
WORKDIR /stash
COPY ./go* ./*.go Makefile gqlgen.yml .gqlgenc.yml /stash/
COPY ./graphql /stash/graphql/
COPY ./scripts /stash/scripts/
COPY ./pkg /stash/pkg/
COPY ./cmd /stash/cmd/
COPY ./internal /stash/internal/
# needed for generate-login-locale
COPY ./ui /stash/ui/
RUN make generate-backend generate-login-locale
COPY --from=frontend /stash /stash/
ARG GITHASH
ARG STASH_VERSION
RUN make flags-release flags-pie stash

# Final Runnable Image
FROM alpine:3.21
RUN apk add --no-cache ca-certificates vips-tools ffmpeg postgresql-client python3 py3-pip \
    && addgroup -g 1000 stash \
    && adduser -D -u 1000 -G stash -h /config stash \
    && mkdir -p /config /data /metadata /cache /blobs /generated \
    && chown -R stash:stash /config /data /metadata /cache /blobs /generated
COPY --from=backend /stash/stash /usr/bin/
ENV HOME=/config
ENV STASH_CONFIG_FILE=/config/config.yml
ENV PYTHONUSERBASE=/config/python
ENV PIP_BREAK_SYSTEM_PACKAGES=1
USER stash
EXPOSE 9999
HEALTHCHECK --interval=30s --timeout=5s --start-period=10s --retries=3 CMD wget -qO- http://127.0.0.1:9999/healthz || exit 1
ENTRYPOINT ["stash"]
