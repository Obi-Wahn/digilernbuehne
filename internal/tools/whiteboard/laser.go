package whiteboard

import "errors"

// Laserpointer: ein roter Punkt oder ein leuchtender Strich, der von selbst
// verschwindet. Er gehört nicht zur Zeichnung; der Server prüft die Angaben
// und reicht sie weiter, ohne etwas zu speichern. Das Verschwinden regelt
// jedes Gerät selbst (web/static/js/laser.js).

// maxLaserValues begrenzt die Zahlen (x und y) einer Laser-Nachricht.
const maxLaserValues = 1000

var laserKinds = map[string]bool{"punkt": true, "strich": true}

func laser(p payload) (map[string]any, error) {
	if !idPattern.MatchString(p.ID) || !laserKinds[p.Kind] || p.From < 0 || len(p.Pts)%2 != 0 || len(p.Pts) > maxLaserValues {
		return nil, errors.New("ungültiger Laserpointer")
	}
	out := map[string]any{"op": "laser", "id": p.ID, "kind": p.Kind}
	if p.Off {
		out["off"] = true
		return out, nil
	}
	pts := make([]int, len(p.Pts))
	for i, v := range p.Pts {
		pts[i] = min(max(v, 0), maxCoord)
	}
	out["pts"] = pts
	out["from"] = p.From
	if p.End {
		out["end"] = true
	}
	return out, nil
}
