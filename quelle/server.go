package main

import (
	"crypto/rand"
	"crypto/subtle"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"math/big"
	"net"
	"net/http"
	"os"
	"path"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"time"
)

type Runde struct {
	Spiel   string `json:"spiel"`
	Stimmen int    `json:"stimmen"`
	Gelost  bool   `json:"gelost"`
	Zeit    string `json:"zeit"`
}

type Stand struct {
	Likes   map[string][]string `json:"likes"`   // Spiel -> Browser
	Stimmen map[string][]string `json:"stimmen"` // Browser -> Spiele
	Verlauf []Runde             `json:"verlauf"`
	Besitz  map[string][]string `json:"besitz"` // Spiel -> Browser, die den Kauf bestätigt haben
}

type Server struct {
	wurzel string
	ein    Einstellungen
	mu     sync.Mutex
	stand  Stand
	spiele map[string]bool
	kauf   map[string]bool
	pakete map[string]bool
}

// erlaubt entscheidet, was öffentlich ist: Website, Bilder, angebotene Dateien, ZIPs.
// Spielordner selbst, Aussortiertes und Einstellungen bleiben unsichtbar.
func erlaubt(p string) bool {
	t := strings.Split(p, "/")
	for _, x := range t {
		if x == "" || strings.HasPrefix(x, ".") {
			return false
		}
	}
	switch {
	case p == "LANPARTY.html":
		return true
	case t[0] == "_Web":
		return len(t) >= 2
	case t[0] == ordnerDownloads:
		return len(t) == 2 && strings.HasSuffix(t[1], ".zip")
	case t[0] == ordnerSpiele || t[0] == ordnerUtilities:
		if len(t) < 4 || t[2] != ordnerInfo || strings.HasPrefix(t[1], "_") {
			return false
		}
		return len(t) == 4 && istBild(t[3]) || len(t) == 5 && t[3] == ordnerOnline && istBild(t[4]) ||
			len(t) == 5 && t[3] == "dateien" && !strings.HasSuffix(t[4], ".teil")
	}
	return false
}

func (s *Server) datei(w http.ResponseWriter, r *http.Request) {
	p := strings.TrimPrefix(path.Clean("/"+r.URL.Path), "/")
	if p == "" {
		p = "LANPARTY.html"
	}
	lokal, err := filepath.Localize(p)
	if err != nil || !erlaubt(p) {
		http.NotFound(w, r)
		return
	}
	if strings.HasPrefix(p, ordnerDownloads+"/") {
		s.mu.Lock()
		ok := s.pakete[p]
		s.mu.Unlock()
		if !ok {
			http.NotFound(w, r)
			return
		}
	}
	s.sende(w, r, p, lokal)
}

// besitzer gibt Kaufspiele nur im lokalen Netz und nur nach Bestätigung heraus.
func (s *Server) besitzer(w http.ResponseWriter, r *http.Request) {
	p := strings.TrimPrefix(path.Clean("/"+r.URL.Path), "/")
	t := strings.Split(p, "/")
	lokal, err := filepath.Localize(p)
	if err != nil || len(t) != 3 || t[0] != ordnerBesitzer || strings.HasPrefix(t[2], ".") || strings.HasSuffix(t[2], ".neu") {
		http.NotFound(w, r)
		return
	}
	h, _, _ := net.SplitHostPort(r.RemoteAddr)
	if ip := net.ParseIP(h); ip == nil || !ip.IsPrivate() && !ip.IsLoopback() && !ip.IsLinkLocalUnicast() {
		http.Error(w, "Nur im lokalen Netz.", http.StatusForbidden)
		return
	}
	wer := s.wer(w, r)
	s.mu.Lock()
	ok := s.kauf[t[1]] && slices.Contains(s.stand.Besitz[t[1]], wer)
	s.mu.Unlock()
	if !ok {
		http.Error(w, "Bitte erst auf der Spielseite bestätigen, dass du das Spiel gekauft hast.", http.StatusForbidden)
		return
	}
	s.sende(w, r, p, lokal)
}

func (s *Server) sende(w http.ResponseWriter, r *http.Request, p, lokal string) {
	f, err := os.Open(filepath.Join(s.wurzel, lokal))
	if err != nil {
		http.NotFound(w, r)
		return
	}
	defer f.Close()
	st, err := f.Stat()
	if err != nil || !st.Mode().IsRegular() {
		http.NotFound(w, r)
		return
	}
	w.Header().Set("Cache-Control", "no-cache")
	w.Header().Set("X-Content-Type-Options", "nosniff")
	if strings.HasPrefix(p, ordnerDownloads+"/") || strings.HasPrefix(p, ordnerBesitzer+"/") || strings.Contains(p, "/dateien/") {
		w.Header().Set("Content-Disposition", "attachment")
		w.Header().Set("Content-Type", "application/octet-stream")
	}
	switch path.Ext(p) { // Windows-Registry liefert hier manchmal Unsinn
	case ".js":
		w.Header().Set("Content-Type", "text/javascript; charset=utf-8")
	case ".css":
		w.Header().Set("Content-Type", "text/css; charset=utf-8")
	}
	http.ServeContent(w, r, st.Name(), st.ModTime(), f)
}

