FROM oven/bun:1.4.4-alpine AS build
WORKDIR /src
COPY . .
RUN bun install --frozen-lockfile --filter @opendesk/dashboard --filter @opendesk/selfhost
RUN bun run --filter @opendesk/dashboard build
RUN bun build server/selfhost/src/index.ts --compile --minify --outfile /out/opendesk

FROM alpine:3.24
RUN apk add --no-cache libgcc libstdc++ \
    && adduser -D -H -u 10001 opendesk \
    && install -d -o opendesk -g opendesk /data \
    && install -d /app/branding
COPY --from=build /out/opendesk /usr/local/bin/opendesk
COPY --from=build /src/server/core/drizzle /app/migrations
COPY --from=build /src/client/dashboard/dist /app/dashboard
ENV HOST=0.0.0.0 \
    PORT=8080 \
    OPENDESK_DATABASE=/data/opendesk.sqlite \
    OPENDESK_DASHBOARD_DIR=/app/dashboard \
    OPENDESK_BRANDING_DIR=/app/branding \
    OPENDESK_MIGRATIONS_DIR=/app/migrations
USER opendesk
WORKDIR /data
VOLUME /data
EXPOSE 8080
HEALTHCHECK --interval=30s --timeout=3s --start-period=20s --start-interval=1s \
    CMD wget -q -O /dev/null "http://127.0.0.1:$PORT/api/health" || exit 1
ENTRYPOINT ["/usr/local/bin/opendesk"]
