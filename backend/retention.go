package main

import (
	"log"
	"os"
	"path/filepath"
	"time"
)

const fileRetention = 72 * time.Hour

func expired(info os.FileInfo, now time.Time) bool {
	return !info.ModTime().Add(fileRetention).After(now)
}

// Scan all rooms, including ones with no connected clients. Wake at the
// earliest known expiry or in an hour to pick up files added since this scan.
func (s *roomStore) cleanExpired(now time.Time) time.Time {
	next := now.Add(time.Hour)
	rooms, err := os.ReadDir(s.dir)
	if err != nil {
		log.Printf("读取房间目录失败: %v", err)
		return next
	}
	for _, roomEntry := range rooms {
		if !roomEntry.IsDir() {
			continue
		}
		roomDir := filepath.Join(s.dir, roomEntry.Name())
		for _, resource := range []string{"files", "clipboard"} {
			dir := filepath.Join(roomDir, resource)
			info, err := os.Lstat(dir)
			if err != nil || !info.IsDir() {
				if err != nil && !os.IsNotExist(err) {
					log.Printf("检查房间文件目录失败: %v", err)
				}
				continue
			}
			files, err := os.ReadDir(dir)
			if err != nil {
				log.Printf("读取房间文件失败: %v", err)
				continue
			}
			removed := false
			for _, entry := range files {
				if !entry.Type().IsRegular() {
					continue
				}
				expiresAt, deleted := s.checkExpiry(filepath.Join(dir, entry.Name()), now)
				if expiresAt.After(now) && expiresAt.Before(next) {
					next = expiresAt
				}
				removed = removed || deleted
			}
			if removed {
				s.mu.Lock()
				r := s.active[roomDir]
				s.mu.Unlock()
				if r != nil {
					r.broker.Broadcast(resource, `{"action":"expire"}`)
				}
			}
		}
	}
	return next
}

func (s *roomStore) checkExpiry(path string, now time.Time) (time.Time, bool) {
	s.fileMu.Lock()
	defer s.fileMu.Unlock()
	info, err := os.Lstat(path)
	if err != nil {
		if !os.IsNotExist(err) {
			log.Printf("检查文件期限失败: %v", err)
		}
		return time.Time{}, false
	}
	if !info.Mode().IsRegular() || !expired(info, now) {
		return info.ModTime().Add(fileRetention), false
	}
	if err := os.Remove(path); err != nil {
		if !os.IsNotExist(err) {
			log.Printf("清理过期文件失败: %v", err)
		}
		return time.Time{}, false
	}
	return time.Time{}, true
}
