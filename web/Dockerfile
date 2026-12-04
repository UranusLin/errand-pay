# syntax=docker/dockerfile:1
#
# Production build of the Errand dashboard (`next build` + `next start`).
# Build from the REPOSITORY ROOT (next.config.ts reads
# ../contracts/script/deployments/44005.json at build and again at start):
#
#   docker build -f web/Dockerfile -t errand-web .
#
# The context is filtered by web/Dockerfile.dockerignore.
#
# Every value below is baked into the build (the /api rewrite target lives in
# routes-manifest.json; NEXT_PUBLIC_* are inlined into the browser bundle), so
# make one build per environment. None of them is a secret.

ARG NODE_VERSION=26
ARG PNPM_VERSION=12.21.0

FROM node:${NODE_VERSION}-alpine AS deps
ARG PNPM_VERSION
# Node >= 25 ships without corepack.
RUN npm install -g pnpm@${PNPM_VERSION} && npm cache clean --force
WORKDIR /app/web
COPY web/package.json web/pnpm-lock.yaml web/pnpm-workspace.yaml ./
RUN --mount=type=cache,target=/root/.local/share/pnpm/store pnpm install --frozen-lockfile

FROM deps AS build
# API origin behind the same-origin /api rewrite. The default is the errand
# service on the compose network (deploy/compose.yml).
ARG ERRAND_API_URL=http://errand:8080
# Public RPC and factory for the dashboard's independent vault check.
ARG ERRAND_WEB_RPC_URL=https://rpc-test.qday.info
# Empty = the factory from contracts/script/deployments/44005.json.
ARG ERRAND_WEB_FACTORY=
# WalletConnect Cloud project id (public); empty = injected wallets only.
ARG NEXT_PUBLIC_WC_PROJECT_ID=
ENV NEXT_TELEMETRY_DISABLED=1 \
    ERRAND_API_URL=${ERRAND_API_URL} \
    ERRAND_WEB_RPC_URL=${ERRAND_WEB_RPC_URL} \
    NEXT_PUBLIC_WC_PROJECT_ID=${NEXT_PUBLIC_WC_PROJECT_ID}
COPY contracts/script/deployments/44005.json /app/contracts/script/deployments/44005.json
COPY web/ ./
# next.config.ts uses `??`: an empty ERRAND_WEB_FACTORY would override the
# deployments default with "", so it is only exported when set.
RUN if [ -n "${ERRAND_WEB_FACTORY}" ]; then export ERRAND_WEB_FACTORY; else unset ERRAND_WEB_FACTORY; fi && \
    pnpm build && \
    rm -rf .next/cache && \
    pnpm prune --prod --ignore-scripts

FROM node:${NODE_VERSION}-alpine
ARG ERRAND_API_URL=http://errand:8080
ARG ERRAND_WEB_RPC_URL=https://rpc-test.qday.info
ARG NEXT_PUBLIC_WC_PROJECT_ID=
ENV NODE_ENV=production NEXT_TELEMETRY_DISABLED=1 \
    HOSTNAME=0.0.0.0 PORT=3000 \
    ERRAND_API_URL=${ERRAND_API_URL} \
    ERRAND_WEB_RPC_URL=${ERRAND_WEB_RPC_URL} \
    NEXT_PUBLIC_WC_PROJECT_ID=${NEXT_PUBLIC_WC_PROJECT_ID}
WORKDIR /app/web
COPY --from=build /app/contracts/script/deployments/44005.json /app/contracts/script/deployments/44005.json
COPY --from=build --chown=node:node /app/web/package.json /app/web/next.config.ts ./
COPY --from=build --chown=node:node /app/web/public ./public
COPY --from=build --chown=node:node /app/web/node_modules ./node_modules
COPY --from=build --chown=node:node /app/web/.next ./.next
USER node
EXPOSE 3000
CMD ["node", "node_modules/next/dist/bin/next", "start"]
