package server

import (
	"context"
	"log"
	"sync"
	"time"

	"github.com/obi-wahn/digilernbuehne/internal/tools"
)

// Schutz vor Überlastung: Höchstzahl der Verbindungen und Tempo der
// Nachrichten. Alle Werte liegen weit über dem, was im Unterricht vorkommt.
const (
	// DefaultMaxConns ist die Höchstzahl gleichzeitiger Verbindungen.
	DefaultMaxConns = 1000
	// reservedConns bleiben zusätzlich für Lehrkraft und Tafel frei, wenn
	// Schülergeräte alle anderen Plätze belegen.
	reservedConns = 50

	// Neue Verbindungen je Adresse. Der Vorrat reicht, damit sich mehrere
	// Klassen hinter einer gemeinsamen Adresse gleichzeitig verbinden.
	connRate  = 20
	connBurst = 200
)

// msgRate liefert, wie viele Nachrichten pro Sekunde ein Gerät dauerhaft
// schicken darf und wie viele auf einmal. Wer schneller ist, wird gebremst:
// Der Server liest langsamer, es geht aber keine Nachricht verloren. Nur die
// Lehrkraft schickt viel (Whiteboard und Laserpointer etwa 25-mal, der
// Radierer bis zu 120-mal pro Sekunde).
func msgRate(role tools.Role) (perSecond, burst float64) {
	if role == tools.RoleTeacher {
		return 200, 600
	}
	// Weniger als sendBuffer, damit die Antworten auf einen Schwung immer in
	// die Warteschlange des Geräts passen.
	return 10, 20
}

// bucket ist ein Vorrat, der sich gleichmäßig wieder auffüllt. Er ist nicht
// für mehrere Goroutinen gleichzeitig gedacht.
type bucket struct {
	rate, burst float64
	tokens      float64
	last        time.Time
}

func newBucket(rate, burst float64, now time.Time) *bucket {
	return &bucket{rate: rate, burst: burst, tokens: burst, last: now}
}

func (b *bucket) refill(now time.Time) {
	b.tokens = min(b.burst, b.tokens+now.Sub(b.last).Seconds()*b.rate)
	b.last = now
}

// allow nimmt eins aus dem Vorrat, wenn noch etwas da ist.
func (b *bucket) allow(now time.Time) bool {
	b.refill(now)
	if b.tokens < 1 {
		return false
	}
	b.tokens--
	return true
}

// take nimmt eins aus dem Vorrat und liefert, wie lange vorher zu warten ist.
func (b *bucket) take(now time.Time) time.Duration {
	b.refill(now)
	b.tokens--
	if b.tokens >= 0 {
		return 0
	}
	return time.Duration(-b.tokens / b.rate * float64(time.Second))
}

// wait ist take mit Warten. Es liefert false, wenn ctx vorher endet.
func (b *bucket) wait(ctx context.Context) bool {
	d := b.take(time.Now())
	if d <= 0 {
		return true
	}
	t := time.NewTimer(d)
	defer t.Stop()
	select {
	case <-t.C:
		return true
	case <-ctx.Done():
		return false
	}
}

// connLimiter zählt die offenen Verbindungen, insgesamt und je Adresse. Eine
// Adresse bekommt höchstens die Hälfte aller Plätze, damit ein einzelnes
// Gerät nicht alle belegen kann. Eine kleinere Grenze je Adresse würde
// Schulen treffen, deren Geräte alle hinter derselben Adresse liegen.
type connLimiter struct {
	max int
	now func() time.Time

	mu    sync.Mutex
	total int
	ips   map[string]*ipConns
	// roles zählt die angemeldeten Verbindungen je Rolle (nur Statusanzeige).
	roles map[tools.Role]int
	// lastLog bremst die Hinweise im Protokoll.
	lastLog time.Time
}

type ipConns struct {
	open int
	rate *bucket
}

