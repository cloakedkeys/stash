FROM --platform=$BUILDPLATFORM alpine:latest AS binary
ARG TARGETPLATFORM
WORKDIR /
COPY stash-*  /
RUN if [ "$TARGETPLATFORM" = "linux/arm/v6" ];   then BIN=stash-linux-arm32v6; \
    elif [ "$TARGETPLATFORM" = "linux/arm/v7" ]; then BIN=stash-linux-arm32v7; \
    elif [ "$TARGETPLATFORM" = "linux/arm64" ];  then BIN=stash-linux-arm64v8; \
    elif [ "$TARGETPLATFORM" = "linux/amd64" ];  then BIN=stash-linux; \
    fi; \
    mv $BIN /stash

FROM --platform=$TARGETPLATFORM alpine:latest AS app
COPY --from=binary /stash /usr/bin/

RUN apk add --no-cache ca-certificates python3 py3-requests py3-requests-toolbelt py3-lxml py3-pip ffmpeg postgresql-client tzdata vips vips-tools vips-heif \
    && pip install --break-system-packages mechanicalsoup cloudscraper stashapp-tools
ENV STASH_CONFIG_FILE=/root/.stash/config.yml
ENV PYTHONUSERBASE=/root/.stash/python
ENV PIP_BREAK_SYSTEM_PACKAGES=1

# Basic build-time metadata as defined at https://github.com/opencontainers/image-spec/blob/main/annotations.md#pre-defined-annotation-keys
LABEL org.opencontainers.image.title="Stash" \
    org.opencontainers.image.description="An organizer for your porn, written in Go." \
    org.opencontainers.image.url="https://stashapp.cc" \
    org.opencontainers.image.documentation="https://docs.stashapp.cc" \
    org.opencontainers.image.source="https://github.com/stashapp/stash" \
    org.opencontainers.image.licenses="AGPL-3.0"

EXPOSE 9999
HEALTHCHECK --interval=30s --timeout=5s --start-period=10s --retries=3 CMD opt() { tr '\0' '\n' < /proc/1/cmdline | sed -n "/^$1\$/{n;p;}; s/^$1=//p" | tail -n1; }; \
  conf=$(opt --config); conf=${conf:-$(opt -c)}; conf=${conf:-$(tr '\0' '\n' < /proc/1/cmdline | sed -n 's/^-c\([^=]\)/\1/p')}; conf=${conf:-$STASH_CONFIG_FILE}; \
  port=${STASH_PORT:-$(opt --port)}; port=${port:-$(sed -n "s/[[:space:]]#.*//; s/[[:space:]]*$//; s/^port: *\([0-9]*\)$/\1/p; s/^port: *'\([0-9]*\)'$/\1/p; s/^port: *\"\([0-9]*\)\"$/\1/p" "$conf" 2>/dev/null)}; \
  case "$port" in ""|0|*[!0-9]*) port=9999;; esac; \
  wget -qO- "http://127.0.0.1:$port/healthz" || wget --no-check-certificate -qO- "https://127.0.0.1:$port/healthz" || exit 1
CMD ["stash"]
