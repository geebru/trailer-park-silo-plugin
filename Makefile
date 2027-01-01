# x-release-please-start-version
VERSION ?= 0.4.0
# x-release-please-end
NAME := trailer-park-silo-plugin
REPO := https://github.com/geebru/$(NAME)
LDFLAGS := -s -w -X main.version=$(VERSION)

test:
	go vet ./...
	go test ./...

build:
	CGO_ENABLED=0 GOOS=linux GOARCH=$${GOARCH:-amd64} go build -trimpath -ldflags "$(LDFLAGS)" -o dist/$(NAME)-linux-$${GOARCH:-amd64} .

# Everything a GitHub release carries. Runs on an amd64 Linux machine, because
# the catalog is written from the amd64 binary's own manifest.
release:
	rm -rf dist
	$(MAKE) build GOARCH=amd64
	$(MAKE) build GOARCH=arm64
	dist/$(NAME)-linux-amd64 manifest | go run ./tools/catalog -base $(REPO)/releases/download/v$(VERSION) > dist/repository.json
