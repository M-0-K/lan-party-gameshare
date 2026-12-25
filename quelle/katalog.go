package main

import (
	"bytes"
	"cmp"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/url"
	"os"
	"path/filepath"
	"slices"
	"sort"
	"strings"
)

type Link struct {
	Titel string `json:"titel"`
	URL   string `json:"url"`
}

// Datei liegt in _info/dateien/ des Eintrags. Fehlt sie, kann "laden" sie von URL holen.
type Datei struct {
	Titel    string   `json:"titel"`
	Datei    string   `json:"datei,omitempty"`
	Quelle   string   `json:"quelle,omitempty"` // Datei oder Ordner in der Sammlung, "bauen" kopiert oder packt sie
	URL      string   `json:"url,omitempty"`
	Hinweis  string   `json:"hinweis,omitempty"`
	Version  string   `json:"version,omitempty"`
	Schritte []string `json:"schritte,omitempty"`
	// Online: kleine eigene Skripte, die auch auf der Infoseite und im Vorab-Paket liegen.
	Online bool `json:"online,omitempty"`
	// Ohne nennt Dateien oder Ordner, die nicht ins Paket sollen, zum Beispiel "*.jpg".
	Ohne []string `json:"ohne,omitempty"`
	// vom Programm gesetzt
	Pfad  string `json:"pfad,omitempty"`
	Bytes int64  `json:"bytes,omitempty"`
}

type Problem struct {
	Problem string `json:"problem"`
	Loesung string `json:"loesung"`
}

type Key struct {
	Finden   []string `json:"finden,omitempty"`
	Eingeben []string `json:"eingeben,omitempty"`
}

type Spieler struct {
	Min int `json:"min"`
	Max int `json:"max"`
}

type Eintrag struct {
	Name         string   `json:"name"`
	Kurz         string   `json:"kurz"`
	Beschreibung string   `json:"beschreibung,omitempty"`
	Genre        []string `json:"genre,omitempty"`
	Modus        []string `json:"modus,omitempty"`
	Spieler      *Spieler `json:"spieler,omitempty"`
	Runde        string   `json:"runde,omitempty"`
	Jahr         int      `json:"jahr,omitempty"`
	Bezug        string   `json:"bezug"`
	Plattform    string   `json:"plattform,omitempty"`
	Installation string   `json:"installation,omitempty"`
	Status       string   `json:"status,omitempty"`
	Packen       bool     `json:"packen,omitempty"`
	GroesseMB    int64    `json:"groesse_mb,omitempty"`
	Shop         []Link   `json:"shop,omitempty"`
	Downloads    []Datei  `json:"downloads,omitempty"`
	// FuerBesitzer gibt es nur am LAN-Server und erst, wenn der Gast bestätigt,
	// dass er das Spiel gekauft hat. Nie auf dem Stick oder online.
	FuerBesitzer []Datei `json:"fuer_besitzer,omitempty"`
	// Bildnachweis nennt Urheber und Lizenz der Bilder in _info/online. Ohne ihn bleiben sie offline.
	Bildnachweis []string  `json:"bildnachweis,omitempty"`
	Key          *Key      `json:"key,omitempty"`
	Zuhause      []string  `json:"zuhause,omitempty"`
	Einrichtung  []string  `json:"einrichtung,omitempty"`
	Patches      []Datei   `json:"patches,omitempty"`
	Hosten       []string  `json:"hosten,omitempty"`
	Beitreten    []string  `json:"beitreten,omitempty"`
	Ports        string    `json:"ports,omitempty"`
	Probleme     []Problem `json:"probleme,omitempty"`
	Braucht      []string  `json:"braucht,omitempty"`
	Links        []Link    `json:"links,omitempty"`
	// vom Programm gesetzt
	ID     string   `json:"id,omitempty"`
	Cover  string   `json:"cover,omitempty"`
	Bilder []string `json:"bilder,omitempty"`
	Bytes  int64    `json:"bytes,omitempty"`
}

type Katalog struct {
	wurzel    string
	Titel     string    `json:"titel"`
	Spiele    []Eintrag `json:"spiele"`
	Utilities []Eintrag `json:"utilities"`
}

type Paket struct {
	Stand string `json:"stand"`
	Bytes int64  `json:"bytes"`
}

const (
	ordnerSpiele    = "Spiele"
	ordnerUtilities = "Utilities"
	ordnerInfo      = "_info"
	ordnerDownloads = "Downloads"
	ordnerDaten     = "_Daten"
	ordnerBesitzer  = "Besitzer"
	ordnerOnline    = "online"
)

