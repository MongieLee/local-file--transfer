package main

import (
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"sync"

	"github.com/gin-gonic/gin"
)

const roomCodeLength = 6

type room struct {
	id       string
	dir      string
	broker   EventBroker
	presence roomPresence
}

type roomStore struct {
	fileMu sync.Mutex // Serializes file creation with expiry checks and removal.
	dir    string
	mu     sync.Mutex
	active map[string]*room
}

// The code hash is a private lookup key. Shared links use an independent random ID.
func codeKey(code string) string {
	hash := sha256.Sum256([]byte(code))
	return hex.EncodeToString(hash[:16])
}

func normalizeCode(code string) string {
	return strings.ToUpper(strings.TrimSpace(code))
}

func validCode(code string) bool {
	if len(code) != roomCodeLength {
		return false
	}
	for _, c := range code {
		if !(c >= 'A' && c <= 'Z' || c >= '2' && c <= '7') {
			return false
		}
	}
	return true
}

func setRoomCookie(c *gin.Context, id, code string, maxAge int) {
	http.SetCookie(c.Writer, &http.Cookie{
		Name: "room_access", Value: code, Path: "/api/rooms/" + id,
		HttpOnly: true, SameSite: http.SameSiteStrictMode, Secure: c.Request.TLS != nil, MaxAge: maxAge,
	})
}

func enterRoom(c *gin.Context, id, code string) {
	setRoomCookie(c, id, code, 0)
	ensureDeviceCookie(c)
	c.Header("Cache-Control", "no-store")
	c.JSON(http.StatusOK, gin.H{"code": 0, "data": gin.H{"id": id, "code": code}})
}

func (s *roomStore) create(c *gin.Context) {
	for {
		code := strings.ToUpper(rand.Text()[:roomCodeLength])
		dir := filepath.Join(s.dir, codeKey(code))
		err := os.Mkdir(dir, 0700)
		if errors.Is(err, os.ErrExist) {
			continue
		}
		if err != nil {
			c.JSON(http.StatusInternalServerError, gin.H{"code": 1, "message": "创建房间失败"})
			return
		}
		id := rand.Text()
		if err := os.Mkdir(filepath.Join(dir, "files"), 0700); err != nil {
			os.Remove(dir)
			c.JSON(http.StatusInternalServerError, gin.H{"code": 1, "message": "创建房间失败"})
			return
		}
		if err := os.WriteFile(filepath.Join(dir, "id"), []byte(id), 0600); err != nil {
			os.RemoveAll(dir)
			c.JSON(http.StatusInternalServerError, gin.H{"code": 1, "message": "创建房间失败"})
			return
		}
		enterRoom(c, id, code)
		return
	}
}

func (s *roomStore) join(c *gin.Context) {
	var req struct {
		Code   string `json:"code"`
		RoomID string `json:"roomId"`
	}
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"code": 1, "message": "请输入房间码"})
		return
	}
	code := normalizeCode(req.Code)
	r := s.lookup(code)
	if r == nil || (req.RoomID != "" && req.RoomID != r.id) {
		c.JSON(http.StatusForbidden, gin.H{"code": 1, "message": "房间码无效，请核对后重试"})
		return
	}
	enterRoom(c, r.id, code)
}

func (s *roomStore) requireRoom(c *gin.Context) {
	id := c.Param("room")
	code, _ := c.Cookie("room_access")
	c.Header("Cache-Control", "private, no-store")
	if r := s.lookup(code); r != nil && r.id == id {
		c.Set("room", r)
		c.Next()
		return
	}
	// A shared download link opens the join form on a new device.
	if c.FullPath() == "/api/rooms/:room/download/:filename" && strings.Contains(c.GetHeader("Accept"), "text/html") {
		target := url.Values{"room": {id}, "file": {c.Param("filename")}}
		c.Redirect(http.StatusSeeOther, "/#"+target.Encode())
		c.Abort()
		return
	}
	c.AbortWithStatusJSON(http.StatusUnauthorized, gin.H{"code": 1, "message": "请先加入房间"})
}

func (s *roomStore) lookup(code string) *room {
	if !validCode(code) {
		return nil
	}
	dir := filepath.Join(s.dir, codeKey(code))
	s.mu.Lock()
	defer s.mu.Unlock()
	if r := s.active[dir]; r != nil {
		return r
	}
	id, err := os.ReadFile(filepath.Join(dir, "id"))
	if err != nil || len(id) == 0 {
		return nil
	}
	r := &room{
		id: string(id), dir: filepath.Join(dir, "files"),
		broker: EventBroker{clients: make(map[chan string]bool)},
	}
	s.active[dir] = r
	return r
}

func currentRoom(c *gin.Context) *room {
	return c.MustGet("room").(*room)
}
