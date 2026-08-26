.PHONY: build, test

build:
	go build -o xmonitor cmd/xmonitor/main.go

test:
	go test -v -race ./tests/...

fmt:
	go fmt ./...