func webPfad(teile ...string) string {
	for i, t := range teile {
		teile[i] = url.PathEscape(t)
	}
	return strings.Join(teile, "/")
}

func leseInfo(pfad string) (Eintrag, error) {
	var e Eintrag
	roh, err := os.ReadFile(pfad)
	if err != nil {
		return e, err
	}
	roh = bytes.TrimPrefix(roh, []byte("\xef\xbb\xbf")) // BOM vom Windows-Editor
	d := json.NewDecoder(bytes.NewReader(roh))
	d.DisallowUnknownFields()
	if err := d.Decode(&e); err != nil {
		zeile := func(o int64) int { return 1 + bytes.Count(roh[:min(int(o), len(roh))], []byte("\n")) }
		var se *json.SyntaxError
		var te *json.UnmarshalTypeError
		switch {
		case errors.As(err, &se):
			return e, fmt.Errorf("Tippfehler um Zeile %d (Komma oder Anführungszeichen vergessen?): %v", zeile(se.Offset), err)
		case errors.As(err, &te):
			return e, fmt.Errorf("Zeile %d: Feld %q hat den falschen Typ", zeile(te.Offset), te.Field)
		case errors.Is(err, io.ErrUnexpectedEOF), errors.Is(err, io.EOF):
			return e, errors.New("Datei hört mittendrin auf, fehlt eine Klammer?")
		case strings.Contains(err.Error(), "unknown field"):
			return e, fmt.Errorf("unbekanntes Feld %s, vertippt?", strings.TrimPrefix(err.Error(), "json: unknown field "))
		}
		return e, err
	}
	if d.More() {
		return e, errors.New("hinter der letzten Klammer steht noch etwas")
	}
	if e.Name == "" {
		return e, errors.New(`"name" fehlt`)
	}
	if e.Bezug != "gratis" && e.Bezug != "kauf" && e.Bezug != "unklar" {
		return e, errors.New(`"bezug" muss "gratis", "kauf" oder "unklar" sein`)
	}
	if e.Bezug != "gratis" && e.Packen {
		return e, errors.New(`"packen" geht nur bei "bezug": "gratis"`)
	}
	for _, d := range e.Downloads {
		if e.Bezug != "gratis" && d.Quelle != "" {
			return e, errors.New(`"quelle" unter "downloads" geht nur bei "bezug": "gratis"`)
		}
	}
	for _, d := range slices.Concat(e.Downloads, e.Patches, e.FuerBesitzer) {
		if d.Online && (e.Bezug != "gratis" || d.Quelle != "" || !strings.HasSuffix(strings.ToLower(d.Datei), ".cmd")) {
			return e, errors.New(`"online" geht nur für eigene .cmd-Skripte bei "bezug": "gratis"`)
		}
	}
	if e.Bezug != "kauf" && len(e.FuerBesitzer) > 0 {
		return e, errors.New(`"fuer_besitzer" geht nur bei "bezug": "kauf"`)
	}
	for _, d := range slices.Concat(e.Downloads, e.Patches, e.FuerBesitzer) {
		if d.Quelle != "" && !quelleErlaubt(d.Quelle) {
			return e, fmt.Errorf(`"quelle" %q muss unter Setups/, Spiele/ oder _Werkzeuge/ liegen`, d.Quelle)
		}
	}
	// Diese Felder setzt nur das Programm.
	e.ID, e.Cover, e.Bilder, e.Bytes = "", "", nil, 0
	return e, nil
}

