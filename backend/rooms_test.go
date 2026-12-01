package main

import (
	"bufio"
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/gin-gonic/gin"
)

type testRoom struct {
	ID, Code string
	cookie   *http.Cookie
}

func TestRoomIsolation(t *testing.T) {
	gin.SetMode(gin.TestMode)
	root := t.TempDir()
	if err := os.WriteFile(filepath.Join(root, "legacy.txt"), []byte("legacy"), 0600); err != nil {
		t.Fatal(err)
	}
	router := newRouter(newRoomStore(root), 8999)
	request := func(method, path string, cookie *http.Cookie, body io.Reader, contentType string, want int) *httptest.ResponseRecorder {
		t.Helper()
		req := httptest.NewRequest(method, path, body)
		req.Header.Set("Content-Type", contentType)
		if cookie != nil {
			req.AddCookie(cookie)
		}
		w := httptest.NewRecorder()
		router.ServeHTTP(w, req)
		if w.Code != want {
			t.Fatalf("%s %s: status %d, want %d (%s)", method, path, w.Code, want, w.Body.String())
		}
		return w
	}
	enter := func(path, body string) testRoom {
		t.Helper()
		w := request("POST", path, nil, strings.NewReader(body), "application/json", 200)
		var reply struct{ Data testRoom }
		if err := json.Unmarshal(w.Body.Bytes(), &reply); err != nil {
			t.Fatal(err)
		}
		reply.Data.cookie = w.Result().Cookies()[0]
		return reply.Data
	}
	a, b := enter("/api/rooms", ""), enter("/api/rooms", "")
	if len(a.Code) != 6 || len(b.Code) != 6 {
		t.Fatal("expected six-character room codes")
	}
	pathA, pathB := "/api/rooms/"+a.ID, "/api/rooms/"+b.ID
	member := enter("/api/rooms/join", fmt.Sprintf(`{"code":%q}`, strings.ToLower(a.Code)))
	if member.ID != a.ID || a.ID == b.ID {
		t.Fatal("unexpected room identities")
	}
	session := request("GET", pathA+"/session", member.cookie, nil, "", 200)
	var restored struct{ Data testRoom }
	if err := json.Unmarshal(session.Body.Bytes(), &restored); err != nil || restored.Data.ID != a.ID || restored.Data.Code != a.Code {
		t.Fatalf("unexpected restored session: %s", session.Body.String())
	}
	request("POST", "/api/rooms/join", nil, strings.NewReader(`{"code":"invalid"}`), "application/json", 403)
	request("POST", "/api/rooms/join", nil, strings.NewReader(fmt.Sprintf(`{"code":%q,"roomId":%q}`, b.Code, a.ID)), "application/json", 403)
	for _, route := range []struct{ method, path string }{
		{"GET", "/session"}, {"GET", "/info"}, {"GET", "/files"}, {"POST", "/upload"}, {"GET", "/download/shared.txt"},
		{"GET", "/preview/shared.txt"}, {"DELETE", "/files/shared.txt"}, {"POST", "/files/batch-delete"},
		{"GET", "/clipboard"}, {"POST", "/clipboard"}, {"GET", "/events"},
	} {
		request(route.method, pathA+route.path, nil, nil, "", 401)
		request(route.method, pathA+route.path, b.cookie, nil, "", 401)
		request(route.method, "/api"+route.path, a.cookie, nil, "", 404)
	}
	for _, r := range []testRoom{a, b} {
		var body bytes.Buffer
		form := multipart.NewWriter(&body)
		part, err := form.CreateFormFile("files", "shared.txt")
		if err != nil {
			t.Fatal(err)
		}
		fmt.Fprint(part, r.ID)
		form.Close()
		request("POST", "/api/rooms/"+r.ID+"/upload", r.cookie, &body, form.FormDataContentType(), 200)
	}
	w := request("GET", pathA+"/files", member.cookie, nil, "", 200)
	var list struct{ Data []FileItem }
	if err := json.Unmarshal(w.Body.Bytes(), &list); err != nil || len(list.Data) != 1 || list.Data[0].Name != "shared.txt" {
		t.Fatalf("unexpected file list: %s", w.Body.String())
	}
	for _, path := range []string{list.Data[0].DownloadURL, list.Data[0].PreviewURL} {
		if request("GET", path, member.cookie, nil, "", 200).Body.String() != a.ID {
			t.Fatal("wrong file content")
		}
	}
	req := httptest.NewRequest("GET", list.Data[0].DownloadURL, nil)
	req.Header.Set("Accept", "text/html")
	redirect := httptest.NewRecorder()
	router.ServeHTTP(redirect, req)
	dest, err := url.Parse(redirect.Header().Get("Location"))
	if err != nil || redirect.Code != 303 || dest.Path != "/" {
		t.Fatal("missing room entry redirect")
	}
	params, _ := url.ParseQuery(dest.Fragment)
	if params.Get("room") != a.ID || params.Get("file") != "shared.txt" {
		t.Fatal("missing download target")
	}

	// Keep both event streams open while writing in each room. The first
	// clipboard event on B must be B's own subsequent write.
	server := httptest.NewServer(router)
	t.Cleanup(server.Close)
	server.Client().Timeout = 5 * time.Second
	stream := func(path string, cookie *http.Cookie) *bufio.Scanner {
		t.Helper()
		req, _ := http.NewRequest("GET", server.URL+path+"/events", nil)
		req.AddCookie(cookie)
		resp, err := server.Client().Do(req)
		if err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() { resp.Body.Close() })
		return bufio.NewScanner(resp.Body)
	}
	streamA := stream(pathA, member.cookie)
	streamB := stream(pathB, b.cookie)
	request("POST", pathA+"/clipboard", a.cookie, strings.NewReader(`{"content":"alpha"}`), "application/json", 200)
	if strings.Contains(request("GET", pathB+"/clipboard", b.cookie, nil, "", 200).Body.String(), "alpha") {
		t.Fatal("clipboard visible across rooms")
	}
	request("POST", pathB+"/clipboard", b.cookie, strings.NewReader(`{"content":"beta"}`), "application/json", 200)
	for scanner, want := range map[*bufio.Scanner]string{streamA: "alpha", streamB: "beta"} {
		for scanner.Scan() && scanner.Text() != "event: clipboard" {
		}
		if !scanner.Scan() || !strings.Contains(scanner.Text(), want) {
			t.Fatalf("wrong event: %s", scanner.Text())
		}
	}
	request("POST", pathB+"/files/batch-delete", b.cookie, strings.NewReader(`{"files":["shared.txt"]}`), "application/json", 200)
	request("GET", pathB+"/download/shared.txt", b.cookie, nil, "", 404)
	request("GET", pathA+"/download/legacy.txt", a.cookie, nil, "", 404)
	if request("POST", pathA+"/leave", member.cookie, nil, "", 204).Result().Cookies()[0].MaxAge >= 0 {
		t.Fatal("leave did not expire the room cookie")
	}
	router = newRouter(newRoomStore(root), 8999)
	rejoined := enter("/api/rooms/join", fmt.Sprintf(`{"code":%q}`, a.Code))
	if request("GET", pathA+"/download/shared.txt", rejoined.cookie, nil, "", 200).Body.String() != a.ID {
		t.Fatal("room file lost after restart")
	}
	request("DELETE", pathA+"/files/shared.txt", a.cookie, nil, "", 200)
}
