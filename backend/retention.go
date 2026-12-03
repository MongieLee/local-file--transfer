package main

import (
	"log"
	"os"
	"path/filepath"
	"time"
)

const fileRetention = 72 * time.Hour
const roomIdleRetention = 72 * time.Hour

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
		expiry := s.retireRoom(roomDir, now)
		if expiry.After(now) && expiry.Before(next) {
			next = expiry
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

// Admission and request leases are serialized with destruction. Active uploads,
// downloads and event streams hold a lease through their entire response.
func (s *roomStore) retireRoom(dir string, now time.Time) time.Time {
	s.mu.Lock()
	defer s.mu.Unlock()
	if r := s.active[dir]; r != nil && r.requests > 0 {
		return time.Time{}
	}
	info, err := os.Stat(filepath.Join(dir, "id"))
	if err != nil {
		return time.Time{}
	}
	expiry := info.ModTime().Add(roomIdleRetention)
	if expiry.After(now) {
		return expiry
	}
	s.fileMu.Lock()
	defer s.fileMu.Unlock()
	for _, name := range []string{"files", "clipboard"} {
		entries, err := os.ReadDir(filepath.Join(dir, name))
		if err != nil && !os.IsNotExist(err) {
			return time.Time{}
		}
		if len(entries) > 0 {
			return time.Time{}
		}
	}
	// Keep a tiny retirement marker so a retired six-character code is never
	// assigned to a new room. Old invitations therefore stay invalid.
	if err := os.WriteFile(filepath.Join(dir, "retired"), nil, 0600); err != nil {
		log.Printf("标记解散房间失败: %v", err)
		return time.Time{}
	}
	if err := os.Remove(filepath.Join(dir, "id")); err != nil {
		log.Printf("解散房间失败: %v", err)
		return time.Time{}
	}
	for _, name := range []string{"files", "clipboard"} {
		_ = os.Remove(filepath.Join(dir, name))
	}
	delete(s.active, dir)
	return time.Time{}
}
