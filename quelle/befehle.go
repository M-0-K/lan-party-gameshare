package main

import (
	"archive/zip"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"maps"
	"net/http"
	"net/url"
	"os"
	"path"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"time"
)

func mb(n int64) string {
	if n >= 1<<30 {
		return strings.Replace(fmt.Sprintf("%.1f GB", float64(n)/(1<<30)), ".", ",", 1)
	}
	return fmt.Sprintf("%.0f MB", float64(n)/(1<<20))
}

func zeigeWarnungen(w []string) {
	for _, z := range w {
		fmt.Println("  !", z)
	}
}

// fingerabdruck ändert sich, sobald eine Datei dazukommt, wegfällt oder neu ist.
func fingerabdruck(ordner string, ohne auslassen) (string, int64, error) {
	h := sha256.New()
	var summe int64
	err := laufe(ordner, ohne, func(rel string, d fs.DirEntry) error {
		i, err := d.Info()
		if err != nil {
			return err
		}
		summe += i.Size()
		fmt.Fprintf(h, "%s|%d|%d\n", rel, i.Size(), i.ModTime().Unix())
		return nil
	})
	return hex.EncodeToString(h.Sum(nil)), summe, err
}

type auslassen func(rel string) bool

// Keys und Cracks kommen nie in ein Paket. *.w3k sind die Keys von Warcraft III, in *.nfo stehen oft Seriennummern.
var heikel = regexp.MustCompile(`(?i)crack|keygen|serial|unpacked|(^|[^a-z])(cd[ _.-]?)?keys?([^a-z]|$)|\.(w3k|nfo|diz)$`)

// Ton und Grafik in den Formaten der Spiele heißen oft so (cracks.gm1, key.wav), sind aber keine Keys.
// Fotos wie jpg oder png fehlen hier absichtlich, darauf kann ein Key zu sehen sein.
var spieldaten = regexp.MustCompile(`(?i)\.(wav|gm1|tgx)$`)

func fuerBesitzer(d Datei) auslassen {
	return func(rel string) bool {
		if name := filepath.Base(rel); heikel.MatchString(name) && !spieldaten.MatchString(name) {
			return true
		}
		for _, m := range d.Ohne {
			if ok, _ := path.Match(strings.ToLower(m), strings.ToLower(filepath.ToSlash(rel))); ok {
				return true
			}
		}
		return false
	}
}

func laufe(ordner string, ohne auslassen, f func(rel string, d fs.DirEntry) error) error {
	return filepath.WalkDir(ordner, func(p string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		rel, _ := filepath.Rel(ordner, p)
		if d.IsDir() {
			if rel == ordnerInfo || rel != "." && ohne != nil && ohne(rel) {
				return filepath.SkipDir
			}
			return nil
		}
		if !d.Type().IsRegular() || ohne != nil && ohne(rel) {
			return nil
		}
		return f(rel, d)
	})
}

func packe(quelle, ziel, oben string, ohne auslassen) (int64, error) {
	if err := os.MkdirAll(filepath.Dir(ziel), 0o755); err != nil {
		return 0, err
	}
	tmp := ziel + ".neu"
	f, err := os.Create(tmp)
	if err != nil {
		return 0, err
	}
	defer os.Remove(tmp)
	defer f.Close()
	z := zip.NewWriter(f)
	err = laufe(quelle, ohne, func(rel string, d fs.DirEntry) error {
		i, err := d.Info()
		if err != nil {
			return err
		}
		k, err := zip.FileInfoHeader(i)
		if err != nil {
			return err
		}
		k.Name = oben + "/" + filepath.ToSlash(rel)
		k.Method = zip.Deflate
		w, err := z.CreateHeader(k)
		if err != nil {
			return err
		}
		q, err := os.Open(filepath.Join(quelle, rel))
		if err != nil {
			return err
		}
		defer q.Close()
		_, err = io.Copy(w, q)
		return err
	})
	if err != nil {
		return 0, err
	}
	if err := z.Close(); err != nil {
		return 0, err
	}
	st, err := f.Stat()
	if err != nil {
		return 0, err
	}
	if err := f.Close(); err != nil {
		return 0, err
	}
	if err := os.Rename(tmp, ziel); err != nil {
		return 0, fmt.Errorf("alte ZIP ließ sich nicht ersetzen, lädt sie gerade jemand? %w", err)
	}
	return st.Size(), nil
}

