package main

import (
	"archive/zip"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func lege(t *testing.T, w, p, s string) {
	t.Helper()
	p = filepath.Join(w, p)
	os.MkdirAll(filepath.Dir(p), 0o755)
	if err := os.WriteFile(p, []byte(s), 0o644); err != nil {
		t.Fatal(err)
	}
}

func aufbau(t *testing.T) string {
	w := t.TempDir()
	lege(t, w, "LANPARTY.html", "seite")
	lege(t, w, "_Web/app.js", "x")
	lege(t, w, "einstellungen.json", `{"admin_pin":"4711","stimmen_pro_person":2}`)
	lege(t, w, "Aussortiert/geheim.exe", "x")
	for _, n := range []string{"A", "B", "C"} {
		lege(t, w, "Spiele/"+n+"/_info/info.json", `{"name":"`+n+`","kurz":"k","bezug":"gratis","packen":true}`)
		lege(t, w, "Spiele/"+n+"/spiel.exe", "MZ"+n)
	}
	lege(t, w, "Spiele/A/_info/bild.png", "png")
	lege(t, w, "Spiele/A/_info/dateien/patch 1.exe", "patch")
	lege(t, w, "Spiele/Kauf/_info/info.json", `{"name":"K","kurz":"k","bezug":"kauf"}`)
	lege(t, w, "Spiele/Kauf/spiel.exe", "MZ")
	lege(t, w, "Spiele/Kaputt/_info/info.json", "{\n\"name\":\"x\"\n\"kurz\":\"y\"}")
	lege(t, w, "Spiele/Tipp/_info/info.json", `{"name":"x","bezug":"gratis","spiler":3}`)
	return w
}

func TestFreigabe(t *testing.T) {
	w := aufbau(t)
	if err := bauen(w); err != nil {
		t.Fatal(err)
	}
	s, err := neuerServer(w)
	if err != nil {
		t.Fatal(err)
	}
	lege(t, w, "Downloads/Fremd.zip", "x")
	s.neuEinlesen(false)
	h := s.handler()
	for p, soll := range map[string]int{
		"/Downloads/Fremd.zip": 404,
		"/":                    200, "/_Web/app.js": 200, "/Downloads/A.zip": 200, "/Spiele/A/_info/bild.png": 200,
		"/Spiele/A/_info/dateien/patch%201.exe": 200,
		"/einstellungen.json":                   404, "/_Daten/pakete.json": 404, "/Aussortiert/geheim.exe": 404,
		"/Spiele/A/spiel.exe": 404, "/Spiele/Kauf/spiel.exe": 404, "/Downloads/Kauf.zip": 404,
		"/Spiele/A/_info/info.json": 404, "/Downloads/": 404, "/Spiele/": 404,
		"/Downloads/..%5ceinstellungen.json": 404, "/_Web/..%2feinstellungen.json": 404, "/_Web/%2e%2e/einstellungen.json": 404,
	} {
		r := httptest.NewRecorder()
		h.ServeHTTP(r, httptest.NewRequest("GET", p, nil))
		if r.Code != soll && !(soll == 404 && r.Code/100 == 3) {
			t.Errorf("%s: %d statt %d", p, r.Code, soll)
		}
	}
	k, warn := leseKatalog(w)
	if len(k.Spiele) != 4 {
		t.Errorf("%d Spiele", len(k.Spiele))
	}
	a := strings.Join(warn, "\n")
	if !strings.Contains(a, "Kaputt: info.json übersprungen: Tippfehler um Zeile 3") || !strings.Contains(a, `"spiler"`) {
		t.Error(a)
	}
	// Teil-Download fortsetzen
	q := httptest.NewRequest("GET", "/Downloads/A.zip", nil)
	q.Header.Set("Range", "bytes=0-9")
	r := httptest.NewRecorder()
	h.ServeHTTP(r, q)
	if r.Code != 206 || r.Body.Len() != 10 {
		t.Error("Range", r.Code)
	}
}

func TestStick(t *testing.T) {
	w, z := aufbau(t), t.TempDir()
	lege(t, w, "Downloads/Fremd.zip", "x")
	if err := stick(w, z); err != nil {
		t.Fatal(err)
	}
	for p, soll := range map[string]bool{"LANPARTY.html": true, "Downloads/B.zip": true, "Downloads/Fremd.zip": false, "Spiele/A/_info/dateien/patch 1.exe": true,
		"Spiele/Kauf/spiel.exe": false, "Spiele/A/spiel.exe": false, "einstellungen.json": false, "Aussortiert": false, "_Daten": false} {
		if _, err := os.Stat(filepath.Join(z, "LANPARTY", p)); (err == nil) != soll {
			t.Errorf("%s vorhanden=%v", p, err == nil)
		}
	}
}

func TestAbstimmung(t *testing.T) {
	w := aufbau(t)
	s, _ := neuerServer(w)
	s.neuEinlesen(false)
	h := s.handler()
	ruf := func(ip, wer, was, body string) *httptest.ResponseRecorder {
		q := httptest.NewRequest("POST", "/api/"+was, strings.NewReader(body))
		q.Header.Set("Content-Type", "application/json")
		q.RemoteAddr = ip + ":1"
		q.AddCookie(&http.Cookie{Name: "lanparty", Value: strings.Repeat(wer, 32)})
		r := httptest.NewRecorder()
		h.ServeHTTP(r, q)
		return r
	}
	ip := "192.168.178.20"
	for _, x := range []struct {
		wer, was, body string
		soll           int
	}{
		{"a", "stimme", `{"id":"A","an":true}`, 200}, {"a", "stimme", `{"id":"A","an":true}`, 200},
		{"a", "stimme", `{"id":"B","an":true}`, 200}, {"a", "stimme", `{"id":"C","an":true}`, 409},
		{"b", "stimme", `{"id":"B","an":true}`, 200}, {"b", "stimme", `{"id":"Weg","an":true}`, 404},
		{"b", "like", `{"id":"A","an":true}`, 200}, {"b", "like", `{"id":"A","an":true}`, 200},
		{"b", "runde", `{"pin":"falsch"}`, 403},
	} {
		if r := ruf(ip, x.wer, x.was, x.body); r.Code != x.soll {
			t.Errorf("%v: %d %s", x, r.Code, r.Body)
		}
	}
	r := ruf(ip, "b", "runde", `{"pin":"4711"}`)
	if !strings.Contains(r.Body.String(), `"spiel":"B","stimmen":2,"gelost":false`) || !strings.Contains(r.Body.String(), `"likes":{"A":1}`) {
		t.Error(r.Body)
	}
	if n, _ := neuerServer(w); len(n.stand.Verlauf) != 1 || len(n.stand.Likes["A"]) != 1 {
		t.Error("Stand überlebt Neustart nicht")
	}
	q := httptest.NewRequest("POST", "/api/like", strings.NewReader(`{"id":"A"}`))
	q.Header.Set("Content-Type", "text/plain")
	rr := httptest.NewRecorder()
	h.ServeHTTP(rr, q)
	if rr.Code != 405 {
		t.Error("fremde Formulare", rr.Code)
	}
}

func TestQuelle(t *testing.T) {
	w := aufbau(t)
	lege(t, w, "Setups/K/p.exe", "patch")
	lege(t, w, "Setups/K/Patches/1/a.exe", "a")
	lege(t, w, "Spiele/Kauf/_info/info.json", `{"name":"K","bezug":"kauf","patches":[
		{"titel":"1","datei":"p.exe","quelle":"Setups/K/p.exe"},{"titel":"2","datei":"alle.zip","quelle":"Setups/K/Patches"}]}`)
	lege(t, w, "Spiele/Raus/_info/info.json", `{"name":"R","bezug":"gratis","downloads":[{"titel":"1","datei":"g.exe","quelle":"Aussortiert/geheim.exe"}]}`)
	lege(t, w, "Spiele/Hoch/_info/info.json", `{"name":"R","bezug":"gratis","downloads":[{"titel":"1","datei":"g.exe","quelle":"Setups/../einstellungen.json"}]}`)
	lege(t, w, "Spiele/Kopie/_info/info.json", `{"name":"R","bezug":"kauf","downloads":[{"titel":"1","datei":"g.exe","quelle":"Setups/K/p.exe"}]}`)
	if err := bauen(w); err != nil {
		t.Fatal(err)
	}
	k, _ := leseKatalog(w)
	for _, e := range k.Spiele {
		switch e.ID {
		case "Kauf":
			if e.Patches[0].Bytes != 5 || e.Patches[1].Pfad == "" {
				t.Error(e.Patches)
			}
		case "Raus", "Hoch", "Kopie":
			t.Error(e.ID, "hätte abgelehnt werden müssen")
		}
	}
}

func TestBesitzer(t *testing.T) {
	w := aufbau(t)
	for _, f := range []string{"setup.exe", "data/keyboard.cfg", "CD-Key.txt", "key.jpg", "x.nfo", "Crack/x.exe", "roc.w3k", "bild.jpg", "data/bild.jpg",
		"fx/key.wav", "gm/cracks.gm1", "gfx/key_a.tgx", "Crack/key.wav"} {
		lege(t, w, "Setups/K/"+f, "x")
	}
	lege(t, w, "Spiele/Kauf/_info/info.json", `{"name":"K","bezug":"kauf","fuer_besitzer":[{"titel":"K","datei":"K.zip","quelle":"Setups/K","ohne":["*.jpg"]}]}`)
	lege(t, w, "Spiele/G/_info/info.json", `{"name":"G","bezug":"gratis","fuer_besitzer":[{"titel":"K","datei":"K.zip"}]}`)
	if err := bauen(w); err != nil {
		t.Fatal(err)
	}
	z, err := zip.OpenReader(filepath.Join(w, "Besitzer/Kauf/K.zip"))
	if err != nil {
		t.Fatal(err)
	}
	defer z.Close()
	var n []string
	for _, f := range z.File {
		n = append(n, f.Name)
	}
	if strings.Join(n, " ") != "K/data/bild.jpg K/data/keyboard.cfg K/fx/key.wav K/gfx/key_a.tgx K/gm/cracks.gm1 K/setup.exe" {
		t.Error(n)
	}
	s, _ := neuerServer(w)
	s.neuEinlesen(false)
	if s.spiele["G"] {
		t.Error("gratis mit fuer_besitzer angenommen")
	}
	h := s.handler()
	ruf := func(m, p, ip, body string) int {
		q := httptest.NewRequest(m, p, strings.NewReader(body))
		q.Header.Set("Content-Type", "application/json")
		q.RemoteAddr = ip + ":1"
		q.AddCookie(&http.Cookie{Name: "lanparty", Value: strings.Repeat("a", 32)})
		r := httptest.NewRecorder()
		h.ServeHTTP(r, q)
		return r.Code
	}
	lan, p := "192.168.178.5", "/Besitzer/Kauf/K.zip"
	pruefe := func(was string, ist, soll int) {
		if ist != soll {
			t.Errorf("%s: %d statt %d", was, ist, soll)
		}
	}
	pruefe("ohne Bestätigung", ruf("GET", p, lan, ""), 403)
	pruefe("gratis bestätigen", ruf("POST", "/api/besitz", lan, `{"id":"A","an":true}`), 404)
	pruefe("bestätigen", ruf("POST", "/api/besitz", lan, `{"id":"Kauf","an":true}`), 200)
	pruefe("mit Bestätigung", ruf("GET", p, lan, ""), 200)
	pruefe("aus dem Internet", ruf("GET", p, "8.8.8.8", ""), 403)
	pruefe("Ausbruch", ruf("GET", "/Besitzer/Kauf/..%2f..%2feinstellungen.json", lan, ""), 404)
	ruf("POST", "/api/besitz", lan, `{"id":"Kauf","an":false}`)
	pruefe("zurückgenommen", ruf("GET", p, lan, ""), 403)
	ziel := t.TempDir()
	if err := stick(w, ziel); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(filepath.Join(ziel, "LANPARTY/Besitzer")); err == nil {
		t.Error("Kaufspiel auf dem Stick")
	}
}

func TestSeite(t *testing.T) {
	w := aufbau(t)
	if err := bauen(w); err != nil {
		t.Fatal(err)
	}
	lege(t, w, "Utilities/U/_info/info.json", `{"name":"U","bezug":"gratis","downloads":[{"titel":"1","datei":"a.cmd","online":true},{"titel":"2","datei":"b.exe"}]}`)
	lege(t, w, "Utilities/U/_info/dateien/a.cmd", "echo")
	lege(t, w, "Utilities/U/_info/dateien/b.exe", "MZ")
	lege(t, w, "Spiele/Frei/_info/info.json", `{"name":"F","bezug":"gratis","bildnachweis":["ich, CC0"]}`)
	lege(t, w, "Spiele/Frei/_info/cover.jpg", "lokal")
	lege(t, w, "Spiele/Frei/_info/online/frei.png", "frei")
	lege(t, w, "Spiele/A/_info/online/ohne.png", "ohne Nachweis")
	z := filepath.Join(w, "public")
	if err := seite(w, z); err != nil {
		t.Fatal(err)
	}
	for p, soll := range map[string]bool{"index.html": true, "_Web/spiele.js": true, "Utilities/U/_info/dateien/a.cmd": true, "Utilities/U/_info/dateien/b.exe": false, "Spiele/A/_info/bild.png": false, "Spiele/A/_info/online/ohne.png": false, "Spiele/Frei/_info/cover.jpg": false, "Spiele/Frei/_info/online/frei.png": true,
		"Spiele/A/_info/dateien": false, "Downloads": false, "Spiele/A/spiel.exe": false, "einstellungen.json": false} {
		if _, err := os.Stat(filepath.Join(z, p)); (err == nil) != soll {
			t.Errorf("%s vorhanden=%v", p, err == nil)
		}
	}
	if b, _ := os.ReadFile(filepath.Join(z, "_Web/spiele.js")); strings.Contains(string(b), "cover.jpg") || strings.Contains(string(b), "bild.png") || !strings.Contains(string(b), "online/frei.png") {
		t.Errorf("falsche Bilder im Online-Katalog: %s", b)
	}
	if b, _ := os.ReadFile(filepath.Join(z, "_Web/modus.js")); !strings.Contains(string(b), "true") {
		t.Error("Infoseite ist nicht im Vorab-Modus")
	}
	if seite(w, z) == nil {
		t.Error("nicht leerer Zielordner wurde überschrieben")
	}
}
