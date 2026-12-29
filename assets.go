package main

import (
	"bytes"
	"compress/gzip"
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"io/fs"
	"net/http"
	"path"
	"regexp"
	"strconv"
	"strings"
	"time"
)

// Build both representations once, before any player connects. No request
// compresses live data, and no game lock is needed to serve the client.
type representation struct {
	data []byte
	etag string
}
type assetFile struct {
	plain, zipped  representation
	content, cache string
}

func representationOf(data []byte) representation {
	return representation{data, fmt.Sprintf(`"%x"`, sha256.Sum256(data))}
}

var versionedScript = regexp.MustCompile(`^assets/[^/]+-[A-Za-z0-9_-]{8}\.(?:css|js)$`)

func staticSite(files fs.FS) (http.Handler, error) {
	index := make(map[string]assetFile)
	types := map[string]string{
		".js": "text/javascript; charset=utf-8", ".css": "text/css; charset=utf-8",
		".html": "text/html; charset=utf-8", ".svg": "image/svg+xml",
		".webp": "image/webp", ".png": "image/png", ".ico": "image/x-icon", ".woff2": "font/woff2",
	}
	add := func(name, content string, data []byte) error {
		file := assetFile{plain: representationOf(data), content: content, cache: "no-cache"}
		if versionedScript.MatchString(name) {
			file.cache = "public, max-age=31536000, immutable"
		}
		if len(data) > 1024 && (strings.HasPrefix(content, "text/") || strings.HasPrefix(content, "image/svg") || strings.HasPrefix(content, "application/json")) {
			var compressed bytes.Buffer
			z := gzip.NewWriter(&compressed)
			if _, err := z.Write(data); err != nil {
				return err
			}
			if err := z.Close(); err != nil {
				return err
			}
			if compressed.Len() < len(data) {
				file.zipped = representationOf(compressed.Bytes())
			}
		}
		index["/"+name] = file
		return nil
	}
	// The floor plan contains only static geometry. Share its compressed
	// representation across all sessions, just like the embedded scripts.
	plan, err := json.Marshal(plant)
	if err != nil {
		return nil, err
	}
	if err = add("api/factory", "application/json; charset=utf-8", plan); err != nil {
		return nil, err
	}
	err = fs.WalkDir(files, ".", func(name string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if name != "." && strings.HasPrefix(d.Name(), ".") {
			if d.IsDir() {
				return fs.SkipDir
			}
			return nil
		}
		if d.IsDir() {
			return nil
		}
		ext := path.Ext(name)
		content, ok := types[ext]
		if !ok {
			return nil
		}
		data, err := fs.ReadFile(files, name)
		if err != nil {
			return err
		}
		return add(name, content, data)
	})
	if err != nil {
		return nil, err
	}
	if _, ok := index["/index.html"]; !ok {
		return nil, fmt.Errorf("请先构建客户端 pnpm --dir web run build")
	}
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		name := r.URL.Path
		if name == "/" || name == "/login" || name == "/register" || name == "/practice" || name == "/tutorial" {
			name = "/index.html"
		}
		file, ok := index[name]
		if !ok {
			http.NotFound(w, r)
			return
		}
		rep := file.plain
		h := w.Header()
		h.Set("Vary", "Accept-Encoding")
		useZip, identity := acceptsGzip(r.Header.Values("Accept-Encoding"))
		if useZip && file.zipped.data != nil && (r.Header.Get("Range") == "" || !identity) {
			rep = file.zipped
			h.Set("Content-Encoding", "gzip")
			h.Set("Content-Length", strconv.Itoa(len(rep.data)))
		} else if !identity {
			http.Error(w, "没有可接受的编码", http.StatusNotAcceptable)
			return
		}
		h.Set("Content-Type", file.content)
		h.Set("Cache-Control", file.cache)
		h.Set("ETag", rep.etag)
		h.Set("X-Content-Type-Options", "nosniff")
		http.ServeContent(w, r, name, time.Time{}, bytes.NewReader(rep.data))
	}), nil
}

// An explicit gzip;q=0 overrides a wildcard. Identity is acceptable unless
// specifically excluded, but an implicit identity should not defeat gzip.
func acceptsGzip(fields []string) (bool, bool) {
	zip, plain, star := -1.0, -1.0, -1.0
	for _, field := range fields {
		for item := range strings.SplitSeq(field, ",") {
			name, param, has := strings.Cut(item, ";")
			q := 1.0
			if has {
				tag, value, _ := strings.Cut(param, "=")
				n, err := strconv.ParseFloat(strings.TrimSpace(value), 64)
				if err != nil || !strings.EqualFold(strings.TrimSpace(tag), "q") || !(n >= 0 && n <= 1) {
					q = 0
				} else {
					q = n
				}
			}
			switch strings.ToLower(strings.TrimSpace(name)) {
			case "gzip", "x-gzip":
				zip = q
			case "identity":
				plain = q
			case "*":
				star = q
			}
		}
	}
	if zip < 0 {
		zip = star
	}
	return zip > 0 && zip >= plain, plain > 0 || (plain < 0 && star != 0)
}
