FROM golang:1.26.12-trixie@sha256:b2c8c53becd3d01a624909c470eb30447fd04bbdd6785b24dfc6ec9842f73045 AS builder

ENV CGO_CFLAGS="-O -D__BLST_PORTABLE__"
ENV CGO_CFLAGS_ALLOW="-O -D__BLST_PORTABLE__"

ENV GOPRIVATE=github.com/mocachain
ENV GOPROXY=https://proxy.golang.org,direct
ENV GONOSUMDB=github.com/mocachain/*
ENV GONOSUMCHECK=github.com/mocachain/*

ARG GITHUB_TOKEN
RUN git config --global url."https://${GITHUB_TOKEN}:@github.com/".insteadOf "https://github.com/"

WORKDIR /workspace

COPY go.mod go.sum ./
RUN --mount=type=cache,target=/go/pkg/mod \
    go mod download

COPY . .
RUN --mount=type=cache,target=/go/pkg/mod \
    --mount=type=cache,target=/root/.cache/go-build \
    make build


FROM golang:1.26.12-trixie@sha256:b2c8c53becd3d01a624909c470eb30447fd04bbdd6785b24dfc6ec9842f73045
RUN apt-get update -y && apt-get install -y --no-install-recommends ca-certificates jq && rm -rf /var/lib/apt/lists/*

COPY --from=builder /workspace/build/mocad /usr/local/bin/mocad

WORKDIR /root

RUN --mount=type=cache,target=/go/pkg/mod \
    --mount=type=cache,target=/root/.cache/go-build \
    # tracks cosmos-sdk release/v0.55.x: the v1.7.1 tag pins bytedance/sonic
    # v1.12.8, which linknames a private encoding/json symbol that no longer
    # exists in the Go this image builds with, so the link step fails.
    go install cosmossdk.io/tools/cosmovisor/cmd/cosmovisor@v1.7.2-0.20260804105140-2086680ff8b0

# Environment variables for Cosmovisor
ENV DAEMON_NAME=mocad
ENV DAEMON_HOME=/root/.mocad
ENV DAEMON_ALLOW_DOWNLOAD_BINARIES=true
ENV DAEMON_RESTART_AFTER_UPGRADE=true
ENV DAEMON_POLL_INTERVAL=1s

# Copy entrypoint script
# This script will automatically copy the genesis binary to the daemon home
# directory if it doesn't exist.
COPY cosmovisor-entrypoint.sh /entrypoint.sh
RUN chmod +x /entrypoint.sh

ENTRYPOINT ["/entrypoint.sh"]
CMD ["cosmovisor"]
