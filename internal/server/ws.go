package server

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"net/http"
	"regexp"
	"strings"
	"sync"
	"sync/atomic"
	"time"
	"unicode"
	"unicode/utf8"

	"github.com/coder/websocket"

	"github.com/obi-wahn/digilernbuehne/internal/room"
	"github.com/obi-wahn/digilernbuehne/internal/tools"
	"github.com/obi-wahn/digilernbuehne/internal/tools/schulapps"
)

const (
	maxMessageBytes = 16 << 10
	sendBuffer      = 32
	maxNameRunes    = 24
	helloTimeout    = 10 * time.Second
	writeTimeout    = 10 * time.Second
)

// hello ist die erste Nachricht jedes Clients.
type hello struct {
	Type     string     `json:"type"`
	Role     tools.Role `json:"role"`
	Room     string     `json:"room"`
	Token    string     `json:"token,omitempty"`    // Lehrkraft
	Name     string     `json:"name,omitempty"`     // Schüler
	Kind     string     `json:"kind,omitempty"`     // Schüler: Anmeldung über die Zentrale
	ClientID string     `json:"clientId,omitempty"` // zum Wiederverbinden
	Display  string     `json:"display,omitempty"`  // Tafel: bisheriger Anzeigecode
}

type welcome struct {
	Type     string     `json:"type"` // "welcome"
	Role     tools.Role `json:"role"`
	Room     string     `json:"room"`
	ClientID string     `json:"clientId"`
	JoinURL  string     `json:"joinUrl"`
	BoardURL string     `json:"boardUrl"`
}

// wsClient ist ein über WebSocket verbundenes Gerät.
type wsClient struct {
	actor tools.Actor
	send  chan []byte
	// overflow wird geschlossen, wenn der Client nicht mehr hinterherkommt.
	overflow chan struct{}
	// ending wird geschlossen, wenn der Raum beendet wurde.
	ending  chan struct{}
	endOnce sync.Once
	// left: Der Schüler hat die Tafel verlassen oder wurde abgemeldet; sonst
	// gilt das Ende der Verbindung als Abbruch (siehe room.Leave).
	left atomic.Bool
}

func (c *wsClient) End(msg []byte) {
	c.endOnce.Do(func() {
		c.Send(msg)
		close(c.ending)
	})
}

func (c *wsClient) Actor() tools.Actor { return c.actor }

func (c *wsClient) Send(msg []byte) {
	select {
	case c.send <- msg:
	default:
		select {
		case <-c.overflow:
		default:
			close(c.overflow)
		}
	}
}

var clientIDPattern = regexp.MustCompile(`^[A-Za-z0-9_-]{8,64}$`)

func newClientID() string {
	b := make([]byte, 12)
	rand.Read(b)
	return hex.EncodeToString(b)
}

// cleanName entfernt Steuerzeichen und kürzt den Namen.
func cleanName(s string) string {
	s = strings.Map(func(r rune) rune {
		if unicode.IsSpace(r) {
			return ' '
		}
		if unicode.IsControl(r) || unicode.Is(unicode.Cf, r) {
			return -1
		}
		return r
	}, s)
	s = strings.Join(strings.Fields(s), " ")
	if utf8.RuneCountInString(s) > maxNameRunes {
		s = string([]rune(s)[:maxNameRunes])
	}
	return s
}

func closeWithError(ctx context.Context, conn *websocket.Conn, msg string) {
	b, _ := json.Marshal(map[string]any{"type": "error", "fatal": true, "message": msg})
	conn.Write(ctx, websocket.MessageText, b)
	conn.Close(websocket.StatusPolicyViolation, "")
}

// errBusy ist die Meldung, wenn der Server keine Verbindung mehr annimmt.
const errBusy = "Der Server ist gerade ausgelastet. Neuer Versuch in ein paar Sekunden."

// closeBusy weist eine Verbindung ab. Der Client versucht es mit wachsendem
// Abstand von selbst wieder.
func closeBusy(ctx context.Context, conn *websocket.Conn) {
	ctx, cancel := context.WithTimeout(ctx, writeTimeout)
	defer cancel()
	conn.Write(ctx, websocket.MessageText, mustMarshal(map[string]any{"type": "error", "message": errBusy}))
	conn.Close(websocket.StatusTryAgainLater, "ausgelastet")
}

