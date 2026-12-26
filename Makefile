.PHONY: help build-web build-hub build-agent build test test-go tidy

VERSION ?= 0.8.8
LDFLAGS := -s -w -X main.version=$(VERSION)

help:
	@echo "Cibles disponibles : build-web, build-hub, build-agent, build, test, tidy"

build-web:
	cd web && npm ci && npm run build
	rm -rf hub/web/dist && mkdir -p hub/web/dist
	cp -r web/dist/. hub/web/dist/

build-hub: build-web
	cd hub && CGO_ENABLED=0 go build -ldflags "$(LDFLAGS)" -o ../bin/moenito-hub ./cmd/hub

build-agent:
	cd agent && CGO_ENABLED=0 go build -ldflags "$(LDFLAGS)" -o ../bin/moenito-agent ./cmd/agent

build: build-hub build-agent

test-go:
	cd shared && go test ./...
	cd agent && go test ./...
	cd hub && go test ./...

test: test-go
	cd web && npm run build

tidy:
	cd shared && go mod tidy
	cd agent && go mod tidy
	cd hub && go mod tidy
