# syntax=docker/dockerfile:1

FROM docker.io/library/node:22-alpine AS spa

WORKDIR /src/fandom/frontend

COPY frontend/package.json frontend/package-lock.json ./
# Prefer the fast, reproducible `npm ci`; self-heal to `npm install` when the lockfile
# can't satisfy this image's platform (e.g. musl-only optional native deps such as
# @rolldown/binding-linux-x64-musl → @emnapi/* that a glibc-generated lock omits).
RUN --mount=type=cache,target=/root/.npm \
    npm ci --cache /root/.npm --prefer-offline --no-audit --no-fund \
    || npm install --cache /root/.npm --prefer-offline --no-audit --no-fund

COPY frontend/index.html frontend/tsconfig*.json frontend/vite.config.ts frontend/playwright.config.ts ./
COPY frontend/src ./src
COPY Костя/assets ./../Костя/assets

RUN npm run build

FROM docker.io/library/golang:1.26.3-alpine AS build

ARG GOPRIVATE=github.com/InsideGallery,github.com/FrogoAI
ENV GOPRIVATE=${GOPRIVATE}

RUN apk add --no-cache ca-certificates git

WORKDIR /src/fandom

COPY go.mod go.sum ./
RUN --mount=type=cache,target=/go/pkg/mod \
    --mount=type=secret,id=netrc,target=/root/.netrc,required=false \
    go mod download

COPY cmd ./cmd
COPY internal ./internal
COPY migrations ./migrations
COPY pkg ./pkg
COPY --from=spa /src/fandom/internal/handlers/dist ./internal/handlers/dist

RUN --mount=type=cache,target=/go/pkg/mod \
    --mount=type=cache,target=/root/.cache/go-build \
    CGO_ENABLED=0 GOOS=linux go build -trimpath -ldflags="-s -w" -o /out/wiki ./cmd/wiki && \
    CGO_ENABLED=0 GOOS=linux go build -trimpath -ldflags="-s -w" -o /out/migrate ./cmd/migrate && \
    CGO_ENABLED=0 GOOS=linux go build -trimpath -ldflags="-s -w" -o /out/import ./cmd/import

FROM docker.io/library/alpine:3.22 AS runtime

RUN apk add --no-cache ca-certificates wget && \
    addgroup -S fandom && \
    adduser -S -G fandom -H -h /app fandom

WORKDIR /app

COPY --from=build /out/wiki /usr/local/bin/wiki
COPY --from=build /out/migrate /usr/local/bin/migrate
COPY --from=build /out/import /usr/local/bin/import
COPY --from=build /src/fandom/migrations ./migrations
# Content vault for `SERVICE=import` (Obsidian-format markdown → wiki pages).
COPY Костя /app/content

ENV SERVICE=wiki \
    APP_ADDR=:8080 \
    APP_MONITOR_ADDR=:8011

EXPOSE 8080 8011

USER fandom

HEALTHCHECK --interval=30s --timeout=3s --start-period=10s --retries=3 \
    CMD wget -qO- http://127.0.0.1:8011/healthz >/dev/null || exit 1

ENTRYPOINT ["/bin/sh", "-c", "exec /usr/local/bin/${SERVICE:-wiki} \"$@\"", "--"]