func bauen(wurzel string) error {
	pfad := filepath.Join(wurzel, ordnerDaten, "pakete.json")
	pakete := map[string]Paket{}
	leseJSON(pfad, &pakete)
	k, _ := leseKatalog(wurzel)
	soll := map[string]bool{}
	fehler := holeQuellen(wurzel, k, pakete)
	if err := schreibeJSON(pfad, pakete); err != nil {
		return err
	}
	pack := func(art string, liste []Eintrag) error {
		for _, e := range liste {
			if !e.Packen {
				continue
			}
			key := art + "/" + e.ID
			soll[key] = true
			quelle := filepath.Join(wurzel, art, e.ID)
			ziel := filepath.Join(wurzel, ordnerDownloads, e.ID+".zip")
			stand, groesse, err := fingerabdruck(quelle, nil)
			if err != nil {
				fmt.Printf("  ! %s: %v\n", e.ID, err)
				fehler++
				continue
			}
			if groesse == 0 {
				fmt.Printf("  ! %s: im Ordner liegen noch keine Spieldateien\n", e.ID)
				continue
			}
			if _, err := os.Stat(ziel); err == nil && pakete[key].Stand == stand {
				continue
			}
			fmt.Printf("  packe %s (%s) ...\n", e.Name, mb(groesse))
			n, err := packe(quelle, ziel, e.ID, nil)
			if err != nil {
				fmt.Printf("  ! %s: %v\n", e.ID, err)
				fehler++
				continue
			}
			pakete[key] = Paket{stand, n}
			if err := schreibeJSON(pfad, pakete); err != nil {
				return err
			}
		}
		return nil
	}
	if err := pack(ordnerSpiele, k.Spiele); err != nil {
		return err
	}
	if err := pack(ordnerUtilities, k.Utilities); err != nil {
		return err
	}
	k, warn := leseKatalog(wurzel)
	if err := schreibeKatalog(wurzel, k); err != nil {
		return err
	}
	zeigeWarnungen(warn)
	// ZIPs, die kein Eintrag mehr anbietet, nur melden, nicht löschen.
	for key := range pakete {
		if _, id, _ := strings.Cut(key, "/"); !soll[key] && !strings.HasPrefix(key, "quelle:") {
			if _, err := os.Stat(filepath.Join(wurzel, ordnerDownloads, id+".zip")); err == nil {
				fmt.Printf("  ! Downloads/%s.zip gehört zu keinem Eintrag mehr und kann weg\n", id)
			}
		}
	}
	fmt.Printf("%d Spiele und %d Utilities eingetragen.\n", len(k.Spiele), len(k.Utilities))
	if fehler > 0 {
		return fmt.Errorf("%d Dateien konnten nicht gebaut werden", fehler)
	}
	return nil
}

// holeQuellen legt Dateien mit "quelle" nach _info/dateien, Ordner werden gepackt.
func holeQuellen(wurzel string, k Katalog, pakete map[string]Paket) (fehler int) {
	hole := func(art string, liste []Eintrag) {
		for _, e := range liste {
			for i, d := range slices.Concat(e.FuerBesitzer, e.Downloads, e.Patches) {
				if d.Quelle == "" || d.Datei == "" {
					continue
				}
				besitzer := i < len(e.FuerBesitzer)
				var ohne auslassen
				if besitzer {
					ohne = fuerBesitzer(d)
				}
				von := filepath.Join(wurzel, filepath.FromSlash(d.Quelle))
				nach := filepath.Join(wurzel, art, e.ID, ordnerInfo, "dateien", d.Datei)
				if besitzer {
					nach = filepath.Join(wurzel, ordnerBesitzer, e.ID, d.Datei)
				}
				key := "quelle:" + art + "/" + e.ID + "/" + d.Datei
				st, err := os.Stat(von)
				if err != nil {
					continue // fehlt, meldet pruefeDateien
				}
				stand := fmt.Sprintf("%d|%d", st.Size(), st.ModTime().Unix())
				if st.IsDir() {
					stand, _, err = fingerabdruck(von, ohne)
				}
				if _, e := os.Stat(nach); err == nil && e == nil && pakete[key].Stand == stand {
					continue
				}
				if err == nil {
					fmt.Printf("  hole %s\n", d.Quelle)
					if besitzer {
						zeigeAusgelassen(von, ohne)
					}
					if st.IsDir() {
						_, err = packe(von, nach, filepath.Base(von), ohne)
					} else {
						err = kopiere(von, nach)
					}
				}
				if err != nil {
					fmt.Printf("  ! %s: %v\n", d.Quelle, err)
					fehler++
					continue
				}
				pakete[key] = Paket{Stand: stand}
			}
		}
	}
	hole(ordnerSpiele, k.Spiele)
	hole(ordnerUtilities, k.Utilities)
	return
}

func zeigeAusgelassen(ordner string, ohne auslassen) {
	filepath.WalkDir(ordner, func(p string, d fs.DirEntry, err error) error {
		rel, _ := filepath.Rel(ordner, p)
		if err != nil || rel == "." || !ohne(rel) {
			return nil
		}
		fmt.Printf("    lasse weg: %s\n", rel)
		if d.IsDir() {
			return filepath.SkipDir
		}
		return nil
	})
}

