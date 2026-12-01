package main

import (
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"
)

func TestClipboardHistory(t *testing.T) {
	root := t.TempDir()
	store := newRoomStore(root)
	router := newRouter(store, 8999)
	request := func(method, path string, cookie *http.Cookie, body string, want int) *httptest.ResponseRecorder {
		t.Helper()
		req := httptest.NewRequest(method, path, strings.NewReader(body))
		req.Header.Set("Content-Type", "application/json")
		if cookie != nil {
			req.AddCookie(cookie)
		}
		w := httptest.NewRecorder()
		router.ServeHTTP(w, req)
		if w.Code != want {
			t.Fatalf("%s %s returned %d, want %d: %s", method, path, w.Code, want, w.Body.String())
		}
		return w
	}
	create := func() testRoom {
		t.Helper()
		w := request("POST", "/api/rooms", nil, "", 200)
		var reply struct{ Data testRoom }
		if err := json.Unmarshal(w.Body.Bytes(), &reply); err != nil {
			t.Fatal(err)
		}
		reply.Data.cookie = w.Result().Cookies()[0]
		return reply.Data
	}
	a, b := create(), create()
	path := "/api/rooms/" + a.ID + "/clipboard"
	add := func(content string) ClipboardItem {
		t.Helper()
		body, _ := json.Marshal(map[string]string{"content": content})
		w := request("POST", path, a.cookie, string(body), 200)
		var reply struct{ Data ClipboardItem }
		if err := json.Unmarshal(w.Body.Bytes(), &reply); err != nil {
			t.Fatal(err)
		}
		return reply.Data
	}
	list := func() []ClipboardItem {
		t.Helper()
		w := request("GET", path, a.cookie, "", 200)
		var reply struct{ Data []ClipboardItem }
		if err := json.Unmarshal(w.Body.Bytes(), &reply); err != nil {
			t.Fatal(err)
		}
		return reply.Data
	}
	if items := list(); items == nil || len(items) != 0 {
		t.Fatal("new room should have an empty list")
	}
	request("POST", path, a.cookie, `{"content":"  "}`, 400)
	first := add("first\nline")
	second := add("second")
	if first.ID == second.ID || first.Content != "first\nline" || second.ExpiresAt.Sub(second.CreatedAt) != 72*time.Hour {
		t.Fatal("invalid stored records")
	}
	if items := list(); len(items) != 2 || items[0].ID != second.ID || items[1].ID != first.ID {
		t.Fatal("record history was overwritten or not sorted")
	}
	request("GET", path, b.cookie, "", 401)
	request("DELETE", "/api/rooms/"+b.ID+"/clipboard/"+first.ID, b.cookie, "", 404)
	request("GET", path, nil, "", 401)

	router = newRouter(newRoomStore(root), 8999)
	if len(list()) != 2 {
		t.Fatal("history lost after restart")
	}

	// All writes must survive when devices send records concurrently.
	var group sync.WaitGroup
	for i := 0; i < 8; i++ {
		group.Add(1)
		go func(index int) {
			defer group.Done()
			add(fmt.Sprintf("concurrent %d", index))
		}(i)
	}
	group.Wait()
	if len(list()) != 10 {
		t.Fatal("concurrent writes lost records")
	}
	request("DELETE", path+"/"+second.ID, a.cookie, "", 200)
	request("DELETE", path+"/"+second.ID, a.cookie, "", 404)
	if len(list()) != 9 {
		t.Fatal("deletion did not update history")
	}

	stalePath := filepath.Join(clipboardDir(store.lookup(a.Code)), first.ID+".json")
	stale := time.Now().Add(-73 * time.Hour)
	if err := os.Chtimes(stalePath, stale, stale); err != nil {
		t.Fatal(err)
	}
	if len(list()) != 8 {
		t.Fatal("expired record was exposed")
	}
	// Cleanup must also work with an entirely fresh store, with no connected room.
	offline := newRoomStore(root)
	offline.cleanExpired(time.Now())
	if _, err := os.Stat(stalePath); !os.IsNotExist(err) {
		t.Fatal("expired record not removed from disk")
	}
	if len(list()) != 8 {
		t.Fatal("cleanup removed retained records")
	}
}

func TestClipboardCapacityAndLength(t *testing.T) {
	root := t.TempDir()
	store := newRoomStore(root)
	router := newRouter(store, 8999)
	created := httptest.NewRecorder()
	router.ServeHTTP(created, httptest.NewRequest("POST", "/api/rooms", nil))
	var room struct{ Data testRoom }
	if err := json.Unmarshal(created.Body.Bytes(), &room); err != nil {
		t.Fatal(err)
	}
	cookie := created.Result().Cookies()[0]
	path := "/api/rooms/" + room.Data.ID + "/clipboard"
	request := func(method, body string) *httptest.ResponseRecorder {
		req := httptest.NewRequest(method, path, strings.NewReader(body))
		req.AddCookie(cookie)
		req.Header.Set("Content-Type", "application/json")
		w := httptest.NewRecorder()
		router.ServeHTTP(w, req)
		return w
	}
	for index := 0; index < clipboardCapacity+3; index++ {
		body := fmt.Sprintf(`{"content":"record-%03d"}`, index)
		if response := request("POST", body); response.Code != 200 {
			t.Fatal(response.Body.String())
		}
	}
	var reply struct{ Data []ClipboardItem }
	if err := json.Unmarshal(request("GET", "").Body.Bytes(), &reply); err != nil {
		t.Fatal(err)
	}
	if len(reply.Data) != 200 {
		t.Fatalf("got %d records", len(reply.Data))
	}
	for _, item := range reply.Data {
		if item.Content == "record-000" || item.Content == "record-001" || item.Content == "record-002" {
			t.Fatal("an oldest record was not evicted")
		}
	}
	files, err := os.ReadDir(clipboardDir(store.lookup(room.Data.Code)))
	if err != nil || len(files) != 200 {
		t.Fatal("disk history exceeded capacity", err)
	}
	// Emoji count as one Unicode character, consistently with the browser counter.
	exact := strings.Repeat("🙂", clipboardCharacterLimit)
	body, _ := json.Marshal(map[string]string{"content": exact})
	if response := request("POST", string(body)); response.Code != 200 {
		t.Fatal(response.Body.String())
	}
	body, _ = json.Marshal(map[string]string{"content": exact + "字"})
	if response := request("POST", string(body)); response.Code != 400 {
		t.Fatal("overlong record was accepted")
	}
	restarted := newRoomStore(root)
	router = newRouter(restarted, 8999)
	if err := json.Unmarshal(request("GET", "").Body.Bytes(), &reply); err != nil {
		t.Fatal(err)
	}
	if len(reply.Data) != 200 || reply.Data[0].Content != exact {
		t.Fatal("latest records lost across restart")
	}
}