func newConnLimiter(max int) *connLimiter {
	if max <= 0 {
		max = DefaultMaxConns
	}
	return &connLimiter{max: max, now: time.Now, ips: map[string]*ipConns{}, roles: map[tools.Role]int{}}
}

type admission int

const (
	connOK   admission = iota
	connFull           // kein Platz mehr frei
	connFast           // zu viele neue Verbindungen in kurzer Zeit
)

// open meldet eine neue Verbindung von ip an. Nur bei connOK muss danach
// close folgen.
func (l *connLimiter) open(ip string) admission {
	l.mu.Lock()
	defer l.mu.Unlock()
	now := l.now()
	c := l.ips[ip]
	if c == nil {
		if len(l.ips) >= maxTrackedIPs {
			l.cleanupLocked(now)
		}
		if len(l.ips) >= maxTrackedIPs {
			return connFast
		}
		c = &ipConns{rate: newBucket(connRate, connBurst, now)}
		l.ips[ip] = c
	}
	if !c.rate.allow(now) {
		l.logLocked(now, "zu viele neue Verbindungen in kurzer Zeit von einer Adresse")
		return connFast
	}
	if l.total >= l.max+reservedConns || c.open >= l.perAddress() {
		l.logLocked(now, "Höchstzahl der Verbindungen erreicht")
		return connFull
	}
	l.total++
	c.open++
	return connOK
}

func (l *connLimiter) close(ip string) {
	l.mu.Lock()
	defer l.mu.Unlock()
	l.total--
	if c := l.ips[ip]; c != nil {
		c.open--
	}
}

// perAddress ist die Höchstzahl der Verbindungen von einer Adresse.
func (l *connLimiter) perAddress() int { return max(1, l.max/2) }

// count zählt eine angemeldete Verbindung der Rolle role um n weiter.
func (l *connLimiter) count(role tools.Role, n int) {
	l.mu.Lock()
	defer l.mu.Unlock()
	l.roles[role] += n
}

// usage liefert die Zahlen für die Statusanzeige, ohne Adressen zu nennen.
func (l *connLimiter) usage() deviceStatus {
	l.mu.Lock()
	defer l.mu.Unlock()
	d := deviceStatus{
		Count: l.total, Max: l.max, MaxAddress: l.perAddress(),
		Students: l.roles[tools.RoleStudent], Displays: l.roles[tools.RoleBoard], Teachers: l.roles[tools.RoleTeacher],
	}
	for _, c := range l.ips {
		d.FullestAddress = max(d.FullestAddress, c.open)
	}
	return d
}

// studentsFull meldet, dass nur noch die Plätze für Lehrkraft und Tafel frei
// sind. Die fragende Verbindung ist schon mitgezählt.
func (l *connLimiter) studentsFull() bool {
	l.mu.Lock()
	defer l.mu.Unlock()
	if l.total <= l.max {
		return false
	}
	l.logLocked(l.now(), "Höchstzahl der Verbindungen erreicht")
	return true
}

// Cleanup vergisst Adressen ohne offene Verbindung, deren Vorrat wieder voll ist.
func (l *connLimiter) Cleanup() {
	l.mu.Lock()
	defer l.mu.Unlock()
	l.cleanupLocked(l.now())
}

func (l *connLimiter) cleanupLocked(now time.Time) {
	for ip, c := range l.ips {
		c.rate.refill(now)
		if c.open == 0 && c.rate.tokens >= c.rate.burst {
			delete(l.ips, ip)
		}
	}
}

// logLocked schreibt höchstens einmal pro Minute einen Hinweis ins
// Protokoll, ohne die Adresse zu nennen.
func (l *connLimiter) logLocked(now time.Time, what string) {
	if !l.lastLog.IsZero() && now.Sub(l.lastLog) < time.Minute {
		return
	}
	l.lastLog = now
	log.Printf("Überlastungsschutz: %s (%d offen, Grenze %d)", what, l.total, l.max)
}
