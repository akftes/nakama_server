.PHONY: help build test lint clean docker-up docker-down docker-logs

GOOS   ?= linux
GOARCH ?= amd64

help:
	@echo "Targets:"
	@echo "  build        Build backgammon.so for Nakama"
	@echo "  test         Run unit tests with race detector"
	@echo "  lint         Run golangci-lint"
	@echo "  clean        Remove build artifacts"
	@echo "  docker-up    Start Nakama + Postgres"
	@echo "  docker-down  Stop stack"
	@echo "  docker-logs  Follow Nakama logs"

build:
	GOOS=$(GOOS) GOARCH=$(GOARCH) CGO_ENABLED=1 \
		go build -trimpath -buildmode=plugin -o backgammon.so .
	@echo "✅ Built backgammon.so"

test:
	go test -race -cover ./internal/...

lint:
	golangci-lint run ./...

clean:
	rm -f backgammon.so coverage.txt coverage.html

docker-up:
	docker compose up -d
	docker compose logs -f nakama

docker-down:
	docker compose down

docker-logs:
	docker compose logs -f nakama
