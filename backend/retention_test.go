package main

import (
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestRoomFileRetention(t *testing.T) {
	now := time.Now().Truncate(time.Second)
	store := newRoomStore(t.TempDir())
	create := func(path string, modified time.Time) {
		t.Helper()
		if err := os.MkdirAll(filepath.Dir(path), 0700); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte("file"), 0600); err != nil {
			t.Fatal(err)
		}
		if err := os.Chtimes(path, modified, modified); err != nil {
			t.Fatal(err)
		}
	}
	const code = "ABC234"
	dir := filepath.Join(store.dir, codeKey(code))
	idPath := filepath.Join(dir, "id")
	create(idPath, now.Add(-96*time.Hour))
	r := store.lookup(code)
	events := r.broker.Subscribe()
	defer r.broker.Unsubscribe(events)
	aged := filepath.Join(r.dir, "expired.txt")
	dueSoon := filepath.Join(r.dir, "due-soon.txt")
	offline := filepath.Join(store.dir, "offline", "files", "stale.txt")
	create(aged, now.Add(-72*time.Hour))
	create(dueSoon, now.Add(-72*time.Hour+10*time.Minute))
	create(offline, now.Add(-73*time.Hour))

	router := newRouter(store, 8999)
	for _, route := range []string{"files", "preview/expired.txt", "download/expired.txt"} {
		req := httptest.NewRequest("GET", "/api/rooms/"+r.id+"/"+route, nil)
		req.AddCookie(&http.Cookie{Name: "room_access", Value: code})
		w := httptest.NewRecorder()
		router.ServeHTTP(w, req)
		if route == "files" {
			if w.Code != 200 || strings.Contains(w.Body.String(), "expired.txt") || !strings.Contains(w.Body.String(), "due-soon.txt") {
				t.Fatalf("unexpected room file list: %s", w.Body.String())
			}
		} else if w.Code != 404 {
			t.Fatalf("%s returned %d", route, w.Code)
		}
	}

	if next := store.cleanExpired(now); !next.Equal(now.Add(10 * time.Minute)) {
		t.Fatalf("unexpected next cleanup time: %s", next)
	}
	for _, path := range []string{aged, offline} {
		if _, err := os.Stat(path); !os.IsNotExist(err) {
			t.Fatalf("expired file still on disk: %s, %v", path, err)
		}
	}
	for _, path := range []string{dueSoon, idPath} {
		if _, err := os.Stat(path); err != nil {
			t.Fatal(err)
		}
	}
	select {
	case msg := <-events:
		if !strings.HasPrefix(msg, "event: files\n") {
			t.Fatalf("unexpected event: %s", msg)
		}
	default:
		t.Fatal("no file list update after cleanup")
	}
}
