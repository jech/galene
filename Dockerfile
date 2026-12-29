FROM golang:1.24-alpine AS build

WORKDIR /src
COPY go.mod go.sum ./
RUN go mod download
COPY . .
RUN CGO_ENABLED=0 go build -trimpath -ldflags='-s -w' -o /galene .

FROM alpine:3.21

RUN apk add --no-cache ca-certificates tzdata \
 && adduser -D -u 1000 galene \
 && mkdir -p /app/groups /app/data /app/recordings \
 && chown -R galene:galene /app

COPY --from=build /galene /app/galene
COPY --chown=galene:galene static /app/static
COPY --chown=galene:galene groups /app/groups

WORKDIR /app
USER galene

EXPOSE 8443/tcp 1194/tcp 1194/udp 10000-10100/udp

# The built-in TURN server advertises an address unreachable across the
# Docker bridge, so keep ICE on host candidates.
CMD ["/app/galene", "-http", ":8443", "-udp-range", "10000-10100", "-turn", ""]
