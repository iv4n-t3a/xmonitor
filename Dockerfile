# Build
FROM --platform=$BUILDPLATFORM golang:1.27-alpine AS build
WORKDIR /src

COPY . .

RUN go mod download

ARG TARGETOS TARGETARCH
RUN CGO_ENABLED=0 GOOS=$TARGETOS GOARCH=$TARGETARCH go build -o /out/xmonitor ./cmd/xmonitor

# Runtime
FROM alpine:3.22

COPY docker-entrypoint.sh .
COPY --from=build /out/xmonitor /usr/local/bin/xmonitor

EXPOSE 9102
ENTRYPOINT ["./docker-entrypoint.sh"]
