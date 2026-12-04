# The daily collection on its own (compose service "collector", profile
# collect): Go only, no web build, its own image so building it never
# touches the core's. Built from the repository root:
#   docker build -f core/collect.Dockerfile .
FROM golang:1.26-alpine AS build
WORKDIR /src
COPY platform/go.mod platform/go.sum ./platform/
COPY core/go.mod core/go.sum ./core/
RUN cd core && go mod download
COPY platform/go ./platform/go
COPY platform/migrations ./platform/migrations
COPY core ./core
RUN cd core && CGO_ENABLED=0 go build -trimpath -ldflags="-s -w" -o /out/collect ./cmd/collect

FROM gcr.io/distroless/static-debian12:nonroot
COPY --from=build /out/collect /app/collect
USER nonroot:nonroot
ENTRYPOINT ["/app/collect"]
