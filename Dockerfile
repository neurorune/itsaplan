# syntax=docker/dockerfile:1
FROM golang:1.27-alpine AS build
RUN apk add --no-cache ca-certificates tzdata
WORKDIR /src
COPY go.mod go.sum ./
RUN go mod download
COPY . .
RUN CGO_ENABLED=0 GOOS=linux go build -trimpath -ldflags="-s -w" -o /out/itsaplan ./cmd/itsaplan

FROM alpine:3.22
RUN apk add --no-cache ca-certificates tzdata \
    && adduser -D -u 10001 -h /data app \
    && mkdir -p /data/uploads && chown -R app:app /data
COPY --from=build /out/itsaplan /usr/local/bin/itsaplan
USER app
WORKDIR /data
ENV MODE=all \
    ADDR=:8080 \
    DB_PATH=/data/itsaplan.db \
    STORAGE_DIR=/data/uploads
EXPOSE 8080
VOLUME ["/data"]
ENTRYPOINT ["/usr/local/bin/itsaplan"]
