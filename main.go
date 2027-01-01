// Command silo-plugin-trailer-park is a Silo admin page for Trailer Park:
// it lists titles with and without trailers, and starts grabs and replacements. Trailer Park does all
// the work; this only forwards a few of its API calls.
package main

import (
	"context"
	_ "embed"

	pluginv1 "github.com/Silo-Server/silo-plugin-sdk/pkg/pluginproto/silo/plugin/v1"
	sdkruntime "github.com/Silo-Server/silo-plugin-sdk/pkg/pluginsdk/runtime"
)

//go:embed manifest.json
var manifestJSON []byte

//go:embed page.html
var pageHTML []byte

// version is overridden at build time with -ldflags "-X main.version=1.2.3".
var version = "0.2.0" // x-release-please-version

func main() {
	p := newProxy()
	sdkruntime.ServeManifestWithOptions(manifestJSON, version,
		sdkruntime.CapabilityServers{HttpRoutes: p},
		sdkruntime.WithConfigure(func(_ context.Context, entries []*pluginv1.ConfigEntry) error {
			return p.configure(entries)
		}),
	)
}
