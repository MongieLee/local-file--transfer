package main

import (
	"crypto/rand"
	"encoding/json"
	"net/http"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/gin-gonic/gin"
)

const clipboardCapacity = 200
const clipboardCharacterLimit = 10000

type ClipboardItem struct {
	ID        string    `json:"id"`
	Content   string    `json:"content"`
	CreatedAt time.Time `json:"createdAt"`
	ExpiresAt time.Time `json:"expiresAt"`
}

func clipboardDir(r *room) string {
	return filepath.Join(filepath.Dir(r.dir), "clipboard")
}

func readClipboardItem(path string) (ClipboardItem, error) {
	info, err := os.Lstat(path)
	if err != nil {
		return ClipboardItem{}, err
	}
	if !info.Mode().IsRegular() {
		return ClipboardItem{}, os.ErrNotExist
	}
	data, err := os.ReadFile(path)
	if err != nil {
		return ClipboardItem{}, err
	}
	var item ClipboardItem
	if err := json.Unmarshal(data, &item); err != nil {
		return ClipboardItem{}, err
	}
	item.ID = strings.TrimSuffix(info.Name(), ".json")
	item.CreatedAt = info.ModTime()
	item.ExpiresAt = info.ModTime().Add(fileRetention)
	return item, nil
}

func (s *roomStore) listClipboard(c *gin.Context) {
	s.fileMu.Lock()
	defer s.fileMu.Unlock()
	dir := clipboardDir(currentRoom(c))
	entries, err := os.ReadDir(dir)
	if err != nil && !os.IsNotExist(err) {
		c.JSON(http.StatusInternalServerError, gin.H{"code": 1, "message": "读取共享记录失败"})
		return
	}
	now := time.Now()
	items := make([]ClipboardItem, 0, len(entries))
	for _, entry := range entries {
		if !entry.Type().IsRegular() || !strings.HasSuffix(entry.Name(), ".json") {
			continue
		}
		item, err := readClipboardItem(filepath.Join(dir, entry.Name()))
		if err != nil {
			c.JSON(http.StatusInternalServerError, gin.H{"code": 1, "message": "读取共享记录失败"})
			return
		}
		if item.ExpiresAt.After(now) {
			items = append(items, item)
		}
	}
	sort.Slice(items, func(i, j int) bool {
		if items[i].CreatedAt.Equal(items[j].CreatedAt) {
			return items[i].ID > items[j].ID
		}
		return items[i].CreatedAt.After(items[j].CreatedAt)
	})
	c.JSON(http.StatusOK, gin.H{"code": 0, "data": items})
}

func saveClipboardItem(dir, content string) (ClipboardItem, error) {
	if err := os.MkdirAll(dir, 0700); err != nil {
		return ClipboardItem{}, err
	}
	file, err := os.CreateTemp(dir, ".clipboard-")
	if err != nil {
		return ClipboardItem{}, err
	}
	defer os.Remove(file.Name())
	if err := json.NewEncoder(file).Encode(struct {
		Content string `json:"content"`
	}{content}); err != nil {
		file.Close()
		return ClipboardItem{}, err
	}
	if err := file.Close(); err != nil {
		return ClipboardItem{}, err
	}
	path := filepath.Join(dir, rand.Text()+".json")
	if err := os.Rename(file.Name(), path); err != nil {
		return ClipboardItem{}, err
	}
	item, err := readClipboardItem(path)
	if err == nil {
		err = trimClipboard(dir, item.ID)
	}
	if err != nil {
		os.Remove(path)
		return ClipboardItem{}, err
	}
	return item, nil
}

// Called under fileMu so simultaneous senders cannot exceed the per-room cap.
func trimClipboard(dir, newestID string) error {
	entries, err := os.ReadDir(dir)
	if err != nil {
		return err
	}
	type candidate struct {
		path     string
		modified time.Time
	}
	older := make([]candidate, 0, len(entries))
	for _, entry := range entries {
		if !entry.Type().IsRegular() || !strings.HasSuffix(entry.Name(), ".json") || entry.Name() == newestID+".json" {
			continue
		}
		info, err := entry.Info()
		if err != nil {
			return err
		}
		older = append(older, candidate{filepath.Join(dir, entry.Name()), info.ModTime()})
	}
	sort.Slice(older, func(i, j int) bool {
		if older[i].modified.Equal(older[j].modified) {
			return older[i].path < older[j].path
		}
		return older[i].modified.Before(older[j].modified)
	})
	for index := 0; index <= len(older)-clipboardCapacity; index++ {
		if err := os.Remove(older[index].path); err != nil && !os.IsNotExist(err) {
			return err
		}
	}
	return nil
}

func (s *roomStore) addClipboard(c *gin.Context) {
	c.Request.Body = http.MaxBytesReader(c.Writer, c.Request.Body, 12*clipboardCharacterLimit+1024)
	var req struct {
		Content string `json:"content"`
	}
	if err := c.ShouldBindJSON(&req); err != nil || strings.TrimSpace(req.Content) == "" {
		c.JSON(http.StatusBadRequest, gin.H{"code": 1, "message": "请输入要共享的文字"})
		return
	}
	if utf8.RuneCountInString(req.Content) > clipboardCharacterLimit {
		c.JSON(http.StatusBadRequest, gin.H{"code": 1, "message": "每条记录最多 10,000 个字符"})
		return
	}
	r := currentRoom(c)
	s.fileMu.Lock()
	item, err := saveClipboardItem(clipboardDir(r), req.Content)
	s.fileMu.Unlock()
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"code": 1, "message": "保存共享记录失败"})
		return
	}
	payload, _ := json.Marshal(gin.H{"action": "create", "item": item})
	r.broker.Broadcast("clipboard", string(payload))
	c.JSON(http.StatusOK, gin.H{"code": 0, "data": item})
}

func (s *roomStore) deleteClipboard(c *gin.Context) {
	id := c.Param("id")
	if id != filepath.Base(id) || strings.ContainsAny(id, "./\\") {
		c.JSON(http.StatusBadRequest, gin.H{"code": 1, "message": "记录编号无效"})
		return
	}
	r := currentRoom(c)
	s.fileMu.Lock()
	path := filepath.Join(clipboardDir(r), id+".json")
	item, err := readClipboardItem(path)
	if err == nil && !item.ExpiresAt.After(time.Now()) {
		err = os.ErrNotExist
	}
	if err == nil {
		err = os.Remove(path)
	}
	s.fileMu.Unlock()
	if os.IsNotExist(err) {
		c.JSON(http.StatusNotFound, gin.H{"code": 1, "message": "记录不存在或已过期"})
		return
	}
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"code": 1, "message": "删除共享记录失败"})
		return
	}
	r.broker.Broadcast("clipboard", `{"action":"delete"}`)
	c.JSON(http.StatusOK, gin.H{"code": 0})
}
