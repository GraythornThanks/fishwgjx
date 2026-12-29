package main

import (
	"bytes"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"testing"
)

func testHost(t *testing.T, path string) *server {
	t.Helper()
	s, err := openServer(path, 1)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { s.db.Close() })
	return s
}

func requestJSON(s *server, path string, body any, cookie *http.Cookie) *httptest.ResponseRecorder {
	method := "POST"
	if body == nil {
		method = "GET"
	}
	data, _ := json.Marshal(body)
	r := httptest.NewRequest(method, "http://home/api/"+path, bytes.NewReader(data))
	r.Header.Set("Content-Type", "application/json")
	if cookie != nil {
		r.AddCookie(cookie)
	}
	rr := httptest.NewRecorder()
	s.api(rr, r)
	return rr
}

func testCredentials(id int) credentials {
	return credentials{fmt.Sprintf("tester%d", id+1), "offline-fixture"}
}
