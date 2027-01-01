package main

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"regexp"
	"strconv"
	"strings"
	"sync"
	"time"

	pluginv1 "github.com/Silo-Server/silo-plugin-sdk/pkg/pluginproto/silo/plugin/v1"
	"github.com/Silo-Server/silo-plugin-sdk/pkg/pluginsdk/httproute"
)

const (
	defaultURL = "http://trailer-park:8080"
	// Below the gRPC message limit of 4 MiB.
	maxResponse = 2 << 20
)

var (
	jobPath = regexp.MustCompile(`^/api/jobs/([A-Za-z0-9_-]+)$`)
	// An action on one title: what to do, the connection, the item.
	titlePath = regexp.MustCompile(`^/api/(grab|replace|force|detail)/([A-Za-z0-9_-]+)/([0-9]+)$`)
)

type proxy struct {
	pluginv1.UnimplementedHttpRoutesServer
	client *http.Client

	mu    sync.RWMutex
	base  string
	token string // secret: only ever sent to base
}

func newProxy() *proxy {
	transport := http.DefaultTransport.(*http.Transport).Clone()
	transport.Proxy = proxyFor
	return &proxy{
		base: defaultURL,
		client: &http.Client{
			Transport: transport,
			Timeout:   20 * time.Second,
			// A redirect is not followed, so the token stays with the configured URL.
			CheckRedirect: func(*http.Request, []*http.Request) error {
				return http.ErrUseLastResponse
			},
		},
	}
}

// proxyFor follows the environment's proxy settings, except that a token is not
// sent over plain HTTP through a proxy, which could read it.
func proxyFor(req *http.Request) (*url.URL, error) {
	if req.URL.Scheme == "http" && req.Header.Get("Authorization") != "" {
		return nil, nil
	}
	return http.ProxyFromEnvironment(req)
}

func (p *proxy) configure(entries []*pluginv1.ConfigEntry) error {
	base, token := defaultURL, ""
	for _, e := range entries {
		if e.GetKey() != "trailer_park" {
			continue
		}
		if v := strings.TrimSpace(e.GetValue().GetFields()["url"].GetStringValue()); v != "" {
			base = strings.TrimRight(v, "/")
		}
		token = strings.TrimSpace(e.GetValue().GetFields()["api_token"].GetStringValue())
	}
	p.mu.Lock()
	defer p.mu.Unlock()
	p.base, p.token = base, token
	return nil
}

// Handle serves the page and forwards the calls it makes. Anything not
// listed here never reaches Trailer Park: its login is optional, and the API
// token used when it is on opens the whole API.
func (p *proxy) Handle(ctx context.Context, req *pluginv1.HandleHTTPRequest) (*pluginv1.HandleHTTPResponse, error) {
	// Silo already enforces "admin" on every route; this is a second check.
	if viewer, ok := httproute.ViewerOf(req); !ok || !viewer.Admin {
		return fail(http.StatusForbidden, "Admins only."), nil
	}
	method, path := req.GetMethod(), req.GetPath()

	switch {
	case method == http.MethodGet && path == "/admin":
		return respond(http.StatusOK, "text/html; charset=utf-8", pageHTML), nil

	case method == http.MethodGet && path == "/api/items":
		return p.items(ctx, req), nil

	case method == http.MethodGet && jobPath.MatchString(path):
		return p.forward(ctx, http.MethodGet, "/api/jobs/"+jobPath.FindStringSubmatch(path)[1], ""), nil

	case titlePath.MatchString(path):
		m := titlePath.FindStringSubmatch(path)
		return p.title(ctx, req, m[1], "/api/items/"+m[2]+"/"+m[3]), nil
	}
	return fail(http.StatusNotFound, "Not found."), nil
}

