BINARY_CLIENT=zerogate-client
BINARY_GATEWAY=zerogate-gateway

.PHONY: build run-client run-gateway clean

build:
	CGO_ENABLED=0 GOOS=linux GOARCH=arm64 go build -o bin/$(BINARY_CLIENT) ./cmd/client
	CGO_ENABLED=0 GOOS=linux GOARCH=arm64 go build -o bin/$(BINARY_GATEWAY) ./cmd/gateway

run-client: build
	limactl shell client sudo $(PWD)/bin/$(BINARY_CLIENT)

run-gateway: build
	limactl shell gateway sudo $(PWD)/bin/$(BINARY_GATEWAY)

clean:
	rm -rf bin/
