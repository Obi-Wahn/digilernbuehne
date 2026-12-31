package store

import "testing"

func TestZentraleName(t *testing.T) {
	for _, f := range [][3]string{
		{"Kim Sommer", "c1", "Kim Sommer"},
		{"Maximiliane  Schmetterling-Regenbogen", "c1", "Maximiliane Schmetterli…"},
		{"  ", "c1", "c1"},
	} {
		if n := zentraleName(f[0], f[1]); n != f[2] {
			t.Errorf("%q: %q, erwartet %q", f[0], n, f[2])
		}
	}
}
