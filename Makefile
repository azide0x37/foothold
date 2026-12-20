GO ?= go
BUILD = $(GO) build -trimpath -buildvcs=false -ldflags="-s -w"

.PHONY: build test preview check bundle
build:
	mkdir -p dist
	CGO_ENABLED=0 $(BUILD) -o dist/foothold ./cmd/foothold
	CGO_ENABLED=0 GOOS=linux GOARCH=arm GOARM=6 $(BUILD) -o dist/footholdd-armv6 ./cmd/footholdd
	CGO_ENABLED=0 GOOS=linux GOARCH=arm64 $(BUILD) -o dist/footholdd-arm64 ./cmd/footholdd

test:
	$(GO) test -race ./...

check: test
	$(GO) vet ./...
	$(GO) mod verify
	test -z "$$(gofmt -l cmd internal)"

bundle: build
	sh scripts/bundle.sh "$(GO)"

preview:
	$(GO) run ./cmd/foothold preview
