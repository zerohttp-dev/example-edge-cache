package main

import (
	"compress/gzip"
	"encoding/json"
	"net/http"
	"net/url"
	"strings"
	"sync/atomic"
	"testing"

	"go.zerohttp.dev/zerohttp/v2/httpx"
	"go.zerohttp.dev/zerohttp/v2/zhtest"

	"go.zerohttp.dev/example-edge-cache/internal/edgecache"
)

func testApp() http.Handler {
	return newApp("localhost:0", "test-origin")
}

func TestHealth(t *testing.T) {
	w := zhtest.Serve(testApp(), zhtest.NewRequest(http.MethodGet, "/health").Build())
	zhtest.AssertWith(t, w).
		IsSuccess().
		Body("ok")
}

func TestResponse(t *testing.T) {
	w := zhtest.Serve(testApp(), zhtest.NewRequest(http.MethodGet, "/asset?x=1").Build())
	zhtest.AssertWith(t, w).
		IsSuccess().
		JSONPathEqual("origin", "test-origin").
		JSONPathEqual("path", "/asset").
		JSONPathEqual("query", "x=1")

	zhtest.AssertEqual(t, "test-origin", w.Header().Get("X-Origin"))
	zhtest.AssertEqual(t, "public, max-age=60", w.Header().Get(httpx.HeaderCacheControl))
	zhtest.AssertNotEmpty(t, w.Header().Get(httpx.HeaderContentType))
}

func TestOriginRequestsIncrement(t *testing.T) {
	var requests atomic.Int64
	app := newAppWithRequests("localhost:0", "origin", &requests)

	first := zhtest.Serve(app, zhtest.NewRequest(http.MethodGet, "/").Build())
	second := zhtest.Serve(app, zhtest.NewRequest(http.MethodGet, "/").Build())

	zhtest.AssertEqual(t, 1, decodeOriginRequests(t, first.Body.Bytes()))
	zhtest.AssertEqual(t, 2, decodeOriginRequests(t, second.Body.Bytes()))
}

func decodeOriginRequests(t *testing.T, body []byte) int {
	t.Helper()
	var payload struct {
		OriginRequests int `json:"origin_requests"`
	}
	if err := json.Unmarshal(body, &payload); err != nil {
		t.Fatalf("decode response: %v", err)
	}
	return payload.OriginRequests
}

func TestCacheControl(t *testing.T) {
	tests := map[string]string{
		"":                         "public, max-age=60",
		"max-age=30":               "public, max-age=30",
		"s-maxage=30":              "public, s-maxage=30",
		"s-maxage=30&max-age=10":   "public, s-maxage=30",
		"max-age=abc":              "public, max-age=60",
		"no-store=1":               httpx.CacheControlNoStore,
		"no-cache=1":               httpx.CacheControlNoCache,
		"private=1":                "private, max-age=60",
		"must-revalidate=1":        "public, max-age=60, must-revalidate",
		"swr=30":                   "public, max-age=60, stale-while-revalidate=30",
		"sie=30":                   "public, max-age=60, stale-if-error=30",
		"must-revalidate=1&swr=30": "public, max-age=60, must-revalidate, stale-while-revalidate=30",
		"max-age=30&sie=30&swr=10": "public, max-age=30, stale-while-revalidate=10, stale-if-error=30",
	}

	for query, want := range tests {
		values, err := url.ParseQuery(query)
		if err != nil {
			t.Fatalf("parse query %q: %v", query, err)
		}
		zhtest.AssertEqual(t, want, cacheControl(values))
	}
}

func TestOptionalHeaders(t *testing.T) {
	w := zhtest.Serve(testApp(), zhtest.NewRequest(http.MethodGet, "/?age=30&vary=Accept-Language&tags=home,assets").Build())
	zhtest.AssertEqual(t, "30", w.Header().Get(httpx.HeaderAge))
	zhtest.AssertEqual(t, "Accept-Language", w.Header().Get(httpx.HeaderVary))
	zhtest.AssertEqual(t, "home assets", w.Header().Get(edgecache.DefaultTagsHeader))
}

func TestExpires(t *testing.T) {
	w := zhtest.Serve(testApp(), zhtest.NewRequest(http.MethodGet, "/?expires=30").Build())
	zhtest.AssertWith(t, w).IsSuccess()
	zhtest.AssertEmpty(t, w.Header().Get(httpx.HeaderCacheControl))
	zhtest.AssertNotEmpty(t, w.Header().Get(httpx.HeaderDate))
	zhtest.AssertNotEmpty(t, w.Header().Get(httpx.HeaderExpires))
}