func laden(wurzel string) error {
	k, _ := leseKatalog(wurzel)
	fehler, geladen := 0, 0
	hole := func(art string, liste []Eintrag) {
		for _, e := range liste {
			for _, d := range append(append([]Datei{}, e.Downloads...), e.Patches...) {
				if d.Pfad != "" || d.Datei == "" || d.URL == "" {
					continue
				}
				fmt.Printf("  lade %s ...\n", d.Datei)
				n, err := holeDatei(d.URL, filepath.Join(wurzel, art, e.ID, ordnerInfo, "dateien", d.Datei))
				if err != nil {
					fmt.Printf("  ! %s: %v\n", d.Datei, err)
					fehler++
					continue
				}
				fmt.Printf("    fertig, %s\n", mb(n))
				geladen++
			}
		}
	}
	hole(ordnerSpiele, k.Spiele)
	hole(ordnerUtilities, k.Utilities)
	fmt.Printf("%d Dateien geladen, %d Fehler.\n", geladen, fehler)
	if err := bauen(wurzel); err != nil {
		return err
	}
	if fehler > 0 {
		return errors.New("nicht alles geladen, die fehlenden Dateien bitte von Hand holen")
	}
	return nil
}

func holeDatei(u, ziel string) (int64, error) {
	c := http.Client{Timeout: 2 * time.Hour}
	r, err := c.Get(u)
	if err != nil {
		return 0, err
	}
	defer r.Body.Close()
	if r.StatusCode != 200 {
		return 0, fmt.Errorf("Server antwortet mit %s", r.Status)
	}
	if strings.HasPrefix(r.Header.Get("Content-Type"), "text/html") {
		return 0, errors.New("statt der Datei kam eine Webseite, der Link ist wohl veraltet")
	}
	if err := os.MkdirAll(filepath.Dir(ziel), 0o755); err != nil {
		return 0, err
	}
	f, err := os.Create(ziel + ".teil")
	if err != nil {
		return 0, err
	}
	defer os.Remove(ziel + ".teil")
	n, err := io.Copy(f, r.Body)
	if e := f.Close(); err == nil {
		err = e
	}
	if err != nil {
		return 0, err
	}
	return n, os.Rename(ziel+".teil", ziel)
}

// oeffentlich listet genau die Dateien, die auch der Server herausgibt.
func oeffentlich(wurzel string, mitDownloads bool, f func(rel string) error) error {
	return filepath.WalkDir(wurzel, func(p string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		rel, _ := filepath.Rel(wurzel, p)
		s := filepath.ToSlash(rel)
		teile := strings.Split(s, "/")
		if d.IsDir() {
			switch {
			case s == "." || s == "_Web" || s == ordnerSpiele || s == ordnerUtilities,
				s == ordnerDownloads && mitDownloads:
				return nil
			case teile[0] == "_Web", teile[0] == ordnerSpiele && len(teile) == 2, teile[0] == ordnerUtilities && len(teile) == 2:
				return nil
			case len(teile) == 3 && teile[2] == ordnerInfo:
				return nil
			case len(teile) == 4 && teile[2] == ordnerInfo && (teile[3] == "dateien" || teile[3] == ordnerOnline) && mitDownloads:
				return nil
			}
			return filepath.SkipDir
		}
		if d.Type().IsRegular() && erlaubt(s) {
			return f(rel)
		}
		return nil
	})
}

// infoseite liefert alles für Infoseite und Vorab-Paket: Website, freie Bilder und eigene Skripte.
// Lokale Bilder bleiben draußen, der Katalog nennt sie dort auch nicht.
func infoseite(wurzel string, f func(rel string, inhalt []byte) error) error {
	k, _ := leseKatalog(wurzel)
	k = fuerOnline(k)
	js, err := katalogJS(k)
	if err != nil {
		return err
	}
	fest := map[string][]byte{"_Web/spiele.js": js, "_Web/modus.js": []byte("window.VORAB = true;\n")}
	lies := func(rel string) error {
		b, err := os.ReadFile(filepath.Join(wurzel, rel))
		if err != nil {
			return err
		}
		return f(rel, b)
	}
	for _, rel := range slices.Sorted(maps.Keys(fest)) {
		if err := f(filepath.FromSlash(rel), fest[rel]); err != nil {
			return err
		}
	}
	err = oeffentlich(wurzel, false, func(rel string) error {
		s := filepath.ToSlash(rel)
		if fest[s] != nil || strings.HasPrefix(s, ordnerSpiele+"/") || strings.HasPrefix(s, ordnerUtilities+"/") {
			return nil
		}
		return lies(rel)
	})
	if err != nil {
		return err
	}
	for art, liste := range map[string][]Eintrag{ordnerSpiele: k.Spiele, ordnerUtilities: k.Utilities} {
		for _, e := range liste {
			for _, p := range slices.Compact(slices.Sorted(slices.Values(append([]string{e.Cover}, e.Bilder...)))) {
				if p == "" {
					continue
				}
				p, err := url.PathUnescape(p)
				if err != nil {
					return err
				}
				if err := lies(filepath.FromSlash(p)); err != nil {
					return err
				}
			}
			for _, d := range e.Downloads {
				if d.Online && d.Pfad != "" {
					if err := lies(filepath.Join(art, e.ID, ordnerInfo, "dateien", d.Datei)); err != nil {
						return err
					}
				}
			}
		}
	}
	return nil
}