// title handles the calls about one movie or show.
func (p *proxy) title(ctx context.Context, req *pluginv1.HandleHTTPRequest, action, item string) *pluginv1.HandleHTTPResponse {
	if action == "detail" {
		if req.GetMethod() != http.MethodGet {
			return fail(http.StatusNotFound, "Not found.")
		}
		return p.forward(ctx, http.MethodGet, item, "")
	}
	if req.GetMethod() != http.MethodPost {
		return fail(http.StatusNotFound, "Not found.")
	}
	// A JSON content type cannot be sent cross-site without a preflight.
	if !strings.HasPrefix(httproute.Header(req, "Content-Type"), "application/json") {
		return fail(http.StatusUnsupportedMediaType, "Send JSON.")
	}
	switch action {
	case "replace":
		return p.forward(ctx, http.MethodPost, item+"/grab", `{"replace":true}`)
	case "force":
		var in struct {
			Video string `json:"video"`
		}
		if err := json.Unmarshal(req.GetBody(), &in); err != nil || in.Video == "" || len(in.Video) > 200 {
			return fail(http.StatusBadRequest, "Enter a YouTube link or ID.")
		}
		// Only the one field is passed on. Trailer Park validates the link.
		body, _ := json.Marshal(in)
		return p.forward(ctx, http.MethodPost, item+"/force", string(body))
	}
	return p.forward(ctx, http.MethodPost, item+"/grab", "{}")
}

func (p *proxy) items(ctx context.Context, req *pluginv1.HandleHTTPRequest) *pluginv1.HandleHTTPResponse {
	in := req.GetQuery().GetFields()
	kind := in["type"].GetStringValue()
	if kind != "series" {
		kind = "movie"
	}
	page, err := strconv.Atoi(in["page"].GetStringValue())
	if err != nil || page < 1 {
		page = 1
	}
	status := in["status"].GetStringValue()
	if status != "present" {
		status = "missing"
	}
	out := url.Values{
		"status":   {status},
		"type":     {kind},
		"page":     {strconv.Itoa(page)},
		"per_page": {"50"},
	}
	if q := strings.TrimSpace(in["q"].GetStringValue()); q != "" {
		out.Set("q", q)
	}
	return p.forward(ctx, http.MethodGet, "/api/items?"+out.Encode(), "")
}

func (p *proxy) forward(ctx context.Context, method, path, body string) *pluginv1.HandleHTTPResponse {
	p.mu.RLock()
	base, token := p.base, p.token
	p.mu.RUnlock()

	req, err := http.NewRequestWithContext(ctx, method, base+path, strings.NewReader(body))
	if err != nil {
		return fail(http.StatusBadGateway, "The Trailer Park URL in the plugin settings is not valid.")
	}
	if method == http.MethodPost {
		req.Header.Set("Content-Type", "application/json")
	}
	if token != "" {
		req.Header.Set("Authorization", "Bearer "+token)
	}
	res, err := p.client.Do(req)
	if err != nil {
		return fail(http.StatusBadGateway, fmt.Sprintf("Could not reach Trailer Park at %s.", req.URL.Host))
	}
	defer res.Body.Close()
	// Not passed on as a 401, which the page would read as its Silo session ending.
	if res.StatusCode == http.StatusUnauthorized {
		return fail(http.StatusBadGateway, "Trailer Park needs a valid API token. Set or update it in the plugin settings. "+
			"Create one in Trailer Park under Settings → Security.")
	}

	data, err := io.ReadAll(io.LimitReader(res.Body, maxResponse+1))
	if err != nil || len(data) > maxResponse || !json.Valid(data) {
		return fail(http.StatusBadGateway, fmt.Sprintf("Unexpected answer from Trailer Park (HTTP %d).", res.StatusCode))
	}
	return respond(res.StatusCode, "application/json", data)
}

func respond(status int, contentType string, body []byte) *pluginv1.HandleHTTPResponse {
	return &pluginv1.HandleHTTPResponse{
		StatusCode: int32(status),
		Headers:    map[string]string{"Content-Type": contentType, "Cache-Control": "no-store"},
		Body:       body,
	}
}

// fail uses Trailer Park's error shape, so the page reads one format.
func fail(status int, message string) *pluginv1.HandleHTTPResponse {
	body, _ := json.Marshal(map[string]any{"error": map[string]string{"message": message}})
	return respond(status, "application/json", body)
}
