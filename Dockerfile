# syntax=docker/dockerfile:1

# Build stages run on the build host and cross-compile to the target platform,
# so an arm64 host does not produce an amd64 binary (or vice versa).

FROM --platform=$BUILDPLATFORM golang:1.27.5-alpine AS builder
WORKDIR /build

COPY go.mod go.sum ./
RUN --mount=type=cache,target=/go/pkg/mod \
    go mod download

COPY . .

ARG TARGETOS
ARG TARGETARCH

RUN --mount=type=cache,target=/go/pkg/mod \
    --mount=type=cache,target=/root/.cache/go-build \
    CGO_ENABLED=0 GOOS=${TARGETOS:-linux} GOARCH=${TARGETARCH} \
    go build -trimpath -ldflags="-s -w" -o /build/edge ./cmd/edge && \
    CGO_ENABLED=0 GOOS=${TARGETOS:-linux} GOARCH=${TARGETARCH} \
    go build -trimpath -ldflags="-s -w" -o /build/origin ./cmd/origin

FROM gcr.io/distroless/static-debian13:nonroot

WORKDIR /

COPY --from=builder /build/edge /edge
COPY --from=builder /build/origin /origin

EXPOSE 8080 9090

HEALTHCHECK --interval=30s --timeout=3s --start-period=5s --retries=3 \
    CMD ["/edge", "--healthcheck"]

USER nonroot:nonroot

ENTRYPOINT ["/edge"]
