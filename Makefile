.PHONY: build run test lint clean

BINARY=bin/gateway

build:
	go build -o $(BINARY) ./cmd/gateway

run:
	go run ./cmd/gateway

test:
	go test ./... -count=1

test-cover:
	go test ./... -coverprofile=coverage.out && go tool cover -html=coverage.out -o coverage.html

lint:
	golangci-lint run ./...

clean:
	rm -rf bin/ coverage.out coverage.html

docker-build:
	docker build -f docker/Dockerfile -t go-api-gateway .

docker-run:
	docker run --env-file .env -p 8080:8080 go-api-gateway