func (s *Server) wer(w http.ResponseWriter, r *http.Request) string {
	if c, err := r.Cookie("lanparty"); err == nil && len(c.Value) == 32 {
		if _, err := hex.DecodeString(c.Value); err == nil {
			return c.Value
		}
	}
	b := make([]byte, 16)
	rand.Read(b)
	id := hex.EncodeToString(b)
	http.SetCookie(w, &http.Cookie{Name: "lanparty", Value: id, Path: "/", HttpOnly: true, SameSite: http.SameSiteLaxMode, MaxAge: 90 * 24 * 3600})
	return id
}

func (s *Server) istAdmin(r *http.Request, pin string) bool {
	h, _, _ := net.SplitHostPort(r.RemoteAddr)
	if ip := net.ParseIP(h); ip != nil && ip.IsLoopback() {
		return true
	}
	return s.ein.PIN != "" && subtle.ConstantTimeCompare([]byte(pin), []byte(s.ein.PIN)) == 1
}

func (s *Server) antwort(w http.ResponseWriter, r *http.Request, wer string) {
	likes, stimmen := map[string]int{}, map[string]int{}
	meine := []string{}
	for sp, l := range s.stand.Likes {
		if len(l) > 0 {
			likes[sp] = len(l)
		}
		if slices.Contains(l, wer) {
			meine = append(meine, sp)
		}
	}
	for _, l := range s.stand.Stimmen {
		for _, sp := range l {
			stimmen[sp]++
		}
	}
	besitz := []string{}
	for sp, l := range s.stand.Besitz {
		if slices.Contains(l, wer) {
			besitz = append(besitz, sp)
		}
	}
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.Header().Set("Cache-Control", "no-store")
	json.NewEncoder(w).Encode(map[string]any{
		"besitz": besitz,
		"likes":  likes, "meineLikes": meine,
		"stimmen": stimmen, "meineStimmen": append([]string{}, s.stand.Stimmen[wer]...),
		"waehler": len(s.stand.Stimmen), "proPerson": s.ein.Stimmen,
		"verlauf": append([]Runde{}, s.stand.Verlauf...),
		"admin":   s.istAdmin(r, ""), "pin": s.ein.PIN != "",
	})
}

func (s *Server) speichern() error {
	return schreibeJSON(filepath.Join(s.wurzel, ordnerDaten, "stand.json"), s.stand)
}

func setze(l []string, x string, an bool) []string {
	l = slices.DeleteFunc(slices.Clone(l), func(y string) bool { return y == x })
	if an {
		l = append(l, x)
	}
	return l
}

