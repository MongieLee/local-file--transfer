package main

import (
	"crypto/rand"
	"encoding/json"
	"fmt"
	"net"
	"net/http"
	"sort"
	"strings"
	"sync"
	"time"

	"github.com/gin-gonic/gin"
)

const deviceCookie = "pixeldrop_device"

func ensureDeviceCookie(c *gin.Context) {
	if id, _ := c.Cookie(deviceCookie); id == "" {
		http.SetCookie(c.Writer, &http.Cookie{
			Name: deviceCookie, Value: rand.Text(), Path: "/api/rooms",
			HttpOnly: true, Secure: c.Request.TLS != nil, SameSite: http.SameSiteStrictMode,
		})
	}
}

type onlineDevice struct {
	ID      int    `json:"id"`
	Name    string `json:"name"`
	Address string `json:"address"`
}

type deviceConnection struct {
	onlineDevice
	tabs int
}

type roomPresence struct {
	mu      sync.Mutex
	devices map[string]*deviceConnection
	changed chan struct{}
	nextID  int
}

func deviceName(agent string) string {
	var osName string
	switch {
	case strings.Contains(agent, "iPhone"):
		osName = "iPhone"
	case strings.Contains(agent, "iPad"):
		osName = "iPad"
	case strings.Contains(agent, "Android"):
		osName = "Android"
	case strings.Contains(agent, "Windows"):
		osName = "Windows"
	case strings.Contains(agent, "Macintosh"):
		osName = "Mac"
	case strings.Contains(agent, "Linux"):
		osName = "Linux"
	default:
		osName = "设备"
	}
	var browser string
	switch {
	case strings.Contains(agent, "MicroMessenger/"):
		browser = "微信"
	case strings.Contains(agent, "Edg/") || strings.Contains(agent, "EdgiOS/") || strings.Contains(agent, "EdgA/"):
		browser = "Edge"
	case strings.Contains(agent, "Firefox/") || strings.Contains(agent, "FxiOS/"):
		browser = "Firefox"
	case strings.Contains(agent, "Chrome/") || strings.Contains(agent, "CriOS/"):
		browser = "Chrome"
	case strings.Contains(agent, "Safari/"):
		browser = "Safari"
	default:
		browser = "浏览器"
	}
	return osName + " · " + browser
}

// Closing a shared channel wakes every subscriber. Each one reads the latest
// snapshot, even if several changes happened while it was writing a response.
func (p *roomPresence) notify() {
	if p.changed != nil {
		close(p.changed)
	}
	p.changed = make(chan struct{})
}

func (p *roomPresence) connect(key, address, agent string) int {
	p.mu.Lock()
	defer p.mu.Unlock()
	if d := p.devices[key]; d != nil {
		d.tabs++
		return d.ID
	}
	if p.devices == nil {
		p.devices = make(map[string]*deviceConnection)
	}
	p.nextID++
	p.devices[key] = &deviceConnection{onlineDevice{p.nextID, deviceName(agent), address}, 1}
	p.notify()
	return p.nextID
}

func (p *roomPresence) disconnect(key string) {
	p.mu.Lock()
	defer p.mu.Unlock()
	d := p.devices[key]
	d.tabs--
	if d.tabs == 0 {
		delete(p.devices, key)
		p.notify()
	}
}

func (p *roomPresence) snapshot() ([]onlineDevice, <-chan struct{}) {
	p.mu.Lock()
	defer p.mu.Unlock()
	list := make([]onlineDevice, 0, len(p.devices))
	for _, d := range p.devices {
		list = append(list, d.onlineDevice)
	}
	sort.Slice(list, func(i, j int) bool { return list[i].ID < list[j].ID })
	return list, p.changed
}

func roomEvents(c *gin.Context) {
	r := currentRoom(c)
	address, _, err := net.SplitHostPort(c.Request.RemoteAddr)
	if err != nil {
		address = c.Request.RemoteAddr
	}
	key, _ := c.Cookie(deviceCookie)
	if key == "" {
		key = address + "|" + c.Request.UserAgent()
	}
	ch := r.broker.Subscribe()
	defer r.broker.Unsubscribe(ch)
	self := r.presence.connect(key, address, c.Request.UserAgent())
	defer r.presence.disconnect(key)

	c.Header("Content-Type", "text/event-stream")
	c.Header("X-Accel-Buffering", "no")
	writer := http.NewResponseController(c.Writer)
	send := func(message string) bool {
		_ = writer.SetWriteDeadline(time.Now().Add(10 * time.Second))
		if _, err := c.Writer.WriteString(message); err != nil {
			return false
		}
		return writer.Flush() == nil
	}
	defer writer.SetWriteDeadline(time.Time{})
	heartbeat := time.NewTicker(15 * time.Second)
	defer heartbeat.Stop()
	var changed <-chan struct{}
	for {
		if changed == nil {
			var devices []onlineDevice
			devices, changed = r.presence.snapshot()
			data, _ := json.Marshal(gin.H{"devices": devices, "self": self})
			if !send(fmt.Sprintf("event: devices\ndata: %s\n\n", data)) {
				return
			}
		}
		select {
		case <-changed:
			changed = nil
		case msg := <-ch:
			if !send(msg) {
				return
			}
		case <-heartbeat.C:
			touchRoom(r, time.Now())
			if !send(": heartbeat\n\n") {
				return
			}
		case <-c.Request.Context().Done():
			return
		}
	}
}
