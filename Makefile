SHELL := /bin/sh
APP := xkcd-ranker
VERSION ?= 0.1.0-dev
ARCH ?= amd64
LDFLAGS := -s -w -X main.version=$(VERSION)

.PHONY: build build-linux-amd64 build-linux-arm64 release test fmt vet dev run migrate fetch stats deploy clean

config.json:
	@test -f config.json || cp config.example.json config.json

build:
	mkdir -p dist
	go build -trimpath -ldflags "$(LDFLAGS)" -o dist/$(APP) ./cmd/$(APP)

build-linux-amd64:
	mkdir -p dist
	GOOS=linux GOARCH=amd64 CGO_ENABLED=0 go build -trimpath -ldflags "$(LDFLAGS)" -o dist/$(APP) ./cmd/$(APP)

build-linux-arm64:
	mkdir -p dist
	GOOS=linux GOARCH=arm64 CGO_ENABLED=0 go build -trimpath -ldflags "$(LDFLAGS)" -o dist/$(APP) ./cmd/$(APP)

release: build-linux-arm64 build-linux-amd64

test:
	go test ./...

fmt:
	go fmt ./...

vet:
	go vet ./...

dev: config.json
	go run ./cmd/$(APP) serve -config config.json

run: dev

migrate: config.json
	go run ./cmd/$(APP) migrate -config config.json

fetch: config.json
	go run ./cmd/$(APP) fetch -config config.json

stats: config.json
	go run ./cmd/$(APP) stats -config config.json

deploy:
	@if [ -z "$(HOST)" ]; then \
		echo "usage: make deploy HOST=user@server [ARCH=amd64|arm64]"; \
		exit 1; \
	fi
	$(MAKE) build-linux-$(ARCH)
	rsync -az dist/$(APP) $(HOST):/tmp/xkcd-ranker-deploy/
	rsync -az --delete web/ $(HOST):/tmp/xkcd-ranker-deploy/web/
	rsync -az --delete deploy/ $(HOST):/tmp/xkcd-ranker-deploy/deploy/
	ssh -t $(HOST) 'sudo /tmp/xkcd-ranker-deploy/deploy/install.sh /tmp/xkcd-ranker-deploy'

clean:
	rm -rf dist