func (s *Server) api(w http.ResponseWriter, r *http.Request) {
	wer := s.wer(w, r)
	was := strings.TrimPrefix(r.URL.Path, "/api/")
	if was == "stand" && r.Method == http.MethodGet {
		s.mu.Lock()
		defer s.mu.Unlock()
		s.antwort(w, r, wer)
		return
	}
	// JSON-Pflicht verhindert, dass fremde Webseiten heimlich mitstimmen.
	if r.Method != http.MethodPost || !strings.HasPrefix(r.Header.Get("Content-Type"), "application/json") {
		http.Error(w, "nur POST mit JSON", http.StatusMethodNotAllowed)
		return
	}
	var ein struct {
		ID  string `json:"id"`
		An  bool   `json:"an"`
		PIN string `json:"pin"`
	}
	if json.NewDecoder(http.MaxBytesReader(w, r.Body, 4096)).Decode(&ein) != nil {
		http.Error(w, "kaputte Anfrage", http.StatusBadRequest)
		return
	}
	if was == "runde" && !s.istAdmin(r, ein.PIN) {
		time.Sleep(time.Second) // bremst PIN-Raten
		http.Error(w, "Die PIN stimmt nicht.", http.StatusForbidden)
		return
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if (was == "like" || was == "stimme") && !s.spiele[ein.ID] || was == "besitz" && !s.kauf[ein.ID] {
		http.Error(w, "Dieses Spiel gibt es nicht mehr.", http.StatusNotFound)
		return
	}
	switch was {
	case "like":
		s.stand.Likes[ein.ID] = setze(s.stand.Likes[ein.ID], wer, ein.An)
	case "besitz":
		s.stand.Besitz[ein.ID] = setze(s.stand.Besitz[ein.ID], wer, ein.An)
	case "stimme":
		neu := setze(s.stand.Stimmen[wer], ein.ID, ein.An)
		if len(neu) > s.ein.Stimmen {
			http.Error(w, fmt.Sprintf("Du hast schon alle %d Stimmen vergeben. Nimm erst eine zurück.", s.ein.Stimmen), http.StatusConflict)
			return
		}
		if len(neu) == 0 {
			delete(s.stand.Stimmen, wer)
		} else {
			s.stand.Stimmen[wer] = neu
		}
	case "runde":
		s.beendeRunde()
	default:
		http.NotFound(w, r)
		return
	}
	if err := s.speichern(); err != nil {
		fmt.Println("  ! Stand nicht gespeichert:", err)
	}
	s.antwort(w, r, wer)
}

func (s *Server) beendeRunde() {
	zahl := map[string]int{}
	best := 0
	for _, l := range s.stand.Stimmen {
		for _, sp := range l {
			if s.spiele[sp] {
				zahl[sp]++
				best = max(best, zahl[sp])
			}
		}
	}
	if best == 0 {
		return
	}
	var vorn []string
	for sp, n := range zahl {
		if n == best {
			vorn = append(vorn, sp)
		}
	}
	slices.Sort(vorn)
	i, _ := rand.Int(rand.Reader, big.NewInt(int64(len(vorn))))
	s.stand.Verlauf = append(s.stand.Verlauf, Runde{vorn[i.Int64()], best, len(vorn) > 1, time.Now().Format("15:04")})
	s.stand.Stimmen = map[string][]string{}
}

func (s *Server) neuEinlesen(zeigen bool) {
	k, warn := leseKatalog(s.wurzel)
	if err := schreibeKatalog(s.wurzel, k); err != nil {
		fmt.Println("  !", err)
	}
	m, kauf := map[string]bool{}, map[string]bool{}
	for _, e := range k.Spiele {
		m[e.ID] = true
		kauf[e.ID] = e.Bezug == "kauf"
	}
	s.mu.Lock()
	neu := len(m) != len(s.spiele)
	s.spiele, s.kauf, s.pakete = m, kauf, k.pakete()
	s.mu.Unlock()
	if zeigen {
		zeigeWarnungen(warn)
	}
	if zeigen || neu {
		fmt.Printf("%d Spiele, %d Utilities.\n", len(k.Spiele), len(k.Utilities))
	}
}

func neuerServer(wurzel string) (*Server, error) {
	s := &Server{wurzel: wurzel, ein: leseEinstellungen(wurzel)}
	p := filepath.Join(wurzel, ordnerDaten, "stand.json")
	if err := leseJSON(p, &s.stand); err != nil && !os.IsNotExist(err) {
		return nil, fmt.Errorf("_Daten/stand.json ist beschädigt, bitte umbenennen oder löschen: %w", err)
	}
	if s.stand.Likes == nil {
		s.stand.Likes = map[string][]string{}
	}
	if s.stand.Besitz == nil {
		s.stand.Besitz = map[string][]string{}
	}
	if s.stand.Stimmen == nil {
		s.stand.Stimmen = map[string][]string{}
	}
	return s, nil
}

func (s *Server) handler() http.Handler {
	m := http.NewServeMux()
	m.HandleFunc("/api/", s.api)
	m.HandleFunc("/"+ordnerBesitzer+"/", s.besitzer)
	m.HandleFunc("/", s.datei)
	return m
}

func adressen() (l []string) {
	a, _ := net.InterfaceAddrs()
	for _, x := range a {
		if n, ok := x.(*net.IPNet); ok && n.IP.To4() != nil && !n.IP.IsLoopback() && !n.IP.IsLinkLocalUnicast() {
			l = append(l, n.IP.String())
		}
	}
	return
}

func starten(wurzel string) error {
	s, err := neuerServer(wurzel)
	if err != nil {
		return err
	}
	s.neuEinlesen(true)
	port := s.ein.Port
	l, err := net.Listen("tcp", fmt.Sprintf(":%d", port))
	if err != nil && port != 8080 {
		fmt.Printf("  ! Port %d ist belegt oder gesperrt, nehme 8080.\n", port)
		port = 8080
		l, err = net.Listen("tcp", ":8080")
	}
	if err != nil {
		return err
	}
	zusatz := ""
	if port != 80 {
		zusatz = fmt.Sprintf(":%d", port)
	}
	fmt.Println("\nDie Seite läuft. Adressen für die anderen:")
	for _, a := range adressen() {
		fmt.Printf("    http://%s%s\n", a, zusatz)
	}
	fmt.Printf("Auf diesem PC:\n    http://localhost%s\n\nFragt die Firewall: private Netzwerke zulassen.\nBeenden: Fenster schließen.\n\n", zusatz)
	go func() {
		for range time.Tick(10 * time.Second) {
			s.neuEinlesen(false)
		}
	}()
	h := &http.Server{Handler: s.handler(), ReadHeaderTimeout: 10 * time.Second}
	return h.Serve(l)
}
