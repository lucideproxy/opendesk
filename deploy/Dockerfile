FROM oven/bun:1.4.4-alpine AS build
WORKDIR /src
COPY . .
RUN bun install --frozen-lockfile --filter @dididesk/dashboard --filter @dididesk/selfhost
RUN bun run --filter @dididesk/dashboard build
RUN bun build server/selfhost/src/index.ts --compile --minify --outfile /out/dididesk

FROM alpine:3.24
RUN apk add --no-cache libgcc libstdc++ \
    && adduser -D -H -u 10001 dididesk \
    && install -d -o dididesk -g dididesk /data
COPY --from=build /out/dididesk /usr/local/bin/dididesk
COPY --from=build /src/server/core/drizzle /app/migrations
COPY --from=build /src/client/dashboard/dist /app/dashboard
ENV HOST=0.0.0.0 \
    PORT=8080 \
    DIDIDESK_DATABASE=/data/dididesk.sqlite \
    DIDIDESK_DASHBOARD_DIR=/app/dashboard \
    DIDIDESK_MIGRATIONS_DIR=/app/migrations
USER dididesk
WORKDIR /data
VOLUME /data
EXPOSE 8080
HEALTHCHECK --interval=30s --timeout=3s --start-period=20s --start-interval=1s \
    CMD wget -q -O /dev/null "http://127.0.0.1:$PORT/api/health" || exit 1
ENTRYPOINT ["/usr/local/bin/dididesk"]
