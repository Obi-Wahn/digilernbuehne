package server

import (
	"sync"
	"time"
)

// limiter zählt Fehlversuche je IP-Adresse (z. B. falsche PIN oder falscher
// Raumcode) und sperrt eine Adresse nach zu vielen Fehlversuchen für eine
// Weile. Die Liste ist in der Größe begrenzt und wird regelmäßig
// aufgeräumt, damit viele verschiedene Adressen den Speicher nicht füllen.
type limiter struct {
	max    int           // so viele Fehlversuche führen zur Sperre
	window time.Duration // Fehlversuche, die länger zurückliegen, verfallen
	lock   time.Duration // Dauer der Sperre
	size   int           // höchstens so viele Adressen werden gemerkt

	now func() time.Time

	mu sync.Mutex
	m  map[string]*failState
}

type failState struct {
	count int
	last  time.Time // letzter Fehlversuch
	until time.Time // gesperrt bis
}

func newLimiter(max int, window, lock time.Duration, size int) *limiter {
	return &limiter{max: max, window: window, lock: lock, size: size, now: time.Now, m: map[string]*failState{}}
}

// Blocked meldet, ob ip gerade gesperrt ist.
func (l *limiter) Blocked(ip string) bool {
	l.mu.Lock()
	defer l.mu.Unlock()
	f := l.m[ip]
	return f != nil && l.now().Before(f.until)
}

// Fail zählt einen Fehlversuch von ip. Es meldet true, wenn ip dadurch
// gesperrt wird.
func (l *limiter) Fail(ip string) bool {
	l.mu.Lock()
	defer l.mu.Unlock()
	now := l.now()
	f := l.m[ip]
	if f == nil {
		l.makeRoomLocked(now)
		f = &failState{}
		l.m[ip] = f
	}
	if now.Sub(f.last) > l.window {
		f.count = 0
	}
	f.count++
	f.last = now
	if f.count >= l.max {
		f.count = 0
		f.until = now.Add(l.lock)
		return true
	}
	return false
}

// Reset vergisst die Fehlversuche von ip (z. B. nach richtiger PIN).
func (l *limiter) Reset(ip string) {
	l.mu.Lock()
	defer l.mu.Unlock()
	delete(l.m, ip)
}

// Cleanup entfernt Adressen, deren Sperre abgelaufen ist und deren letzter
// Fehlversuch verfallen ist.
func (l *limiter) Cleanup() {
	l.mu.Lock()
	defer l.mu.Unlock()
	l.cleanupLocked(l.now())
}

func (l *limiter) cleanupLocked(now time.Time) {
	for ip, f := range l.m {
		if !now.Before(f.until) && now.Sub(f.last) > l.window {
			delete(l.m, ip)
		}
	}
}

// makeRoomLocked sorgt dafür, dass eine weitere Adresse Platz hat. Ist die
// Liste auch nach dem Aufräumen voll, werden zuerst nicht gesperrte
// Adressen vergessen, notfalls auch gesperrte.
func (l *limiter) makeRoomLocked(now time.Time) {
	if len(l.m) < l.size {
		return
	}
	l.cleanupLocked(now)
	for ip, f := range l.m {
		if len(l.m) < l.size {
			return
		}
		if !now.Before(f.until) {
			delete(l.m, ip)
		}
	}
	for ip := range l.m {
		if len(l.m) < l.size {
			return
		}
		delete(l.m, ip)
	}
}

// len liefert die Zahl der gemerkten Adressen (für Tests).
func (l *limiter) len() int {
	l.mu.Lock()
	defer l.mu.Unlock()
	return len(l.m)
}