func (s *Server) handleWS(w http.ResponseWriter, r *http.Request) {
	ip := clientIP(r)
	adm := s.conns.open(ip)
	switch adm {
	case connFast:
		// So früh und billig wie möglich ablehnen.
		http.Error(w, errBusy, http.StatusTooManyRequests)
		return
	case connOK:
		defer s.conns.close(ip)
	}
	// Ohne Optionen prüft websocket.Accept, dass die Seite vom selben Host
	// stammt (Origin), damit fremde Webseiten keine Verbindung aufbauen.
	conn, err := websocket.Accept(w, r, nil)
	if err != nil {
		return
	}
	defer conn.CloseNow()
	conn.SetReadLimit(maxMessageBytes)
	ctx := r.Context()
	if adm == connFull {
		closeBusy(ctx, conn)
		return
	}

	helloCtx, cancel := context.WithTimeout(ctx, helloTimeout)
	_, data, err := conn.Read(helloCtx)
	cancel()
	if err != nil {
		return
	}
	var h hello
	if err := json.Unmarshal(data, &h); err != nil || h.Type != "hello" || !h.Role.Valid() {
		closeWithError(ctx, conn, "ungültige Anmeldung")
		return
	}

	actor := tools.Actor{Role: h.Role, ClientID: h.ClientID}
	// Kennungen mit zentralePrefix vergibt nur der Server.
	if !clientIDPattern.MatchString(actor.ClientID) || strings.HasPrefix(actor.ClientID, zentralePrefix) {
		actor.ClientID = newClientID()
	}

	var rm *room.Room
	var kindTok string
	var teacher Teacher
	var sess *session
	switch h.Role {
	case tools.RoleBoard:
		// Die Tafel übernimmt einen bestehenden Raum (ihren bisherigen oder
		// einen zugewiesenen). Sonst wartet sie als Anzeige, siehe unten.
		// Ein unbekannter Code zählt als Fehlversuch; ist die Adresse
		// gesperrt, wartet die Tafel einfach als Anzeige.
		if room.NormalizeCode(h.Room) != "" {
			rm, _, _ = s.lookupRoom(r, h.Room)
		}
	case tools.RoleTeacher:
		var ok bool
		if teacher, sess, ok = s.auth.session(h.Token); !ok || teacher.StartPIN {
			closeWithError(ctx, conn, errLoginExpired)
			return
		}
		actor.Account, actor.Name = teacher.ID, teacher.Name
	case tools.RoleStudent:
		if s.conns.studentsFull() {
			closeBusy(ctx, conn)
			return
		}
		actor.Name = cleanName(h.Name)
		if kname, klasse, ok := s.zentrale.kind(h.Kind, time.Now()); ok {
			if rm, _ = s.hub.Get(h.Room); rm != nil {
				if id, _ := rm.Klasse(); id == klasse.ID {
					// Kind aus der Zentrale in der Tafel seiner Klasse: Name aus der Zentrale.
					if kname != "" {
						actor.Name = kname
					}
					kindTok = h.Kind
					// Dasselbe Kind bekommt auch nach geschlossenem Tab oder
					// auf einem anderen Gerät seine Angaben zurück.
					if id := s.zentrale.clientID(kindTok, rm.Code); id != "" {
						actor.ClientID = id
					}
				} else {
					rm = nil // andere Tafel: wie ein Gast mit Raumcode
				}
			}
		}
		if actor.Name == "" {
			closeWithError(ctx, conn, "Bitte gib einen Namen oder ein Kürzel ein")
			return
		}
	}
	if rm == nil && h.Role != tools.RoleBoard {
		var ok, blocked bool
		if h.Role == tools.RoleTeacher {
			// Angemeldet: keine Bremse nötig.
			if rm, ok = s.hub.Get(h.Room); ok && !rm.MaySteer(teacher.ID) {
				ok = false // wie eine unbekannte Tafel, verrät also nichts
			}
		} else {
			rm, ok, blocked = s.lookupRoom(r, h.Room)
		}
		if blocked {
			closeWithError(ctx, conn, errTooManyCodes)
			return
		}
		if !ok {
			closeWithError(ctx, conn, "Diese Tafel gibt es nicht (mehr). Bitte Code prüfen.")
			return
		}
	}

	s.conns.count(actor.Role, 1)
	defer s.conns.count(actor.Role, -1)

	c := &wsClient{actor: actor, send: make(chan []byte, sendBuffer), overflow: make(chan struct{}), ending: make(chan struct{})}
	if sess != nil {
		s.live.add(c, sess)
		defer s.live.remove(c)
	}
	if kindTok != "" {
		s.zentrale.verbunden(kindTok, c, true)
		defer s.zentrale.verbunden(kindTok, c, false)
	}
	ctx, cancelConn := context.WithCancel(ctx)
	defer cancelConn()
	go s.writeLoop(ctx, cancelConn, conn, c)

	// Ein einziger Leser für die ganze Verbindung, damit auch eine wartende
	// Anzeige ein Trennen sofort bemerkt.
	incoming := make(chan []byte)
	rate, burst := msgRate(actor.Role)
	go func() {
		defer cancelConn()
		tempo := newBucket(rate, burst, time.Now())
		for {
			_, data, err := conn.Read(ctx)
			if err != nil || !tempo.wait(ctx) {
				return
			}
			select {
			case incoming <- data:
			case <-ctx.Done():
				return
			}
		}
	}()

	if rm == nil {
		// Wartende Anzeige: zeigt Datum und Uhrzeit, bis die Lehrkraft ihr
		// eine Tafel zuweist.
		if rm = s.waitForBoard(ctx, c, h.Display, incoming); rm == nil {
			return
		}
	}

	hi := mustMarshal(welcome{"welcome", actor.Role, rm.Code, actor.ClientID, s.joinURL(r, rm.Code), s.boardURL(r, rm.Code)})
	if err := rm.Join(c, hi); err != nil {
		// Schüler kommen zurück zur Eingabe des Raumcodes. Eine Anzeige
		// versucht es weiter, bis Platz ist.
		c.End(mustMarshal(map[string]any{"type": "error", "fatal": actor.Role == tools.RoleStudent, "message": err.Error()}))
		<-ctx.Done()
		return
	}
	defer func() {
		if c.left.Load() {
			rm.Dismiss(c)
		} else {
			rm.Leave(c)
		}
	}()

	for {
		select {
		case <-ctx.Done():
			return
		case data := <-incoming:
			var m room.Message
			if err := json.Unmarshal(data, &m); err != nil || m.Type != "action" {
				c.Send([]byte(`{"type":"error","message":"ungültige Nachricht"}`))
				continue
			}
			if m.Tool == "" && m.Action == "leave" && actor.Role == tools.RoleStudent {
				c.left.Store(true)
				return
			}
			if m.Tool == schulapps.ID && m.Action == "address" && !teacher.mayManage() && actor.Role == tools.RoleTeacher {
				c.Send([]byte(`{"type":"error","message":"Die Adresse der Zentrale ändert nur die Verwaltung."}`))
				continue
			}
			rm.Handle(c, m)
		}
	}
}

