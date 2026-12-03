package main

import (
	"encoding/json"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestRoomLifecycle(t *testing.T) {
	now := time.Now()
	store := newRoomStore(t.TempDir())
	router := newRouter(store, 8999)
	create := func() (string, string) {
		w := httptest.NewRecorder()
		router.ServeHTTP(w, httptest.NewRequest("POST", "/api/rooms", nil))
		var reply struct {
			Data struct {
				Code string
				ID   string
			}
		}
		if err := json.Unmarshal(w.Body.Bytes(), &reply); err != nil {
			t.Fatal(err)
		}
		return reply.Data.Code, reply.Data.ID
	}
	age := func(code string) string {
		dir := filepath.Join(store.dir, codeKey(code))
		past := now.Add(-73 * time.Hour)
		if err := os.Chtimes(filepath.Join(dir, "id"), past, past); err != nil {
			t.Fatal(err)
		}
		return dir
	}
	t.Run("empty idle room and cached admission", func(t *testing.T) {
		code, _ := create()
		if store.lookup(code) == nil {
			t.Fatal("new room missing")
		}
		dir := age(code)
		store.cleanExpired(now)
		if store.lookup(code) != nil {
			t.Fatal("retired room still cached")
		}
		if _, err := os.Stat(filepath.Join(dir, "retired")); err != nil {
			t.Fatal(err)
		}
		w := httptest.NewRecorder()
		router.ServeHTTP(w, httptest.NewRequest("POST", "/api/rooms/join", strings.NewReader(`{"code":"`+code+`"}`)))
		if w.Code != 403 {
			t.Fatal("old code can still join")
		}
	})
	t.Run("recent room", func(t *testing.T) {
		code, _ := create()
		store.cleanExpired(now)
		if store.lookup(code) == nil {
			t.Fatal("recent room removed")
		}
	})
	t.Run("online or in-flight request", func(t *testing.T) {
		code, _ := create()
		age(code)
		r := store.lookup(code)
		r.requests = 1
		store.cleanExpired(now)
		if store.lookup(code) == nil {
			t.Fatal("active room removed")
		}
		r.requests = 0
		touchRoom(r, now)
		store.cleanExpired(now)
		if store.lookup(code) == nil {
			t.Fatal("last departure did not reset time")
		}
		store.cleanExpired(now.Add(72 * time.Hour))
		if store.lookup(code) != nil {
			t.Fatal("idle room retained after deadline")
		}
	})
	t.Run("retained content then expiration across restart", func(t *testing.T) {
		code, _ := create()
		dir := age(code)
		path := filepath.Join(dir, "files", "file.txt")
		if err := os.WriteFile(path, []byte("test"), 0600); err != nil {
			t.Fatal(err)
		}
		store.cleanExpired(now)
		if store.lookup(code) == nil {
			t.Fatal("nonempty room removed")
		}
		past := now.Add(-73 * time.Hour)
		if err := os.Chtimes(path, past, past); err != nil {
			t.Fatal(err)
		}
		fresh := newRoomStore(filepath.Dir(store.dir))
		fresh.cleanExpired(now)
		if fresh.lookup(code) != nil {
			t.Fatal("idle empty room survived restart cleanup")
		}
	})
	t.Run("joining resets persisted deadline", func(t *testing.T) {
		code, _ := create()
		dir := age(code)
		w := httptest.NewRecorder()
		req := httptest.NewRequest("POST", "/api/rooms/join", strings.NewReader(`{"code":"`+code+`"}`))
		req.Header.Set("Content-Type", "application/json")
		router.ServeHTTP(w, req)
		if w.Code != 200 {
			t.Fatal(w.Body.String())
		}
		info, err := os.Stat(filepath.Join(dir, "id"))
		if err != nil || info.ModTime().Before(now) {
			t.Fatal("join activity not persisted")
		}
		store.cleanExpired(now)
		if store.lookup(code) == nil {
			t.Fatal("rejoined room removed")
		}
	})
}
