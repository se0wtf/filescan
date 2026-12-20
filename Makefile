SHELL := /bin/sh
export PATH := $(PATH):/usr/local/go/bin
# Some Linux hosts mount /tmp noexec. Keep Go test binaries on the worktree volume.
export GOTMPDIR := $(CURDIR)/bin/.tmp

.PHONY: all setup web build arm64 test lint e2e docker-test benchmark check
all: build

setup:
	mkdir -p bin/.tmp
	go mod download
	npm --prefix web ci

web: web/node_modules/.package-lock.json
	npm --prefix web run build

web/node_modules/.package-lock.json: web/package.json web/package-lock.json
	npm --prefix web ci

build: web
	mkdir -p bin/.tmp
	CGO_ENABLED=0 go build -trimpath -o bin/filescan ./cmd/filescan

arm64: web
	mkdir -p bin/.tmp
	GOOS=linux GOARCH=arm64 CGO_ENABLED=0 go build -trimpath -o bin/filescan-arm64 ./cmd/filescan

darwin-arm64: web
	mkdir -p bin/.tmp
	GOOS=darwin GOARCH=arm64 CGO_ENABLED=0 go build -trimpath -o bin/filescan-darwin-arm64 ./cmd/filescan

test: build
	mkdir -p bin/.tmp
	go test -race ./...
	python3 tests/install.py
	python3 -B tests/cli.py
	python3 tests/scan.py
	python3 -B tests/contention.py
	python3 -B tests/history.py
	python3 -B tests/transfer.py
	python3 -B tests/linking.py
	python3 -B tests/linking_pty.py
	python3 -B tests/upgrade.py ./bin/filescan
	python3 -B tests/delivery.py
	python3 -B tests/comparison.py
	python3 -B tests/exploration.py
	python3 -B tests/s3.py
	python3 tests/history_storage.py
	npm --prefix web test

lint: web
	mkdir -p bin/.tmp
	test -z "$$(gofmt -l cmd internal web/embed.go)"
	go vet ./...
	cd web && npx prettier --check src e2e playwright.config.ts
	npm --prefix web run lint

e2e: build
	npm --prefix web run e2e

docker-test: build
	CGO_ENABLED=0 go test -c -trimpath -o bin/s3-audit ./internal/objectstore
	sh tests/docker/run.sh

benchmark:
	mkdir -p bin/.tmp
	go run ./cmd/sqlitebench -rows 10000000

check: lint test e2e docker-test

.PHONY: package release-test
package: build arm64 darwin-arm64
	mkdir -p bin/amd64 bin/arm64 bin/darwin-arm64
	install -m755 bin/filescan bin/amd64/filescan
	install -m755 bin/filescan-arm64 bin/arm64/filescan
	install -m755 bin/filescan-darwin-arm64 bin/darwin-arm64/filescan
	for arch in amd64 arm64; do \
		cp packaging/Dockerfile packaging/compose.yaml packaging/.dockerignore docs/install.md bin/$$arch/ && \
		tar -czf bin/filescan-linux-$$arch.tar.gz -C bin/$$arch filescan Dockerfile compose.yaml .dockerignore install.md || exit 1; \
	done
	cp docs/install.md docs/macos-first-launch.md bin/darwin-arm64/ && \
	tar -czf bin/filescan-darwin-arm64.tar.gz -C bin/darwin-arm64 filescan install.md macos-first-launch.md

release-test: package
	bash tests/image-tag.sh
	bash tests/publish.sh
	bash tests/ghcr-compose.sh
	sh tests/package.sh