// waitForBoard meldet c als wartende Anzeige an und liefert den Raum, sobald
// die Lehrkraft einen zuweist. Bei getrennter Verbindung liefert es nil.
func (s *Server) waitForBoard(ctx context.Context, c *wsClient, preferred string, incoming <-chan []byte) *room.Room {
	w := s.displays.add(preferred)
	defer s.displays.remove(w)
	c.Send(mustMarshal(map[string]any{"type": "standby", "display": w.code, "serverTime": time.Now().UnixMilli()}))
	for {
		select {
		case <-ctx.Done():
			return nil
		case <-incoming:
			// Eine wartende Anzeige hat nichts zu sagen.
		case code := <-w.assign:
			if rm, ok := s.hub.Get(code); ok {
				return rm
			}
		}
	}
}

func mustMarshal(v any) []byte {
	b, _ := json.Marshal(v)
	return b
}

func (s *Server) writeLoop(ctx context.Context, cancel context.CancelFunc, conn *websocket.Conn, c *wsClient) {
	defer cancel()
	ping := time.NewTicker(30 * time.Second)
	defer ping.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-c.overflow:
			conn.Close(websocket.StatusTryAgainLater, "zu langsam")
			return
		case <-c.ending:
			// Noch wartende Nachrichten (zuletzt die Abschlussnachricht) senden.
			for {
				select {
				case msg := <-c.send:
					wctx, wcancel := context.WithTimeout(ctx, writeTimeout)
					err := conn.Write(wctx, websocket.MessageText, msg)
					wcancel()
					if err != nil {
						return
					}
					continue
				default:
				}
				break
			}
			conn.Close(websocket.StatusNormalClosure, "beendet")
			return
		case msg := <-c.send:
			wctx, wcancel := context.WithTimeout(ctx, writeTimeout)
			err := conn.Write(wctx, websocket.MessageText, msg)
			wcancel()
			if err != nil {
				return
			}
		case <-ping.C:
			pctx, pcancel := context.WithTimeout(ctx, writeTimeout)
			err := conn.Ping(pctx)
			pcancel()
			if err != nil && !errors.Is(err, context.Canceled) {
				return
			}
		}
	}
}
