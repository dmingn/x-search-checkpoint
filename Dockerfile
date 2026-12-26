FROM --platform=$BUILDPLATFORM golang:1.27-alpine AS build

WORKDIR /src

COPY go.mod go.sum ./
RUN go mod download
COPY cmd ./cmd
COPY internal ./internal

ARG TARGETOS
ARG TARGETARCH
ARG VERSION=devel
RUN --mount=type=cache,id=gomod-$TARGETARCH,target=/go/pkg/mod \
    --mount=type=cache,id=gobuild-$TARGETARCH,target=/root/.cache/go-build \
    CGO_ENABLED=0 GOOS=$TARGETOS GOARCH=$TARGETARCH go build -trimpath \
    -ldflags="-s -w -X github.com/dmingn/x-search-checkpoint/internal/version.version=${VERSION}" \
    -o /out/x-search-checkpoint ./cmd/x-search-checkpoint \
    && mkdir -p /out/data \
    && touch /out/data/.keep

FROM gcr.io/distroless/static-debian12:nonroot

COPY --from=build /out/x-search-checkpoint /x-search-checkpoint
# A new volume mounted here is seeded from this directory, including its owner.
COPY --from=build --chown=65532:65532 /out/data /data

ENV LISTEN_ADDR=0.0.0.0:8080
ENV DATA_PATH=/data/checkpoints.db
ENV IMPORT_JSON_PATH=/data/checkpoints.json

EXPOSE 8080

ENTRYPOINT ["/x-search-checkpoint"]
