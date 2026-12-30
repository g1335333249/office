FROM node:22-bookworm-slim AS ui
WORKDIR /ui
COPY web/package*.json ./
RUN npm ci --no-audit --no-fund
COPY web/ ./
ARG APP_VERSION=0.5.0
RUN VITE_APP_VERSION=$APP_VERSION npm run build

FROM golang:1.25-bookworm AS server
WORKDIR /src
COPY go.mod go.sum ./
RUN go mod download && go mod verify
COPY *.go ./
COPY migrations/ migrations/
ARG APP_VERSION=0.5.0
RUN go test ./... && CGO_ENABLED=0 GOOS=linux go build -mod=readonly -trimpath -ldflags="-s -w -X main.serverVersion=$APP_VERSION" -o /out/lanchat .

FROM debian:bookworm-slim
ARG APP_VERSION=0.5.0
LABEL org.opencontainers.image.version=$APP_VERSION
COPY --from=server /etc/ssl/certs/ca-certificates.crt /etc/ssl/certs/ca-certificates.crt
COPY --from=server /out/lanchat /usr/local/bin/lanchat
COPY --from=ui /ui/dist/ /web/
RUN mkdir -p /data/images && chown -R 10001:10001 /data
USER 10001:10001
EXPOSE 8080
HEALTHCHECK --interval=15s --timeout=5s --start-period=45s --retries=3 CMD ["lanchat","health"]
ENTRYPOINT ["lanchat"]
