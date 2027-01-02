package sitzplan

import (
	"fmt"
	"slices"
	"strings"

	"github.com/obi-wahn/digilernbuehne/internal/tools"
)

type seatView struct {
	// Label ist der kurze Name für den Plan („Mila“ oder „Mila M.“).
	Label string `json:"label,omitempty"`
	// Nur Lehrkraft:
	Person  int  `json:"person,omitempty"`
	Fixed   bool `json:"fixed,omitempty"`
	Blocked bool `json:"blocked,omitempty"`
	// Nur Schüler: der eigene Platz.
	Me bool `json:"me,omitempty"`
}

type tableView struct {
	ID    int        `json:"id"`
	X     int        `json:"x"`
	Y     int        `json:"y"`
	Cols  int        `json:"cols"`
	Rows  int        `json:"rows"`
	Rot   int        `json:"rot,omitempty"`
	Chair bool       `json:"chair,omitempty"`
	Seats []seatView `json:"seats"`
}

type planView struct {
	Scale  float64     `json:"scale"`
	Front  string      `json:"front"`
	Left   string      `json:"left"`
	Right  string      `json:"right"`
	Tables []tableView `json:"tables"`
}

type teacherView struct {
	planView
	People []personView `json:"people"`
	Undo   bool         `json:"undo"`
	// Roster ist die Zahl der Kinder auf der Klassenliste, 0 ohne Liste.
	Roster int `json:"roster,omitempty"`
}

type personView struct {
	ID     int    `json:"id"`
	Name   string `json:"name"`
	Label  string `json:"label"`
	Online bool   `json:"online"`
	Manual bool   `json:"manual,omitempty"`
	Absent bool   `json:"absent,omitempty"`
	Seated bool   `json:"seated"`
	// Listed: steht auf der Klassenliste. Waiting: war noch nie angemeldet.
	// Guest: Es gibt eine Klassenliste, aber ohne diesen Namen.
	Listed  bool `json:"listed,omitempty"`
	Waiting bool `json:"waiting,omitempty"`
	Guest   bool `json:"guest,omitempty"`
	// MaybeIDs: Personen auf dem Plan, die es sein könnten. Die Lehrkraft entscheidet.
	MaybeIDs []int `json:"maybe,omitempty"`
}

func (in *instance) View(a tools.Actor) any {
	v := planView{in.scale, in.front, in.left, in.right, make([]tableView, len(in.tables))}
	me := 0
	var labels map[int]string
	switch a.Role {
	case tools.RoleStudent:
		for _, p := range in.people {
			if p.client == a.ClientID && p.client != "" {
				me = p.id
			}
		}
	case tools.RoleTeacher, tools.RoleBoard:
		labels = in.labels()
	default:
		return nil
	}
	for i, t := range in.tables {
		tv := tableView{t.id, t.x, t.y, t.cols, t.rows, t.rot, t.chair, make([]seatView, len(t.seats))}
		for j, s := range t.seats {
			sv := seatView{Label: labels[s.person], Me: me != 0 && s.person == me}
			if a.Role == tools.RoleTeacher {
				sv.Person, sv.Fixed, sv.Blocked = s.person, s.fixed, s.blocked
			}
			tv.Seats[j] = sv
		}
		v.Tables[i] = tv
	}
	if a.Role != tools.RoleTeacher {
		return v
	}
	people := make([]personView, len(in.people))
	for i := range in.people {
		p := &in.people[i]
		listed := in.listed(p.kid)
		people[i] = personView{
			ID: p.id, Name: p.name, Label: labels[p.id],
			Online: p.client != "", Manual: p.manual, Absent: in.isAbsent(p), Seated: in.seatOf(p.id) != nil,
			Listed: listed, Waiting: listed && p.client == "" && p.last == "", Guest: len(in.roster) > 0 && !listed,
			MaybeIDs: in.candidates(p),
		}
	}
	slices.SortStableFunc(people, func(a, b personView) int {
		return strings.Compare(strings.ToLower(a.Name), strings.ToLower(b.Name))
	})
	return teacherView{v, people, len(in.undo) > 0, len(in.roster)}
}

// labels liefert für jede Person einen kurzen Namen: den Vornamen, bei
// gleichen Vornamen mit so vielen Buchstaben des Rests wie nötig, bei ganz
// gleichen Namen mit einer Nummer.
func (in *instance) labels() map[int]string {
	out := map[int]string{}
	groups := map[string][]person{}
	for _, p := range in.people {
		first, _ := split(p.name)
		key := strings.ToLower(first)
		groups[key] = append(groups[key], p)
	}
	for _, g := range groups {
		for _, p := range g {
			first, rest := split(p.name)
			label := first
			if len(g) > 1 && rest != "" {
				label = p.name
				r := []rune(rest)
				for n := 1; n < len(r); n++ {
					start := strings.ToLower(string(r[:n]))
					if !slices.ContainsFunc(g, func(q person) bool {
						_, other := split(q.name)
						return q.id != p.id && strings.HasPrefix(strings.ToLower(other), start)
					}) {
						label = first + " " + strings.TrimSpace(string(r[:n])) + "."
						break
					}
				}
			}
			out[p.id] = label
		}
		seen := map[string]int{}
		for _, p := range g {
			key := strings.ToLower(p.name)
			if seen[key]++; seen[key] > 1 {
				out[p.id] = fmt.Sprintf("%s %d", out[p.id], seen[key])
			}
		}
	}
	return out
}

// split trennt den Vornamen vom Rest. Kürzel wie „A. K.“ bleiben ganz.
func split(name string) (first, rest string) {
	first, rest, _ = strings.Cut(name, " ")
	if len([]rune(strings.TrimSuffix(first, "."))) < 2 {
		return name, ""
	}
	return first, rest
}
