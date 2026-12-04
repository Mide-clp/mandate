# The Mandate core: API, checks and replay. Built from the repository root
# (compose.yaml), because core/go.mod replaces the platform module with
# ../platform:
#   docker build -f core/Dockerfile .
# Pin the bases by digest before release.

# The web app (web/, SvelteKit): a static single-page build the core serves.
# @platform/ui is read from source (platform/ui/src), so it is copied too.
FROM node:22-alpine AS web
WORKDIR /src
COPY web/package.json web/package-lock.json ./web/
RUN cd web && npm ci --no-audit --no-fund
COPY platform/ui/src ./platform/ui/src
COPY web ./web
# svelte-kit sync first writes .svelte-kit/tsconfig.json, which tsconfig extends.
RUN cd web && npx svelte-kit sync && npm run build

FROM golang:1.26-alpine AS build
WORKDIR /src
COPY platform/go.mod platform/go.sum ./platform/
COPY core/go.mod core/go.sum ./core/
RUN cd core && go mod download
COPY platform/go ./platform/go
COPY platform/migrations ./platform/migrations
# The fixtures, made readable by the nonroot user whatever the host's umask
# was when they were checked out (a 600 file stopped the sample story).
COPY fixtures /fixtures
RUN chmod -R a+rX /fixtures
COPY core ./core
RUN cd core && CGO_ENABLED=0 go build -trimpath -ldflags="-s -w" -o /out/mandate ./cmd/mandate

FROM gcr.io/distroless/static-debian12:nonroot
WORKDIR /app
COPY --from=build /out/mandate /app/mandate
# The built web app: HTML, scripts, styles and fonts only; nothing secret.
COPY --from=web /src/web/build /app/web
# Synthetic (and, once made, recorded) fixtures for replay mode. They hold no
# keys and no real wallet addresses (make check scans them).
COPY --from=build /fixtures ./fixtures
USER nonroot:nonroot
EXPOSE 8803
ENTRYPOINT ["/app/mandate"]
