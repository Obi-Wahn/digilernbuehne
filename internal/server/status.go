package server

import (
	"net/http"
	"time"
)

// Die Statusanzeige („Serverstatus“ in der Lehrkraft-Ansicht) zeigt nur
// Zahlen: keine Namen, Raumcodes, IP-Adressen oder die Adresse der Zentrale.
type statusInfo struct {
	Version string `json:"version"`
	// Uptime ist die Laufzeit in Sekunden. Einen Zeitpunkt zu schicken wäre
	// auf Rechnern ohne eigene Uhr (Raspberry Pi) nach dem Start oft falsch.
	Uptime  int64         `json:"uptime"`
	Boards  boardStatus   `json:"boards"`
	Devices deviceStatus  `json:"devices"`
	Storage storageStatus `json:"storage"`
	Hub     hubStatus     `json:"hub"`
}

type boardStatus struct {
	Count int `json:"count"`
	Max   int `json:"max"`
	// Schüler an der vollsten Tafel.
	FullestStudents int `json:"fullestStudents"`
	MaxStudents     int `json:"maxStudents"`
}

type deviceStatus struct {
	Count    int `json:"count"`
	Max      int `json:"max"`
	Students int `json:"students"`
	Displays int `json:"displays"`
	Teachers int `json:"teachers"`
	// Verbindungen der Adresse mit den meisten Verbindungen.
	FullestAddress int `json:"fullestAddress"`
	MaxAddress     int `json:"maxAddress"`
}

// storageStatus nennt den Speicher für Bilder und Dateien in Bytes.
type storageStatus struct {
	Used         int `json:"used"`
	Max          int `json:"max"`
	FullestBoard int `json:"fullestBoard"`
	MaxBoard     int `json:"maxBoard"`
}

// hubStatus beschreibt die Verbindung zur Zentrale der Schul-Apps.
type hubStatus struct {
	Configured bool   `json:"configured"`
	Loading    bool   `json:"loading"`
	OK         bool   `json:"ok"`
	Error      string `json:"error"`
	Apps       int    `json:"apps"`
}

func (s *Server) handleStatus(w http.ResponseWriter, r *http.Request) {
	if !s.auth.Valid(bearer(r)) {
		writeJSON(w, http.StatusUnauthorized, map[string]string{"error": "bitte anmelden"})
		return
	}
	u := s.hub.Usage()
	out := statusInfo{
		Version: s.cfg.Version,
		Uptime:  int64(time.Since(s.started).Seconds()),
		Boards:  boardStatus{u.Rooms, u.MaxRooms, u.FullestStudents, u.MaxStudents},
		Devices: s.conns.usage(),
		Storage: storageStatus{u.Stored, u.MaxStored, u.FullestStored, u.MaxPerRoom},
	}
	if s.cfg.Apps != nil {
		st, apps := s.cfg.Apps.Check()
		out.Hub = hubStatus{st.Address != "", st.Loading, st.OK, st.Error, apps}
	}
	writeJSON(w, http.StatusOK, out)
}
