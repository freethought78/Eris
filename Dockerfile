FROM node:24-alpine AS renderer
WORKDIR /app
RUN mkdir /web-dist && chown node:node /app /web-dist
COPY app/package*.json ./
USER node
RUN npm ci --ignore-scripts --no-audit --no-fund
COPY app/vite.config.js ./
COPY app/build/icon.svg ./build/icon.svg
COPY app/src ./src
CMD ["./node_modules/.bin/vite", "build", "--mode", "browser"]

FROM renderer AS browser-build
RUN ./node_modules/.bin/vite build --mode browser

FROM golang:1.26.5-alpine AS server-build
WORKDIR /src
COPY server/go.mod server/go.sum ./
RUN go mod download
COPY server/*.go ./
RUN --mount=type=cache,target=/root/.cache/go-build \
    CGO_ENABLED=0 go build -trimpath -o /out/eris-server .

# Keep this version in sync with tools/livekit-version.
FROM livekit/livekit-server:v1.13.11 AS livekit

FROM alpine:3.23 AS server
RUN addgroup -g 10001 eris && adduser -D -H -u 10001 -G eris eris \
    && mkdir /var/lib/eris && chown eris:eris /var/lib/eris
COPY --from=server-build /out/eris-server /usr/local/bin/eris-server
COPY --from=livekit /livekit-server /usr/local/bin/livekit-server
COPY --from=browser-build /web-dist /web-dist
USER eris
ENTRYPOINT ["/usr/local/bin/eris-server"]
