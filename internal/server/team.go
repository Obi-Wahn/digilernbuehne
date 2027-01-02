package server

import (
	"errors"
	"net/http"
	"strconv"

	"github.com/obi-wahn/digilernbuehne/internal/room"
	"github.com/obi-wahn/digilernbuehne/internal/store"
)

// Team-Teaching: andere Lehrkräfte zu einer Tafel einladen (internal/room/team.go).
// Eingeladen wird mit dem genauen Namen. Eine Liste aller Konten bekommt
// niemand außer der Verwaltung zu sehen.

func (s *Server) teamRoutes() {
	s.mux.HandleFunc("POST /api/rooms/{code}/lehrkraefte", s.handleInvite)
	s.mux.HandleFunc("DELETE /api/rooms/{code}/lehrkraefte/{id}", s.handleUninvite)
}

// ownerOnly lässt nur die Lehrkraft durch, der die Tafel gehört.
func ownerOnly(w http.ResponseWriter, t Teacher, rm *room.Room) bool {
	if rm.Owner() != t.ID {
		writeError(w, http.StatusForbidden, "das darf nur, wem die Tafel gehört")
		return false
	}
	return true
}

func (s *Server) handleInvite(w http.ResponseWriter, r *http.Request) {
	t, ok := s.teacher(w, r)
	if !ok {
		return
	}
	rm, ok := s.teamRoom(w, t, r.PathValue("code"))
	if !ok || !ownerOnly(w, t, rm) {
		return
	}
	if t.ID == 0 {
		writeError(w, http.StatusConflict, "ohne Lehrer-Konten öffnen alle dieselben Tafeln")
		return
	}
	name, ok := accountName(w, r)
	if !ok {
		return
	}
	acc, err := s.accountNamed(name)
	switch {
	case errors.Is(err, store.ErrNotFound):
		writeError(w, http.StatusNotFound, "Dieses Konto gibt es hier nicht. Wer über die Schulapp-Zentrale kommt, muss die DigiLernbühne einmal geöffnet haben.")
		return
	case errors.Is(err, errSameName):
		writeError(w, http.StatusConflict, err.Error())
		return
	case err != nil:
		accountError(w, err)
		return
	}
	if acc.ID == t.ID {
		writeError(w, http.StatusBadRequest, "Das bist du selbst.")
		return
	}
	if err := rm.Invite(acc.ID, acc.Name); err != nil {
		writeError(w, http.StatusConflict, err.Error())
		return
	}
	// Das Konto kann inzwischen gelöscht worden sein.
	if _, err := s.auth.st.Account(acc.ID); err != nil {
		rm.Uninvite(acc.ID)
		accountError(w, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

var errSameName = errors.New("Diesen Namen gibt es mehrmals, so lässt sich nicht sicher einladen.")

// accountNamed sucht ein Konto nach dem angezeigten Namen, auch unter denen aus
// der Zentrale. Dort können Namen mehrfach vorkommen.
func (s *Server) accountNamed(name string) (store.Account, error) {
	list, err := s.auth.st.Accounts()
	if err != nil {
		return store.Account{}, err
	}
	var found []store.Account
	for _, a := range list {
		if store.AccountKey(a.Name) == store.AccountKey(name) {
			found = append(found, a)
		}
	}
	switch len(found) {
	case 0:
		return store.Account{}, store.ErrNotFound
	case 1:
		return found[0], nil
	}
	return store.Account{}, errSameName
}

// handleUninvite nimmt eine Einladung zurück. Eingeladene dürfen nur sich
// selbst abmelden.
func (s *Server) handleUninvite(w http.ResponseWriter, r *http.Request) {
	t, ok := s.teacher(w, r)
	if !ok {
		return
	}
	rm, ok := s.teamRoom(w, t, r.PathValue("code"))
	if !ok {
		return
	}
	id, _ := strconv.ParseInt(r.PathValue("id"), 10, 64)
	if id != t.ID && !ownerOnly(w, t, rm) {
		return
	}
	if !rm.Uninvite(id) {
		writeError(w, http.StatusNotFound, "diese Lehrkraft ist nicht (mehr) eingeladen")
		return
	}
	w.WriteHeader(http.StatusNoContent)
}
