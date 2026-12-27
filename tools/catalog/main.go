// Command catalog writes repository.json, the plugin catalog that Silo reads.
// It takes the built plugin's `manifest` output on stdin.
//
//	plugin manifest | go run ./tools/catalog -dist dist -base <download URL>
package main

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"flag"
	"io"
	"log"
	"os"
	"path/filepath"

	pluginv1 "github.com/Silo-Server/silo-plugin-sdk/pkg/pluginproto/silo/plugin/v1"
	"google.golang.org/protobuf/encoding/protojson"
)

type binary struct {
	URL      string `json:"url"`
	Checksum string `json:"checksum"`
}

type plugin struct {
	// Silo decodes this with encoding/json, not protojson, so it is written
	// the same way.
	Manifest *pluginv1.PluginManifest `json:"manifest"`
	RepoURL  string                   `json:"repo_url"`
	Binaries map[string]binary        `json:"binaries"`
}

func main() {
	dist := flag.String("dist", "dist", "directory holding the built binaries")
	base := flag.String("base", "", "URL the binaries are downloaded from")
	repo := flag.String("repo", "https://github.com/geebru/trailer-park-silo-plugin", "source repository")
	name := flag.String("name", "trailer-park-silo-plugin", "binary name without the platform")
	flag.Parse()
	if *base == "" {
		log.Fatal("-base is required")
	}

	raw, err := io.ReadAll(os.Stdin)
	if err != nil {
		log.Fatal(err)
	}
	manifest := &pluginv1.PluginManifest{}
	if err := protojson.Unmarshal(raw, manifest); err != nil {
		log.Fatalf("read manifest: %v", err)
	}

	p := plugin{Manifest: manifest, RepoURL: *repo, Binaries: map[string]binary{}}
	for _, platform := range manifest.GetSupportedPlatforms() {
		file := *name + "-" + platform.GetOs() + "-" + platform.GetArch()
		data, err := os.ReadFile(filepath.Join(*dist, file))
		if err != nil {
			log.Fatal(err)
		}
		sum := sha256.Sum256(data)
		p.Binaries[platform.GetOs()+"/"+platform.GetArch()] = binary{URL: *base + "/" + file, Checksum: hex.EncodeToString(sum[:])}
	}

	out := json.NewEncoder(os.Stdout)
	out.SetIndent("", "  ")
	if err := out.Encode(map[string]any{"plugins": []plugin{p}}); err != nil {
		log.Fatal(err)
	}
}
