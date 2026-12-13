package main

import (
	_ "embed"
	"encoding/json"
	"fmt"
	"io"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"
)

//go:embed ui/index.html
var indexHTML []byte

func exeDir() string {
	exe, err := os.Executable()
	if err != nil {
		return "."
	}
	return filepath.Dir(exe)
}

func picturesDir() string {
	home, _ := os.UserHomeDir()
	pics := filepath.Join(home, "Pictures")
	if _, err := os.Stat(pics); err != nil {
		pics = home
	}
	return filepath.Join(pics, "COTW Tracker")
}

func startServer(mo *Monitor) (string, error) {
	mux := http.NewServeMux()
	mux.HandleFunc("/", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		w.Header().Set("Cache-Control", "no-store")
		w.Write(indexHTML)
	})
	mux.Handle("/icons/", http.StripPrefix("/icons/", http.FileServer(http.Dir(filepath.Join(exeDir(), "icons")))))
	mux.HandleFunc("/api/state", func(w http.ResponseWriter, r *http.Request) {
		res := -1
		if s := r.URL.Query().Get("res"); s != "" {
			res, _ = strconv.Atoi(s)
		}
		b := []byte("{}")
		mo.safe("vue", func() { b, _ = json.Marshal(mo.View(res)) })
		w.Header().Set("Content-Type", "application/json")
		w.Write(b)
	})
	mux.HandleFunc("/api/stats", func(w http.ResponseWriter, r *http.Request) {
		b := []byte("{}")
		mo.safe("stats", func() { b, _ = json.Marshal(mo.Stats()) })
		w.Header().Set("Content-Type", "application/json")
		w.Write(b)
	})
	mux.HandleFunc("/api/stream", func(w http.ResponseWriter, r *http.Request) {
		fl, ok := w.(http.Flusher)
		if !ok {
			http.Error(w, "stream", 500)
			return
		}
		w.Header().Set("Content-Type", "text/event-stream")
		w.Header().Set("Cache-Control", "no-cache")
		c := make(chan int64, 4)
		mo.mu.Lock()
		mo.subs[c] = true
		ver := mo.version
		mo.mu.Unlock()
		defer func() { mo.mu.Lock(); delete(mo.subs, c); mo.mu.Unlock() }()
		fmt.Fprintf(w, "data: %d\n\n", ver)
		fl.Flush()
		ping := time.NewTicker(15 * time.Second)
		defer ping.Stop()
		for {
			select {
			case v := <-c:
				fmt.Fprintf(w, "data: %d\n\n", v)
				fl.Flush()
			case <-ping.C:
				fmt.Fprint(w, ": ping\n\n")
				fl.Flush()
			case <-r.Context().Done():
				return
			}
		}
	})
	mux.HandleFunc("/api/import", func(w http.ResponseWriter, r *http.Request) {
		var body struct{ Kills []Kill }
		if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
			http.Error(w, "fichier invalide", 400)
			return
		}
		n := 0
		mo.safe("import", func() { n = mo.importKills(body.Kills); mo.bump() })
		fmt.Fprintf(w, `{"added":%d}`, n)
	})
	mux.HandleFunc("/api/export", func(w http.ResponseWriter, r *http.Request) {
		var b []byte
		mo.safe("export", func() {
			b, _ = json.MarshalIndent(map[string]interface{}{"format": "cotw-tracker-kills", "version": 1, "kills": mo.kills}, "", " ")
		})
		w.Header().Set("Content-Type", "application/json")
		w.Header().Set("Content-Disposition", `attachment; filename="cotw-tracker-`+time.Now().Format("2006-01-02")+`.json"`)
		w.Write(b)
	})
	mux.HandleFunc("/api/kill/delete", func(w http.ResponseWriter, r *http.Request) {
		id := r.URL.Query().Get("id")
		mo.mu.Lock()
		out := mo.kills[:0]
		for _, k := range mo.kills {
			if k.ID != id {
				out = append(out, k)
			}
		}
		mo.kills = out
		delete(mo.knownKill, id)
		writeJSON(filepath.Join(mo.dataDir, "kills.json"), mo.kills)
		mo.bump()
		mo.mu.Unlock()
		w.Write([]byte("{}"))
	})
	mux.HandleFunc("/api/events/clear", func(w http.ResponseWriter, r *http.Request) {
		mo.mu.Lock()
		mo.events = nil
		writeJSON(filepath.Join(mo.dataDir, "events.json"), mo.events)
		mo.bump()
		mo.mu.Unlock()
		w.Write([]byte("{}"))
	})

	mux.HandleFunc("/api/settings", func(w http.ResponseWriter, r *http.Request) {
		mo.mu.Lock()
		if r.Method == http.MethodPost {
			var in map[string]interface{}
			if json.NewDecoder(r.Body).Decode(&in) == nil {
				mo.settings.Apply(in)
				mo.saveSettings()
				if onSettings != nil {
					go onSettings(mo.settings)
				}
			}
		}
		b, _ := json.Marshal(mo.settings.Public())
		mo.mu.Unlock()
		w.Header().Set("Content-Type", "application/json")
		w.Write(b)
	})
	mux.HandleFunc("/api/search", func(w http.ResponseWriter, r *http.Request) {
		q := r.URL.Query()
		want := map[string]bool{}
		for _, x := range strings.Split(q.Get("want"), ",") {
			if x != "" {
				want[x] = true
			}
		}
		b := []byte("[]")
		mo.safe("recherche", func() { b, _ = json.Marshal(mo.Search(q.Get("sp"), q.Get("g"), q.Get("fur"), want, 400)) })
		w.Header().Set("Content-Type", "application/json")
		w.Write(b)
	})
	mux.HandleFunc("/api/species", func(w http.ResponseWriter, r *http.Request) {
		b, _ := json.Marshal(speciesCatalog())
		w.Header().Set("Content-Type", "application/json")
		w.Write(b)
	})
	mux.HandleFunc("/api/update/check", func(w http.ResponseWriter, r *http.Request) {
		b, _ := json.Marshal(CheckUpdate(r.URL.Query().Get("force") == "1"))
		w.Header().Set("Content-Type", "application/json")
		w.Write(b)
	})
	mux.HandleFunc("/api/update/apply", func(w http.ResponseWriter, r *http.Request) {
		if r.Method == http.MethodPost {
			ApplyUpdate(mo.dataDir)
		}
		b, _ := json.Marshal(GetStatus())
		w.Write(b)
	})
	mux.HandleFunc("/api/update/status", func(w http.ResponseWriter, r *http.Request) {
		b, _ := json.Marshal(GetStatus())
		w.Header().Set("Content-Type", "application/json")
		w.Write(b)
	})
	mux.HandleFunc("/api/about", func(w http.ResponseWriter, r *http.Request) {
		b, _ := json.Marshal(map[string]string{"version": AppVersion, "credits": Credits, "repo": repoPage(), "releases": releasesPage()})
		w.Header().Set("Content-Type", "application/json")
		w.Write(b)
	})
	mux.HandleFunc("/api/whatsnew", func(w http.ResponseWriter, r *http.Request) {
		p := filepath.Join(mo.dataDir, "whatsnew.json")
		if r.Method == http.MethodPost {
			os.Remove(p)
			w.Write([]byte("{}"))
			return
		}
		b, err := os.ReadFile(p)
		if err != nil {
			b = []byte("{}")
		}
		w.Header().Set("Content-Type", "application/json")
		w.Write(b)
	})
	mux.HandleFunc("/api/open", func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Query().Get("what") { // seulement les pages du projet
		case "repo":
			openURL(repoPage())
		case "releases":
			openURL(releasesPage())
		case "radmin":
			openURL("https://www.radmin-vpn.com/")
		case "logs":
			openFolder(mo.dataDir)
		}
		w.Write([]byte("{}"))
	})
	mux.HandleFunc("/api/mp", mo.handleMp)
	mux.HandleFunc("/api/party", mo.handleParty)
	mux.HandleFunc("/api/mobile", mo.handleMobile)
	mux.HandleFunc("/api/mobile/qr", mo.handleMobileQR)
	mux.HandleFunc("/api/ping", func(w http.ResponseWriter, r *http.Request) { w.Write([]byte("cotw-tracker")) })
	mux.HandleFunc("/api/show", func(w http.ResponseWriter, r *http.Request) {
		if onShow != nil {
			go onShow()
		}
		w.Write([]byte("{}"))
	})
	mux.HandleFunc("/api/i18n", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		w.Write(GD.I18nRaw)
	})
	mux.HandleFunc("/api/sessions", func(w http.ResponseWriter, r *http.Request) {
		b := []byte("[]")
		mo.safe("sessions", func() { b, _ = json.Marshal(mo.Sessions()) })
		w.Header().Set("Content-Type", "application/json")
		w.Write(b)
	})
	mux.HandleFunc("/api/session/ack", func(w http.ResponseWriter, r *http.Request) {
		mo.mu.Lock()
		if mo.pending == r.URL.Query().Get("id") {
			mo.pending = ""
			mo.bump()
		}
		mo.mu.Unlock()
		w.Write([]byte("{}"))
	})
	mux.HandleFunc("/api/png", func(w http.ResponseWriter, r *http.Request) {
		name := filepath.Base(r.URL.Query().Get("name"))
		if name == "" || name == "." || filepath.Ext(name) != ".png" {
			name = "session.png"
		}
		dir := picturesDir()
		os.MkdirAll(dir, 0o755)
		p := filepath.Join(dir, name)
		f, err := os.Create(p)
		if err == nil {
			_, err = io.Copy(f, io.LimitReader(r.Body, 30<<20))
			f.Close()
		}
		if err != nil {
			http.Error(w, err.Error(), 500)
			return
		}
		b, _ := json.Marshal(map[string]string{"path": p})
		w.Write(b)
	})
	mux.HandleFunc("/api/openfolder", func(w http.ResponseWriter, r *http.Request) {
		openFolder(picturesDir())
		w.Write([]byte("{}"))
	})

	ln, err := net.Listen("tcp", "127.0.0.1:47811")
	if err != nil {
		ln, err = net.Listen("tcp", "127.0.0.1:0")
		if err != nil {
			return "", err
		}
	}
	go http.Serve(ln, mux)
	return "http://" + ln.Addr().String() + "/", nil
}
