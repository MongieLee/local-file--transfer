package main

import (
	"bufio"
	"encoding/json"
	"net/http"
	"net/http/cookiejar"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

func TestOnlineDevices(t *testing.T) {
	server := httptest.NewServer(newRouter(newRoomStore(t.TempDir()), 8999))
	t.Cleanup(server.Close)

	type session struct {
		client   *http.Client
		id, code string
	}
	enter := func(code string) session {
		t.Helper()
		jar, _ := cookiejar.New(nil)
		client := &http.Client{Jar: jar, Timeout: 8 * time.Second}
		target := server.URL + "/api/rooms"
		if code != "" {
			target += "/join"
		}
		res, err := client.Post(target, "application/json", strings.NewReader(`{"code":"`+code+`"}`))
		if err != nil {
			t.Fatal(err)
		}
		defer res.Body.Close()
		var room struct{ Data struct{ ID, Code string } }
		if err := json.NewDecoder(res.Body).Decode(&room); err != nil || res.StatusCode != 200 {
			t.Fatalf("enter room: %v, %d", err, res.StatusCode)
		}
		return session{client, room.Data.ID, room.Data.Code}
	}
	connect := func(s session) (*bufio.Scanner, func()) {
		t.Helper()
		res, err := s.client.Get(server.URL + "/api/rooms/" + s.id + "/events")
		if err != nil {
			t.Fatal(err)
		}
		closeStream := func() { res.Body.Close() }
		t.Cleanup(closeStream)
		return bufio.NewScanner(res.Body), closeStream
	}
	next := func(scan *bufio.Scanner, want int) int {
		t.Helper()
		for scan.Scan() {
			if scan.Text() != "event: devices" {
				continue
			}
			var state struct {
				Self    int
				Devices []onlineDevice
			}
			if !scan.Scan() {
				t.Fatal("missing device list")
			}
			if err := json.Unmarshal([]byte(strings.TrimPrefix(scan.Text(), "data: ")), &state); err != nil {
				t.Fatal(err)
			}
			if len(state.Devices) != want {
				t.Fatalf("got %d devices, want %d", len(state.Devices), want)
			}
			for _, d := range state.Devices {
				if d.ID == state.Self && d.Address != "" && d.Name != "" {
					return d.ID
				}
			}
			t.Fatal("missing current device")
		}
		t.Fatalf("device stream ended: %v", scan.Err())
		return 0
	}

	a := enter("")
	first, _ := connect(a)
	self := next(first, 1)
	otherRoom, _ := connect(enter(""))
	next(otherRoom, 1)
	peer := enter(a.code)
	second, closeSecond := connect(peer)
	other := next(second, 2)
	if next(first, 2) != self || other == self {
		t.Fatal("incorrect local device marker")
	}
	duplicate, closeDuplicate := connect(peer)
	if next(duplicate, 2) != other {
		t.Fatal("duplicate tab counted as a separate device")
	}
	closeSecond()
	// Synchronize with a third member. The remaining tab still counts.
	third, closeThird := connect(enter(a.code))
	next(third, 3)
	next(first, 3)
	closeThird()
	next(first, 2)
	closeDuplicate()
	next(first, 1)
}
