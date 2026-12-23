FROM golang:1.27.5-alpine AS backend-builder
WORKDIR /src/backend
ARG TARGETARCH
ARG TARGETVARIANT
ENV CGO_ENABLED=1
ENV CGO_CFLAGS="-D_LARGEFILE64_SOURCE"
ENV GOARCH=$TARGETARCH

RUN apk add --no-cache gcc musl-dev libc-dev make git wget unzip bash curl
ENV CC=gcc

ARG XRAY_VERSION=v26.12.22

RUN set -eu; \
    case "$TARGETARCH/$TARGETVARIANT" in \
      arm/v5|arm/v6) arch=armv5 ;; \
      arm/*) arch=arm ;; \
      *) arch="$TARGETARCH" ;; \
    esac; \
    base="https://github.com/HyNetworks/hysteria/releases/download/app/v2.14.1"; file="hysteria-linux-$arch"; \
    wget -q -O /tmp/hy2.sum "$base/hashes.txt"; \
    echo "c4a5ece1641cff38bac186ac3288d6bf815ed0d55bfc94743352659156b34401  /tmp/hy2.sum" | sha256sum -c -; \
    sha=$(awk -v name="build/$file" '$2==name {print $1;exit}' /tmp/hy2.sum); \
    test -n "$sha"; mkdir -p /tmp/s-ui-bin; \
    wget -q -O /tmp/s-ui-bin/hysteria "$base/$file"; \
    echo "$sha  /tmp/s-ui-bin/hysteria" | sha256sum -c -; \
    chmod 755 /tmp/s-ui-bin/hysteria

RUN XRAY_ASSET="" && \
    case "$TARGETARCH/$TARGETVARIANT" in \
      amd64/*) XRAY_ASSET="Xray-linux-64.zip" ;; \
      386/*) XRAY_ASSET="Xray-linux-32.zip" ;; \
      arm64/*) XRAY_ASSET="Xray-linux-arm64-v8a.zip" ;; \
      arm/v5) XRAY_ASSET="Xray-linux-arm32-v5.zip" ;; \
      arm/v6) XRAY_ASSET="Xray-linux-arm32-v6.zip" ;; \
      arm/*) XRAY_ASSET="Xray-linux-arm32-v7a.zip" ;; \
      s390x/*) XRAY_ASSET="Xray-linux-s390x.zip" ;; \
    esac && \
    if [ -n "$XRAY_ASSET" ]; then \
      mkdir -p /tmp/s-ui-bin /tmp/xray && \
      XRAY_URL="https://github.com/XTLS/Xray-core/releases/download/${XRAY_VERSION}/${XRAY_ASSET}" && \
      wget -q -O /tmp/xray.zip "$XRAY_URL" && \
      wget -q -O /tmp/xray.dgst "$XRAY_URL.dgst" && \
      XRAY_SHA=$(awk 'sub(/^SHA2-256[[:space:]]*=[[:space:]]*/, "") { print $1; exit }' /tmp/xray.dgst) && \
      echo "$XRAY_SHA  /tmp/xray.zip" | sha256sum -c - && \
      unzip -q /tmp/xray.zip -d /tmp/xray && \
      cp /tmp/xray/xray /tmp/xray/geoip.dat /tmp/xray/geosite.dat /tmp/s-ui-bin/ && \
      chmod 755 /tmp/s-ui-bin/xray; \
    else \
      mkdir -p /tmp/s-ui-bin; \
    fi

COPY backend/go.mod backend/go.sum ./
RUN go mod download
COPY backend/ ./
RUN if [ "$TARGETARCH" = "arm" ]; then export GOARM=7; [ "$TARGETVARIANT" = "v6" ] && export GOARM=6; fi; \
    go build -ldflags="-w -s -checklinkname=0 -linkmode external -extldflags '-static'" \
      -tags "with_quic,with_grpc,with_utls,with_acme,with_gvisor,with_naive_outbound,with_musl,with_tailscale" \
      -o /tmp/sui . && \
    CGO_ENABLED=0 go build -trimpath -ldflags="-w -s" -o /tmp/sui-agent ./cmd/sui-agent

FROM alpine
ENV TZ=Asia/Shanghai
ENV SUI_API_LISTEN=0.0.0.0
ENV SUI_API_PORT=2097
WORKDIR /app
RUN apk add --no-cache --upgrade bash tzdata ca-certificates nftables
COPY --from=backend-builder /tmp/sui /tmp/sui-agent /app/
COPY --from=backend-builder /tmp/s-ui-bin/ /app/bin/
COPY entrypoint.sh /app/
RUN chmod +x /app/entrypoint.sh
EXPOSE 2097
ENTRYPOINT ["./entrypoint.sh"]
