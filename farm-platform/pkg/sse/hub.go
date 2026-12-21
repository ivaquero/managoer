// Package sse 提供进程内的 SSE 主题订阅与广播中心。
package sse

import (
	"encoding/json"
	"sync"
	"time"
)

// Event 是一条推送给客户端的预警事件。
type Event struct {
	Topic string    `json:"topic"`
	Type  string    `json:"type"`
	Title string    `json:"title"`
	Body  string    `json:"body,omitempty"`
	At    time.Time `json:"at"`
}

type subscriber struct {
	topics map[string]bool
	ch     chan Event
}

// Hub 管理订阅者并按主题扇出事件。所有方法并发安全。
type Hub struct {
	mu     sync.RWMutex
	subs   map[*subscriber]struct{}
	buffer int
}

// NewHub 创建广播中心；buffer 为每个订阅者的缓冲队列长度。
func NewHub(buffer int) *Hub {
	if buffer <= 0 {
		buffer = 16
	}
	return &Hub{subs: make(map[*subscriber]struct{}), buffer: buffer}
}

// Subscribe 订阅给定主题（空表示全部），返回事件通道与取消函数。
func (h *Hub) Subscribe(topics ...string) (<-chan Event, func()) {
	s := &subscriber{topics: make(map[string]bool), ch: make(chan Event, h.buffer)}
	for _, t := range topics {
		if t != "" {
			s.topics[t] = true
		}
	}
	h.mu.Lock()
	h.subs[s] = struct{}{}
	h.mu.Unlock()
	return s.ch, func() {
		h.mu.Lock()
		if _, ok := h.subs[s]; ok {
			delete(h.subs, s)
			close(s.ch)
		}
		h.mu.Unlock()
	}
}

// Publish 向订阅了该主题（或订阅全部）的客户端投递事件；慢客户端丢事件不阻塞。
func (h *Hub) Publish(ev Event) {
	if ev.At.IsZero() {
		ev.At = time.Now()
	}
	h.mu.RLock()
	defer h.mu.RUnlock()
	for s := range h.subs {
		if len(s.topics) > 0 && !s.topics[ev.Topic] {
			continue
		}
		select {
		case s.ch <- ev:
		default:
		}
	}
}

// Count 返回当前订阅者数量，用于连接数监控。
func (h *Hub) Count() int {
	h.mu.RLock()
	defer h.mu.RUnlock()
	return len(h.subs)
}

// Marshal 将事件序列化为单行 JSON，供 SSE data 字段使用。
func (ev Event) Marshal() string {
	b, _ := json.Marshal(ev)
	return string(b)
}
