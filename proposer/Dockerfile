# The proposer: builds unsigned Squads filings and reads proposal status.
# Holds no key. Listens on 7070 inside the compose network only.
# Pin the base by digest in compose/CI (node:22-slim@sha256:...) before release.
FROM node:22-slim AS build
WORKDIR /app
COPY package.json package-lock.json ./
# --ignore-scripts: no dependency install hooks run (bigint-buffer then uses
# its pure JS path).
RUN npm ci --ignore-scripts
COPY tsconfig.json ./
COPY src ./src
COPY test ./test
RUN npx tsc -p tsconfig.json && node --test 'dist/test/*.test.js' && npm prune --omit=dev --ignore-scripts

FROM node:22-slim
ENV NODE_ENV=production
WORKDIR /app
COPY --from=build --chown=root:root /app/node_modules ./node_modules
COPY --from=build --chown=root:root /app/dist/src ./dist/src
COPY --from=build --chown=root:root /app/package.json ./
# The base image's unprivileged user (uid 1000); the app files stay root-owned
# and read-only to it.
USER node
EXPOSE 7070
HEALTHCHECK --interval=30s --timeout=3s --retries=3 CMD ["node", "-e", "require('http').get('http://127.0.0.1:7070/healthz', r => process.exit(r.statusCode === 200 ? 0 : 1)).on('error', () => process.exit(1))"]
CMD ["node", "dist/src/server.js"]
