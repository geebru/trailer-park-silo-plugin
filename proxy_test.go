package main

import (
	"context"
	"io"
	"net/http"
	"net/http/httptest"
	"slices"
	"testing"

	pluginv1 "github.com/Silo-Server/silo-plugin-sdk/pkg/pluginproto/silo/plugin/v1"
	publicmanifest "github.com/Silo-Server/silo-plugin-sdk/pkg/pluginsdk/manifest"
	"google.golang.org/protobuf/types/known/structpb"
)

func request(role, method, path string) *pluginv1.HandleHTTPRequest {
	return &pluginv1.HandleHTTPRequest{Method: method, Path: path, Headers: map[string]string{
		"X-Silo-User-Id": "1", "X-Silo-User-Role": role, "content-type": "application/json",
	}}
}

func TestManifestLoads(t *testing.T) {
	if _, err := publicmanifest.LoadWithChecksum(manifestJSON, version); err != nil {
		t.Fatal(err)
	}
}

func TestOnlyAllowedCallsReachTrailerPark(t *testing.T) {
	var seen []string
	upstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		body, _ := io.ReadAll(r.Body)
		seen = append(seen, r.Method+" "+r.URL.RequestURI()+" "+string(body))
		_, _ = w.Write([]byte(`{}`))
	}))
	defer upstream.Close()

	p := newProxy()
	value, _ := structpb.NewStruct(map[string]any{"url": upstream.URL + "/"})
	_ = p.configure([]*pluginv1.ConfigEntry{{Key: "trailer_park", Value: value}})

	call := func(req *pluginv1.HandleHTTPRequest) int32 {
		res, err := p.Handle(context.Background(), req)
		if err != nil {
			t.Fatal(err)
		}
		return res.GetStatusCode()
	}

	refused := []*pluginv1.HandleHTTPRequest{
		request("user", "GET", "/api/items"),
		request("user", "POST", "/api/grab/radarr-main/1"),
		request("admin", "GET", "/api/settings"),
		request("admin", "POST", "/api/grab/../1"),
		request("admin", "GET", "/api/jobs/a/cancel"),
		request("user", "POST", "/api/replace/radarr-main/1"),
		request("admin", "GET", "/api/replace/radarr-main/1"),
		request("admin", "POST", "/api/detail/radarr-main/1"),
		request("admin", "POST", "/api/delete/radarr-main/1"),
		request("admin", "POST", "/api/force/radarr-main/1"), // no video
	}
	for _, req := range refused {
		if status := call(req); status < 400 {
			t.Errorf("%s %s = %d, want refused", req.Method, req.Path, status)
		}
	}
	form := request("admin", "POST", "/api/grab/radarr-main/1")
	form.Headers["content-type"] = "text/plain"
	if status := call(form); status != http.StatusUnsupportedMediaType {
		t.Errorf("non-JSON grab = %d", status)
	}
	if len(seen) != 0 {
		t.Fatalf("refused calls reached Trailer Park: %v", seen)
	}

	items := request("admin", "GET", "/api/items")
	items.Query, _ = structpb.NewStruct(map[string]any{"type": "series", "status": "present", "q": "a&b"})
	call(items)
	call(request("admin", "POST", "/api/grab/radarr-main/7"))
	call(request("admin", "GET", "/api/detail/radarr-main/7"))
	call(request("admin", "POST", "/api/replace/radarr-main/7"))
	force := request("admin", "POST", "/api/force/radarr-main/7")
	force.Body = []byte(`{"video":"dQw4w9WgXcQ","extra":true}`)
	call(force)
	want := []string{
		"GET /api/items?page=1&per_page=50&q=a%26b&status=present&type=series ",
		"POST /api/items/radarr-main/7/grab {}",
		"GET /api/items/radarr-main/7 ",
		"POST /api/items/radarr-main/7/grab {\"replace\":true}",
		"POST /api/items/radarr-main/7/force {\"video\":\"dQw4w9WgXcQ\"}",
	}
	if !slices.Equal(seen, want) {
		t.Fatalf("got %q, want %q", seen, want)
	}
}

// Silo refuses an upload whose manifest names no platform.
func TestManifestNamesAPlatform(t *testing.T) {
	m, err := publicmanifest.LoadWithChecksum(manifestJSON, version)
	if err != nil {
		t.Fatal(err)
	}
	if len(m.GetSupportedPlatforms()) == 0 || m.GetChecksum() == "" {
		t.Fatal("manifest needs supported_platforms and a checksum")
	}
}
