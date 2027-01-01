package main

import (
	"context"
	"io"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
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

func configured(t *testing.T, config map[string]any) *proxy {
	t.Helper()
	value, err := structpb.NewStruct(config)
	if err != nil {
		t.Fatal(err)
	}
	p := newProxy()
	if err := p.configure([]*pluginv1.ConfigEntry{{Key: "trailer_park", Value: value}}); err != nil {
		t.Fatal(err)
	}
	return p
}

func handle(t *testing.T, p *proxy, req *pluginv1.HandleHTTPRequest) *pluginv1.HandleHTTPResponse {
	t.Helper()
	res, err := p.Handle(context.Background(), req)
	if err != nil {
		t.Fatal(err)
	}
	return res
}

func TestTokenIsSentOnlyWhenSet(t *testing.T) {
	var seen [][]string
	upstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		seen = append(seen, r.Header.Values("Authorization"))
		_, _ = w.Write([]byte(`{}`))
	}))
	defer upstream.Close()

	for _, token := range []any{nil, "", "  ", " secret-token\n"} {
		config := map[string]any{"url": upstream.URL}
		if token != nil {
			config["api_token"] = token
		}
		p := configured(t, config)
		// Headers from the browser's request to Silo are never passed on.
		req := request("admin", "GET", "/api/items")
		req.Headers["Authorization"] = "Bearer silo-session"
		handle(t, p, req)
		handle(t, p, request("admin", "POST", "/api/grab/radarr-main/1"))
	}
	want := [][]string{nil, nil, nil, nil, nil, nil, {"Bearer secret-token"}, {"Bearer secret-token"}}
	if !slices.EqualFunc(seen, want, slices.Equal[[]string]) {
		t.Fatalf("got %q, want %q", seen, want)
	}
}

func TestUnauthorizedAsksForAToken(t *testing.T) {
	upstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusUnauthorized)
		_, _ = w.Write([]byte(`{"error":{"code":"unauthorized","message":"Log in first."}}`))
	}))
	defer upstream.Close()

	for _, token := range []string{"", "wrong-token"} {
		p := configured(t, map[string]any{"url": upstream.URL, "api_token": token})
		res := handle(t, p, request("admin", "GET", "/api/items"))
		body := string(res.GetBody())
		if res.GetStatusCode() != http.StatusBadGateway || !strings.Contains(body, "API token") {
			t.Errorf("token %q: %d %s", token, res.GetStatusCode(), body)
		}
		if token != "" && strings.Contains(body, token) {
			t.Errorf("token returned to the page: %s", body)
		}
	}
}

func TestRedirectDoesNotCarryTheToken(t *testing.T) {
	elsewhere := httptest.NewServer(http.HandlerFunc(func(http.ResponseWriter, *http.Request) {
		t.Error("redirect was followed")
	}))
	defer elsewhere.Close()
	upstream := httptest.NewServer(http.RedirectHandler(elsewhere.URL, http.StatusTemporaryRedirect))
	defer upstream.Close()

	p := configured(t, map[string]any{"url": upstream.URL, "api_token": "secret-token"})
	handle(t, p, request("admin", "GET", "/api/items"))
}

func TestTokenSkipsAPlainHTTPProxy(t *testing.T) {
	req := httptest.NewRequest("GET", "http://trailer-park:8080/api/items", nil)
	req.Header.Set("Authorization", "Bearer secret-token")
	if via, err := proxyFor(req); via != nil || err != nil {
		t.Fatalf("got %v, %v; want a direct connection", via, err)
	}
}

// The token is stored as a secret, and dropped by Silo if the URL changes.
func TestTokenSettingIsSecret(t *testing.T) {
	m, err := publicmanifest.LoadWithChecksum(manifestJSON, version)
	if err != nil {
		t.Fatal(err)
	}
	schema := m.GetGlobalConfigSchema()[0]
	if !slices.Equal(schema.GetDestinationFields(), []string{"url"}) {
		t.Errorf("destination_fields = %v", schema.GetDestinationFields())
	}
	for _, field := range schema.GetAdminForm().GetFields() {
		if field.GetKey() == "api_token" {
			if !field.GetSecret() || field.GetRequired() ||
				field.GetControl() != pluginv1.AdminFormControl_ADMIN_FORM_CONTROL_PASSWORD {
				t.Errorf("api_token field = %v", field)
			}
			return
		}
	}
	t.Error("no api_token field")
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

// The page runs on Silo's origin and shows titles and file names from outside,
// so it must never build HTML from strings.
func TestPageNeverInsertsHTML(t *testing.T) {
	for _, unsafe := range []string{"innerHTML", "outerHTML", "insertAdjacentHTML", "document.write"} {
		if strings.Contains(string(pageHTML), unsafe) {
			t.Errorf("page.html uses %s", unsafe)
		}
	}
}
