package main

import (
	"bytes"
	"compress/gzip"
	"io"
	"net/http"
	"net/http/httptest"
	"strconv"
	"strings"
	"testing"
	"testing/fstest"
)

func TestSiteEncoding(t *testing.T) {
	for _, tc := range []struct {
		value      string
		zip, plain bool
	}{
		{"", false, true}, {"br", false, true}, {"br, gzip, deflate", true, true}, {"GZip ; Q=0.8", true, true},
		{"gzip;q=0, *;q=1", false, true}, {"*", true, true}, {"*;q=0", false, false},
		{"gzip; q=0.2, identity;q=0.8", false, true}, {"gzip; q=no", false, true}, {"gzip;q=NaN", false, true},
		{"gzip; q=0.8, *;q=0", true, false}, {"identity;q=0, br", false, false}, {"identity, *;q=0", false, true},
	} {
		if z, p := acceptsGzip([]string{tc.value}); z != tc.zip || p != tc.plain {
			t.Errorf("offer %q got %v %v", tc.value, z, p)
		}
	}
}
func TestSiteDistribution(t *testing.T) {
	js := bytes.Repeat([]byte("const client = 1\n"), 4096)
	const script = "assets/index-iKkn9OYW.js"
	files := fstest.MapFS{
		".keep": {}, ".hidden/a.js": {}, "secret.db": {}, "assets/game.css": {Data: []byte("body{}")},
		"index.html": {Data: []byte("player")}, script: {Data: js},
	}
	h, err := staticSite(files)
	if err != nil {
		t.Fatal(err)
	}
	get := func(method, name, offer, tag, span string) *httptest.ResponseRecorder {
		r := httptest.NewRequest(method, "http://game/"+name, nil)
		r.Header.Set("Accept-Encoding", offer)
		if tag != "" {
			r.Header.Set("If-None-Match", tag)
		}
		if span != "" {
			r.Header.Set("Range", span)
		}
		rr := httptest.NewRecorder()
		h.ServeHTTP(rr, r)
		return rr
	}
	plan := get("GET", "api/factory", "gzip", "", "")
	if plan.Code != 200 || plan.Header().Get("Content-Encoding") != "gzip" || plan.Body.Len() >= 18000 {
		t.Fatal("plan not compressed", plan.Body.Len())
	}
	id := get("GET", script, "gzip;q=0, br", "", "")
	tag := id.Header().Get("ETag")
	if tag == "" || id.Code != 200 || id.Header().Get("Content-Encoding") != "" || !bytes.Equal(id.Body.Bytes(), js) || id.Header().Get("Vary") != "Accept-Encoding" || !strings.Contains(id.Header().Get("Cache-Control"), "immutable") {
		t.Fatal(id.Code, id.Header())
	}
	zip := get("GET", script, "gzip", tag, "")
	size := zip.Body.Len()
	ztag := zip.Header().Get("ETag")
	if zip.Code != 200 || ztag == tag || ztag == "" || size > len(js)/2 || zip.Header().Get("Content-Encoding") != "gzip" || !strings.HasPrefix(zip.Header().Get("Content-Type"), "text/javascript") {
		t.Fatal(zip.Code, zip.Header())
	}
	reader, err := gzip.NewReader(zip.Body)
	if err != nil {
		t.Fatal(err)
	}
	data, err := io.ReadAll(reader)
	reader.Close()
	if err != nil || !bytes.Equal(data, js) {
		t.Fatal("compressed representation corrupted", err)
	}
	if response := get("HEAD", script, "gzip", "", ""); response.Code != 200 || response.Body.Len() != 0 || response.Header().Get("Content-Length") != strconv.Itoa(size) {
		t.Fatal(response.Code, response.Header())
	}
	if response := get("GET", script, "gzip", ztag, ""); response.Code != http.StatusNotModified || response.Body.Len() != 0 {
		t.Fatal(response.Code)
	}
	if response := get("GET", script, "gzip", "", "bytes=3-8"); response.Code != 206 || !bytes.Equal(response.Body.Bytes(), js[3:9]) || response.Header().Get("Content-Encoding") != "" {
		t.Fatal("range", response.Code)
	}
	for _, name := range []string{"", "index.html", "tutorial", "assets/game.css"} {
		resp := get("GET", name, "gzip", "", "")
		if resp.Code != 200 || resp.Header().Get("Cache-Control") != "no-cache" || resp.Header().Get("Content-Encoding") != "" {
			t.Fatal("stale front page", resp.Code)
		}
		if get("GET", name, "", resp.Header().Get("ETag"), "").Code != 304 {
			t.Fatal("uncached")
		}
	}
	for _, name := range []string{".keep", "assets/", "secret.db", ".hidden/a.js", "api/state", "assets/missing.js"} {
		if get("GET", name, "", "", "").Code != 404 {
			t.Fatal("unexpected site entry", name)
		}
	}
	if get("GET", "", "identity;q=0,br", "", "").Code != 406 {
		t.Fatal("unsupported coding")
	}
	if _, err := staticSite(fstest.MapFS{}); err == nil {
		t.Fatal("missing client")
	}
}