func quelleErlaubt(q string) bool {
	if strings.Contains(q, `\`) || !filepath.IsLocal(filepath.FromSlash(q)) {
		return false
	}
	oben, rest, _ := strings.Cut(filepath.ToSlash(filepath.Clean(filepath.FromSlash(q))), "/")
	return rest != "" && (oben == "Setups" || oben == ordnerSpiele || oben == "_Werkzeuge")
}

func pruefeDateien(liste []Datei, id, ordner, web string) (warn []string) {
	for i := range liste {
		d := &liste[i]
		d.Pfad, d.Bytes = "", 0
		if d.Datei == "" {
			continue
		}
		if d.Datei != filepath.Base(d.Datei) || strings.ContainsAny(d.Datei, `/\:`) {
			warn = append(warn, fmt.Sprintf("%s: %q darf kein Pfad sein, nur ein Dateiname", id, d.Datei))
			d.Datei = ""
			continue
		}
		st, err := os.Stat(filepath.Join(ordner, d.Datei))
		if err != nil || !st.Mode().IsRegular() {
			warn = append(warn, fmt.Sprintf("%s: Datei fehlt noch: %s", id, d.Datei))
			continue
		}
		d.Pfad, d.Bytes = web+"/"+webPfad(d.Datei), st.Size()
	}
	return
}

// leseBilder trennt cover.* von den übrigen Bildern eines Ordners.
func leseBilder(ordner, web string) (cover string, bilder []string) {
	liste, _ := os.ReadDir(ordner)
	for _, b := range liste {
		if b.IsDir() || strings.HasPrefix(b.Name(), ".") || !istBild(b.Name()) {
			continue
		}
		p := web + "/" + webPfad(b.Name())
		if strings.HasPrefix(strings.ToLower(b.Name()), "cover.") {
			cover = p
		} else {
			bilder = append(bilder, p)
		}
	}
	return
}

// setzeBilder nimmt als Titelbild das erste vorhandene Cover, sonst das erste Bild.
func (e *Eintrag) setzeBilder(cover, ersatz string, bilder []string) {
	e.Cover, e.Bilder = cmp.Or(cover, ersatz), bilder
	if e.Cover == "" && len(bilder) > 0 {
		e.Cover = bilder[0]
	}
}

// pakete nennt die ZIPs in Downloads, die zu einem Eintrag gehören. Andere gibt niemand heraus.
func (k Katalog) pakete() map[string]bool {
	m := map[string]bool{}
	for _, e := range slices.Concat(k.Spiele, k.Utilities) {
		if e.Packen {
			m[ordnerDownloads+"/"+e.ID+".zip"] = true
		}
	}
	return m
}

// fuerOnline lässt nur Bilder aus _info/online mit Bildnachweis übrig.
func fuerOnline(k Katalog) Katalog {
	filter := func(art string, liste []Eintrag) []Eintrag {
		liste = slices.Clone(liste)
		for i := range liste {
			e := &liste[i]
			cover, bilder := "", []string(nil)
			if len(e.Bildnachweis) > 0 {
				p := webPfad(art, e.ID, ordnerInfo, ordnerOnline)
				cover, bilder = leseBilder(filepath.Join(k.wurzel, art, e.ID, ordnerInfo, ordnerOnline), p)
			}
			e.setzeBilder(cover, "", bilder)
		}
		return liste
	}
	k.Spiele, k.Utilities = filter(ordnerSpiele, k.Spiele), filter(ordnerUtilities, k.Utilities)
	return k
}

func istBild(name string) bool {
	switch strings.ToLower(filepath.Ext(name)) {
	case ".jpg", ".jpeg", ".png", ".webp", ".gif", ".avif":
		return true
	}
	return false
}

func leseOrdner(wurzel, art string, pakete map[string]Paket) (liste []Eintrag, warn []string) {
	liste = []Eintrag{}
	ordner, _ := os.ReadDir(filepath.Join(wurzel, art))
	for _, o := range ordner {
		id := o.Name()
		info := filepath.Join(wurzel, art, id, ordnerInfo)
		if !o.IsDir() || strings.HasPrefix(id, ".") {
			continue
		}
		e, err := leseInfo(filepath.Join(info, "info.json"))
		if os.IsNotExist(err) {
			if !strings.HasPrefix(id, "_") {
				warn = append(warn, id+": hat noch keine _info/info.json und wird nicht angezeigt")
			}
			continue
		}
		if err != nil {
			warn = append(warn, fmt.Sprintf("%s: info.json übersprungen: %v", id, err))
			continue
		}
		if strings.HasPrefix(id, "_") { // Vorlage
			continue
		}
		e.ID = id
		cover, bilder := leseBilder(info, webPfad(art, id, ordnerInfo))
		coverFrei, bilderFrei := leseBilder(filepath.Join(info, ordnerOnline), webPfad(art, id, ordnerInfo, ordnerOnline))
		if len(e.Bildnachweis) == 0 && (coverFrei != "" || len(bilderFrei) > 0) {
			warn = append(warn, id+`: Bilder in _info\online brauchen "bildnachweis" in der info.json, sonst erscheinen sie nicht online`)
		}
		e.setzeBilder(cover, coverFrei, append(bilder, bilderFrei...))
		dateien, web := filepath.Join(info, "dateien"), webPfad(art, id, ordnerInfo, "dateien")
		warn = append(warn, pruefeDateien(e.Downloads, id, dateien, web)...)
		warn = append(warn, pruefeDateien(e.Patches, id, dateien, web)...)
		warn = append(warn, pruefeDateien(e.FuerBesitzer, id, filepath.Join(wurzel, ordnerBesitzer, id), webPfad(ordnerBesitzer, id))...)
		if e.Packen {
			zip := id + ".zip"
			p, gebaut := pakete[art+"/"+id]
			_, err := os.Stat(filepath.Join(wurzel, ordnerDownloads, zip))
			haupt := Datei{Titel: "Komplettes Spiel", Hinweis: "ZIP, danach entpacken"}
			if gebaut && err == nil {
				haupt.Datei, haupt.Pfad, haupt.Bytes = zip, webPfad(ordnerDownloads, zip), p.Bytes
			} else {
				haupt.Datei = zip
				warn = append(warn, id+": ZIP fehlt noch, Aktualisieren.cmd starten")
			}
			e.Downloads = append([]Datei{haupt}, e.Downloads...)
		}
		for _, d := range e.Downloads {
			e.Bytes += d.Bytes
		}
		if e.Bytes == 0 {
			e.Bytes = e.GroesseMB * 1 << 20
		}
		liste = append(liste, e)
	}
	sort.Slice(liste, func(i, j int) bool { return strings.ToLower(liste[i].Name) < strings.ToLower(liste[j].Name) })
	return
}

func leseKatalog(wurzel string) (Katalog, []string) {
	pakete := map[string]Paket{}
	leseJSON(filepath.Join(wurzel, ordnerDaten, "pakete.json"), &pakete)
	k := Katalog{wurzel: wurzel, Titel: leseEinstellungen(wurzel).Titel}
	var w1, w2 []string
	k.Spiele, w1 = leseOrdner(wurzel, ordnerSpiele, pakete)
	k.Utilities, w2 = leseOrdner(wurzel, ordnerUtilities, pakete)
	warn := append(w1, w2...)
	da := map[string]bool{}
	for _, u := range k.Utilities {
		da[u.ID] = true
	}
	for _, s := range k.Spiele {
		for _, b := range s.Braucht {
			if !da[b] {
				warn = append(warn, fmt.Sprintf("%s: braucht %q, das gibt es unter Utilities nicht", s.ID, b))
			}
		}
	}
	return k, warn
}

// katalogJS ist ein Skript statt JSON, weil Browser bei file:// das Nachladen von JSON blockieren.
func katalogJS(k Katalog) ([]byte, error) {
	b, err := json.Marshal(k)
	if err != nil {
		return nil, err
	}
	return append(append([]byte("window.KATALOG = "), b...), ";\n"...), nil
}

// schreibeKatalog legt _Web/spiele.js ab.
func schreibeKatalog(wurzel string, k Katalog) error {
	neu, err := katalogJS(k)
	if err != nil {
		return err
	}
	ziel := filepath.Join(wurzel, "_Web", "spiele.js")
	if alt, err := os.ReadFile(ziel); err == nil && bytes.Equal(alt, neu) {
		return nil
	}
	return schreibeAtomar(ziel, neu)
}

func leseJSON(pfad string, ziel any) error {
	b, err := os.ReadFile(pfad)
	if err != nil {
		return err
	}
	return json.Unmarshal(bytes.TrimPrefix(b, []byte("\xef\xbb\xbf")), ziel)
}

func schreibeJSON(pfad string, v any) error {
	b, err := json.MarshalIndent(v, "", "  ")
	if err != nil {
		return err
	}
	return schreibeAtomar(pfad, b)
}

func schreibeAtomar(pfad string, b []byte) error {
	if err := os.MkdirAll(filepath.Dir(pfad), 0o755); err != nil {
		return err
	}
	t, err := os.CreateTemp(filepath.Dir(pfad), ".neu-*")
	if err != nil {
		return err
	}
	defer os.Remove(t.Name())
	_, err = t.Write(b)
	if e := t.Close(); err == nil {
		err = e
	}
	if err != nil {
		return err
	}
	os.Chmod(t.Name(), 0o644)
	return os.Rename(t.Name(), pfad)
}

type Einstellungen struct {
	Titel   string `json:"titel"`
	Port    int    `json:"port"`
	PIN     string `json:"admin_pin"`
	Stimmen int    `json:"stimmen_pro_person"`
}

func leseEinstellungen(wurzel string) Einstellungen {
	e := Einstellungen{Titel: "LANPARTY", Port: 80, Stimmen: 3}
	if err := leseJSON(filepath.Join(wurzel, "einstellungen.json"), &e); err != nil && !os.IsNotExist(err) {
		fmt.Println("  ! einstellungen.json ist fehlerhaft, nehme Standardwerte:", err)
		e = Einstellungen{Titel: "LANPARTY", Port: 80, Stimmen: 3}
	}
	if e.Stimmen < 1 {
		e.Stimmen = 1
	}
	return e
}
