package aufgabe

import (
	"regexp"
	"strings"
)

// markerRe erkennt eine vorhandene Aufzählung am Zeilenanfang:
// „-“, „*“, „•“, „1.“, „1)“, „1.2“, „1.2.“, „a)“, „(a)“, „iv)“.
// Buchstaben nur mit Klammer, damit „z. B.“ oder „S. 12“ Text bleiben.
var markerRe = regexp.MustCompile(`^(?:([-*•–])|(\d{1,3}(?:\.\d{1,3})*)[.)]?|\(?([a-z]{1,4})\))\s+(.*)$`)

var romanRe = regexp.MustCompile(`^(?:i{1,3}|iv|vi{0,3}|ix|x)$`)

// ParseSteps zerlegt einen Text in Schritte: jede nicht leere Zeile ist ein
// Schritt. Die Ebene ergibt sich aus der Einrückung (Tab oder zwei
// Leerzeichen je Ebene). Ohne Einrückung wird sie aus einer eingefügten
// Aufzählung erraten: „1.2“ und „a)“ sind Ebene 1, „1.2.3“ und „ii)“
// Ebene 2. Die Aufzählungszeichen selbst werden entfernt, die Nummern setzt
// die Anzeige.
func ParseSteps(text string) []Step {
	steps := []Step{}
	prev := -1       // Ebene des vorigen Schritts
	prevKind := ""   // Art der vorigen Aufzählung: num, letter, roman, bullet
	prevLetter := "" // voriger Buchstabe, um „i)“ nach „h)“ zu erkennen
	for _, line := range strings.Split(text, "\n") {
		indent := 0
		spaces := 0
	lead:
		for _, r := range line {
			switch r {
			case '\t':
				indent++
			case ' ':
				spaces++
			default:
				break lead
			}
		}
		indent += spaces / 2
		line = strings.TrimSpace(line)
		if line == "" {
			continue
		}
		level, kind := 0, ""
		if m := markerRe.FindStringSubmatch(line); m != nil && strings.TrimSpace(m[4]) != "" {
			switch {
			case m[1] != "":
				kind = "bullet"
			case m[2] != "":
				kind = "num"
				level = strings.Count(m[2], ".")
			default:
				l := m[3]
				roman := romanRe.MatchString(l) &&
					(len(l) > 1 && prevKind != "letter" || prevKind == "roman" ||
						l == "i" && prevKind == "letter" && prevLetter != "h")
				if roman {
					kind, level = "roman", 2
				} else if len(l) == 1 {
					kind, level, prevLetter = "letter", 1, l
				}
			}
			if kind != "" {
				line = strings.TrimSpace(m[4])
			}
		}
		if indent > 0 {
			level = indent
		}
		if level > prev+1 {
			level = prev + 1
		}
		if level > MaxLevel {
			level = MaxLevel
		}
		steps = append(steps, Step{Level: level, Text: line})
		prev, prevKind = level, kind
	}
	return steps
}
