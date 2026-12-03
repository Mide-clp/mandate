# The Mandate core: API, checks and replay. Built from the repository root
# (compose.yaml), because core/go.mod replaces the platform module with
# ../platform:
#   docker build -f core/Dockerfile .
# Pin both bases by digest before release.
FROM golang:1.25-alpine AS build
WORKDIR /src
COPY platform/go.mod platform/go.sum ./platform/
COPY core/go.mod core/go.sum ./core/
RUN cd core && go mod download
COPY platform/go ./platform/go
COPY platform/migrations ./platform/migrations
COPY core ./core
RUN cd core && CGO_ENABLED=0 go build -trimpath -ldflags="-s -w" -o /out/mandate ./cmd/mandate

FROM gcr.io/distroless/static-debian12:nonroot
WORKDIR /app
COPY --from=build /out/mandate /app/mandate
# Synthetic (and, once made, recorded) fixtures for replay mode. They hold no
# keys and no real wallet addresses (make check scans them).
COPY fixtures ./fixtures
USER nonroot:nonroot
EXPOSE 8803
ENTRYPOINT ["/app/mandate"]