func stick(wurzel, ziel string) error {
	if st, err := os.Stat(ziel); err != nil || !st.IsDir() {
		return fmt.Errorf("Ziel %q gibt es nicht, zum Beispiel E:\\ angeben", ziel)
	}
	if err := bauen(wurzel); err != nil {
		return err
	}
	ziel = filepath.Join(ziel, "LANPARTY")
	if a, err := filepath.Abs(ziel); err != nil || a == wurzel {
		return errors.New("Ziel ist der Ordner selbst")
	}
	kopiert := 0
	k, _ := leseKatalog(wurzel)
	pakete := k.pakete()
	err := oeffentlich(wurzel, true, func(rel string) error {
		if s := filepath.ToSlash(rel); strings.HasPrefix(s, ordnerDownloads+"/") && !pakete[s] {
			return nil
		}
		von, nach := filepath.Join(wurzel, rel), filepath.Join(ziel, rel)
		a, err := os.Stat(von)
		if err != nil {
			return err
		}
		if b, err := os.Stat(nach); err == nil && b.Size() == a.Size() && b.ModTime().Sub(a.ModTime()).Abs() < 3*time.Second {
			return nil
		}
		if a.Size() > 50<<20 {
			fmt.Printf("  kopiere %s (%s)\n", rel, mb(a.Size()))
		}
		if err := kopiere(von, nach); err != nil {
			if a.Size() >= 4<<30 {
				return fmt.Errorf("%s: %w (über 4 GB: der Stick muss exFAT oder NTFS sein)", rel, err)
			}
			return err
		}
		os.Chtimes(nach, a.ModTime(), a.ModTime())
		kopiert++
		return nil
	})
	if err == nil {
		fmt.Printf("%d Dateien kopiert. Auf dem Stick LANPARTY\\LANPARTY.html öffnen.\n", kopiert)
	}
	return err
}

func kopiere(von, nach string) error {
	if err := os.MkdirAll(filepath.Dir(nach), 0o755); err != nil {
		return err
	}
	q, err := os.Open(von)
	if err != nil {
		return err
	}
	defer q.Close()
	z, err := os.Create(nach)
	if err != nil {
		return err
	}
	_, err = io.Copy(z, q)
	if e := z.Close(); err == nil {
		err = e
	}
	if err != nil {
		os.Remove(nach)
	}
	return err
}

func vorab(wurzel string) error {
	if err := bauen(wurzel); err != nil {
		return err
	}
	ziel := filepath.Join(wurzel, "LANPARTY-Vorab.zip")
	f, err := os.Create(ziel)
	if err != nil {
		return err
	}
	defer f.Close()
	z := zip.NewWriter(f)
	err = infoseite(wurzel, func(rel string, b []byte) error {
		w, err := z.Create("LANPARTY/" + filepath.ToSlash(rel))
		if err != nil {
			return err
		}
		_, err = w.Write(b)
		return err
	})
	if err != nil {
		return err
	}
	if err := z.Close(); err != nil {
		return err
	}
	fmt.Println("Fertig:", ziel)
	return nil
}

// seite schreibt die reine Infoseite ohne Downloads, zum Beispiel für GitHub Pages.
func seite(wurzel, ziel string) error {
	if l, err := os.ReadDir(ziel); err == nil && len(l) > 0 {
		return fmt.Errorf("Zielordner %q ist nicht leer", ziel)
	}
	_, warn := leseKatalog(wurzel)
	zeigeWarnungen(warn)
	err := infoseite(wurzel, func(rel string, b []byte) error {
		p := filepath.Join(ziel, rel)
		if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
			return err
		}
		return os.WriteFile(p, b, 0o644)
	})
	if err != nil {
		return err
	}
	return kopiere(filepath.Join(wurzel, "LANPARTY.html"), filepath.Join(ziel, "index.html"))
}