func TestETagConditional(t *testing.T) {
	app := testApp()

	w := zhtest.Serve(app, zhtest.NewRequest(http.MethodGet, "/?etag=1").Build())
	zhtest.AssertEqual(t, `"origin-v1"`, w.Header().Get(httpx.HeaderETag))

	for _, validator := range []string{`"origin-v1"`, "*"} {
		req := zhtest.NewRequest(http.MethodGet, "/?etag=1").
			WithHeader(httpx.HeaderIfNoneMatch, validator).
			Build()
		w = zhtest.Serve(app, req)
		zhtest.AssertWith(t, w).
			Status(http.StatusNotModified).
			BodyEmpty()
	}

	req := zhtest.NewRequest(http.MethodGet, "/?etag=1").
		WithHeader(httpx.HeaderIfNoneMatch, `"other"`).
		Build()
	w = zhtest.Serve(app, req)
	zhtest.AssertWith(t, w).IsSuccess()
}

func TestLastModifiedConditional(t *testing.T) {
	app := testApp()

	w := zhtest.Serve(app, zhtest.NewRequest(http.MethodGet, "/?last-modified=1").Build())
	zhtest.AssertEqual(t, staticLastModified, w.Header().Get(httpx.HeaderLastModified))

	req := zhtest.NewRequest(http.MethodGet, "/?last-modified=1").
		WithHeader(httpx.HeaderIfModifiedSince, staticLastModified).
		Build()
	w = zhtest.Serve(app, req)
	zhtest.AssertWith(t, w).
		Status(http.StatusNotModified).
		BodyEmpty()

	req = zhtest.NewRequest(http.MethodGet, "/?last-modified=1").
		WithHeader(httpx.HeaderIfModifiedSince, "Mon, 01 Jan 2023 00:00:00 GMT").
		Build()
	w = zhtest.Serve(app, req)
	zhtest.AssertWith(t, w).IsSuccess()
}

func TestSetCookie(t *testing.T) {
	w := zhtest.Serve(testApp(), zhtest.NewRequest(http.MethodGet, "/?set-cookie=1").Build())
	zhtest.AssertWith(t, w).IsSuccess()
	zhtest.AssertTrue(t, strings.Contains(w.Header().Get("Set-Cookie"), "session=abc123"))
}

func TestFail(t *testing.T) {
	w := zhtest.Serve(testApp(), zhtest.NewRequest(http.MethodGet, "/?fail=1").Build())
	zhtest.AssertWith(t, w).
		Status(http.StatusInternalServerError).
		IsProblemDetail()
}

func TestDelay(t *testing.T) {
	app := testApp()

	w := zhtest.Serve(app, zhtest.NewRequest(http.MethodGet, "/?delay=bad").Build())
	zhtest.AssertWith(t, w).Status(http.StatusBadRequest)

	w = zhtest.Serve(app, zhtest.NewRequest(http.MethodGet, "/?delay=1ms").Build())
	zhtest.AssertWith(t, w).IsSuccess()
}

func TestGzip(t *testing.T) {
	app := testApp()

	req := zhtest.NewRequest(http.MethodGet, "/?gzip=1").
		WithHeader(httpx.HeaderAcceptEncoding, httpx.ContentEncodingGzip).
		Build()
	w := zhtest.Serve(app, req)
	zhtest.AssertEqual(t, httpx.ContentEncodingGzip, w.Header().Get(httpx.HeaderContentEncoding))

	zr, err := gzip.NewReader(w.Body)
	if err != nil {
		t.Fatalf("gzip reader: %v", err)
	}
	var payload map[string]any
	if err := json.NewDecoder(zr).Decode(&payload); err != nil {
		t.Fatalf("decode gzip body: %v", err)
	}
	if err := zr.Close(); err != nil {
		t.Fatalf("close gzip reader: %v", err)
	}
	zhtest.AssertEqual(t, "test-origin", payload["origin"])

	// Without the Accept-Encoding header the response stays uncompressed.
	w = zhtest.Serve(app, zhtest.NewRequest(http.MethodGet, "/?gzip=1").Build())
	zhtest.AssertEmpty(t, w.Header().Get(httpx.HeaderContentEncoding))
}

func TestUnsafeMethods(t *testing.T) {
	app := testApp()
	for _, method := range []string{
		http.MethodPost,
		http.MethodPut,
		http.MethodPatch,
		http.MethodDelete,
		http.MethodOptions,
	} {
		w := zhtest.Serve(app, zhtest.NewRequest(method, "/asset").Build())
		zhtest.AssertWith(t, w).IsSuccess()
	}
}
