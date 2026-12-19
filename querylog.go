package main

import (
	"sync"
	"time"
)

// QEntry — sorgu günlüğündeki tek kayıt.
type QEntry struct {
	Time    time.Time `json:"time"`
	Name    string    `json:"name"`
	Type    string    `json:"type"`
	Blocked bool      `json:"blocked"`
	Source  string    `json:"source"` // "kural" | "önbellek" | "doh" | "hata"
	Ms      int64     `json:"ms"`
}

// queryLog — son N sorgunun halka tamponu (bellekte; diske yazılmaz).
type queryLog struct {
	mu  sync.Mutex
	buf []QEntry
	max int
}

func newQueryLog(max int) *queryLog {
	if max <= 0 {
		max = 200
	}
	return &queryLog{max: max}
}

func (l *queryLog) add(e QEntry) {
	l.mu.Lock()
	if len(l.buf) < l.max {
		l.buf = append(l.buf, e)
	} else {
		copy(l.buf, l.buf[1:])
		l.buf[len(l.buf)-1] = e
	}
	l.mu.Unlock()
}

// list: en yeni kayıt başta olacak şekilde kopya döndürür.
func (l *queryLog) list() []QEntry {
	l.mu.Lock()
	defer l.mu.Unlock()
	out := make([]QEntry, 0, len(l.buf))
	for i := len(l.buf) - 1; i >= 0; i-- {
		out = append(out, l.buf[i])
	}
	return out
}

func (l *queryLog) clear() {
	l.mu.Lock()
	l.buf = nil
	l.mu.Unlock()
}
