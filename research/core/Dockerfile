# The research core: migrations, the HTTP API and the scheduler, in one
# static binary. Built from the repository root (compose.yaml, service
# research-core), because research/core/go.mod replaces the platform module
# with ../platform:
#   docker build -f research/core/Dockerfile .
# The console is not part of this image; the API answers without it.

FROM golang:1.25-alpine AS build
WORKDIR /src/research/core
COPY research/platform/go.mod research/platform/go.sum /src/research/platform/
COPY research/core/go.mod research/core/go.sum ./
RUN go mod download
COPY research/platform/go /src/research/platform/go
COPY research/platform/migrations /src/research/platform/migrations
COPY research/core/ .
RUN CGO_ENABLED=0 go build -trimpath -ldflags="-s -w" -o /core ./cmd/core

# Distroless runtime, user nonroot (65532).
FROM gcr.io/distroless/static-debian12:nonroot
COPY --from=build /core /core
USER nonroot:nonroot
ENTRYPOINT ["/core"]
