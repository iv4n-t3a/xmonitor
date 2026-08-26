# Build
FROM golang:latest AS build
WORKDIR /src

COPY . .

RUN go mod download

RUN CGO_ENABLED=0 go build -trimpath -ldflags="-s -w" -o /out/xmonitor ./cmd/xmonitor \
    && apk add --no-cache libcap \
    && setcap cap_net_raw+ep /out/xmonitor

# Runtime
FROM alpine:3.22
RUN apk add --no-cache ca-certificates \
    && adduser -D -u 10001 -s /sbin/nologin xmonitor

COPY --from=build /out/xmonitor /usr/local/bin/xmonitor

USER xmonitor
EXPOSE 9102
ENTRYPOINT ["xmonitor"]
