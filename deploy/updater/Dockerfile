# The in-app update sidecar: a tiny HTTP server that pulls the released image
# and rolls the stack with docker compose. It needs the Docker socket and the
# deploy directory (see the "updater" service in docker-compose.yml), which is
# why it is a separate container: the app image itself stays distroless and
# socket-less.

FROM golang:1.27-alpine AS build
WORKDIR /src
COPY go.mod main.go ./
# Standard library only: no go.sum, no module downloads.
RUN CGO_ENABLED=0 go build -trimpath -ldflags="-s -w" -o /out/updater .

FROM alpine:3.22
# docker-cli-compose brings both `docker` and the compose v2 plugin.
RUN apk add --no-cache docker-cli docker-cli-compose
COPY --from=build /out/updater /usr/local/bin/updater
# Runs as root on purpose: the mounted Docker socket is root-owned.
ENTRYPOINT ["/usr/local/bin/updater"]
