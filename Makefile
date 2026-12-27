VERSION ?= 0.2.0
BINARY := silo-plugin-trailer-park

test:
	go test ./...

# For an ARM server, set GOARCH=arm64 and change supported_platforms in manifest.json.
build:
	CGO_ENABLED=0 GOOS=linux GOARCH=$${GOARCH:-amd64} go build -trimpath -ldflags "-s -w -X main.version=$(VERSION)" -o dist/$(BINARY) .
