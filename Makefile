GO ?= go
BUILD = $(GO) build -trimpath -buildvcs=false -ldflags="-s -w"

.PHONY: build test preview check bundle catalog install-hooks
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

catalog:
	mkdir -p dist
	CGO_ENABLED=0 GOOS=linux GOARCH=amd64 $(BUILD) -o dist/foothold-linux-amd64 ./cmd/foothold
	CGO_ENABLED=0 GOOS=linux GOARCH=arm64 $(BUILD) -o dist/foothold-linux-arm64 ./cmd/foothold

bundle: build catalog
	sh scripts/bundle.sh "$(GO)"

install-hooks:
	node scripts/guard-push.cjs --install

preview:
	$(GO) run ./cmd/foothold preview
