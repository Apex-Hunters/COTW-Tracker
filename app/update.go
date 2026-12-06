package main

import (
	"archive/zip"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"time"
)

// ---------- mises à jour depuis les « Releases » GitHub ----------
//
// Chaque version publiée contient :
//   - COTW_Tracker.zip        : exe + icônes + LISEZ-MOI (mêmes chemins que le dossier installé)
//   - COTW_Tracker.zip.sha256 : empreinte du zip (vérifiée avant d'installer)
// Le texte de la version contient le journal des modifications en deux parties :
// une section « Français » et une section « English ».

type UpdateInfo struct {
	Current   string `json:"current"`
	Latest    string `json:"latest"`
	Available bool   `json:"available"`
	NotesFR   string `json:"notesFr"`
	NotesEN   string `json:"notesEn"`
	Date      string `json:"date"`
	Size      int64  `json:"size"`
	Page      string `json:"page"`
	Error     string `json:"error,omitempty"`
	zipURL    string
	shaURL    string
}

type UpdateStatus struct {
	State string `json:"state"` // idle / downloading / installing / restarting / error
	Pct   int    `json:"pct"`
	Error string `json:"error,omitempty"`
}

var upd struct {
	sync.Mutex
	info    *UpdateInfo
	checked time.Time
	status  UpdateStatus
}

var onRestart func() // relance le tracker après l'installation (fourni par la fenêtre Windows)

func releasesPage() string {
	return "https://github.com/" + RepoOwner + "/" + RepoName + "/releases"
}

func repoPage() string { return "https://github.com/" + RepoOwner + "/" + RepoName }

// parseVer("v1.2.3") → [1 2 3]
func parseVer(s string) [3]int {
	var v [3]int
	s = strings.TrimPrefix(strings.TrimSpace(s), "v")
	for i, p := range strings.SplitN(s, ".", 3) {
		n, _ := strconv.Atoi(strings.TrimFunc(p, func(r rune) bool { return r < '0' || r > '9' }))
		v[i] = n
	}
	return v
}

func newer(a, b string) bool { // a > b ?
	x, y := parseVer(a), parseVer(b)
	for i := 0; i < 3; i++ {
		if x[i] != y[i] {
			return x[i] > y[i]
		}
	}
	return false
}

// splitNotes sépare le texte de la version en partie française et partie anglaise.
func splitNotes(body string) (fr, en string) {
	var cur *strings.Builder
	var bf, be strings.Builder
	for _, line := range strings.Split(strings.ReplaceAll(body, "\r", ""), "\n") {
		l := strings.ToLower(line)
		if strings.HasPrefix(strings.TrimSpace(line), "#") {
			if strings.Contains(l, "français") || strings.Contains(l, "francais") {
				cur = &bf
				continue
			}
			if strings.Contains(l, "english") {
				cur = &be
				continue
			}
		}
		if cur != nil {
			cur.WriteString(line + "\n")
		}
	}
	fr, en = strings.TrimSpace(bf.String()), strings.TrimSpace(be.String())
	if fr == "" && en == "" {
		fr, en = strings.TrimSpace(body), strings.TrimSpace(body)
	}
	if fr == "" {
		fr = en
	}
	if en == "" {
		en = fr
	}
	return
}

var httpc = &http.Client{Timeout: 30 * time.Second}

func ghGet(url string) (*http.Response, error) {
	req, _ := http.NewRequest("GET", url, nil)
	req.Header.Set("User-Agent", "COTW-Tracker/"+AppVersion)
	req.Header.Set("Accept", "application/vnd.github+json")
	return httpc.Do(req)
}

// CheckUpdate interroge GitHub (au plus une fois toutes les 10 min sauf si force).
func CheckUpdate(force bool) *UpdateInfo {
	upd.Lock()
	if !force && upd.info != nil && time.Since(upd.checked) < 10*time.Minute {
		i := upd.info
		upd.Unlock()
		return i
	}
	upd.Unlock()
	info := &UpdateInfo{Current: AppVersion, Page: releasesPage()}
	api := "https://api.github.com"
	if a := os.Getenv("COTW_UPDATE_API"); a != "" { // pour les tests
		api = a
	}
	resp, err := ghGet(api + "/repos/" + RepoOwner + "/" + RepoName + "/releases/latest")
	if err != nil {
		info.Error = "offline"
	} else {
		defer resp.Body.Close()
		switch {
		case resp.StatusCode == 404:
			info.Error = "norelease"
		case resp.StatusCode != 200:
			info.Error = "http " + strconv.Itoa(resp.StatusCode)
		default:
			var r struct {
				Tag    string `json:"tag_name"`
				Body   string `json:"body"`
				Date   string `json:"published_at"`
				Assets []struct {
					Name string `json:"name"`
					URL  string `json:"browser_download_url"`
					Size int64  `json:"size"`
				} `json:"assets"`
			}
			if json.NewDecoder(resp.Body).Decode(&r) != nil {
				info.Error = "bad response"
				break
			}
			info.Latest = strings.TrimPrefix(r.Tag, "v")
			info.Date = r.Date
			info.NotesFR, info.NotesEN = splitNotes(r.Body)
			for _, a := range r.Assets {
				switch strings.ToLower(a.Name) {
				case "cotw_tracker.zip":
					info.zipURL, info.Size = a.URL, a.Size
				case "cotw_tracker.zip.sha256":
					info.shaURL = a.URL
				}
			}
			info.Available = newer(info.Latest, AppVersion) && info.zipURL != ""
		}
	}
	upd.Lock()
	upd.info, upd.checked = info, time.Now()
	upd.Unlock()
	return info
}

func setStatus(state string, pct int, err error) {
	upd.Lock()
	upd.status = UpdateStatus{State: state, Pct: pct}
	if err != nil {
		upd.status.Error = err.Error()
	}
	upd.Unlock()
}

func GetStatus() UpdateStatus {
	upd.Lock()
	defer upd.Unlock()
	return upd.status
}

// ApplyUpdate télécharge, vérifie et installe la dernière version, puis relance le tracker.
func ApplyUpdate(dataDir string) {
	upd.Lock()
	busy := upd.status.State == "downloading" || upd.status.State == "installing" || upd.status.State == "restarting"
	info := upd.info
	upd.Unlock()
	if busy {
		return
	}
	if info == nil || !info.Available {
		info = CheckUpdate(true)
	}
	if !info.Available {
		setStatus("error", 0, errors.New("no update"))
		return
	}
	setStatus("downloading", 0, nil)
	go func() {
		if err := install(info, dataDir); err != nil {
			setStatus("error", 0, err)
			return
		}
		// garder les notes pour l'écran « Nouveautés » après le redémarrage
		writeJSON(filepath.Join(dataDir, "whatsnew.json"), map[string]string{
			"version": info.Latest, "fr": info.NotesFR, "en": info.NotesEN})
		setStatus("restarting", 100, nil)
		time.Sleep(600 * time.Millisecond)
		if onRestart != nil {
			onRestart()
		}
	}()
}

type progressWriter struct {
	n, total int64
}

func (p *progressWriter) Write(b []byte) (int, error) {
	p.n += int64(len(b))
	if p.total > 0 {
		setStatus("downloading", int(p.n*100/p.total), nil)
	}
	return len(b), nil
}

func install(info *UpdateInfo, dataDir string) error {
	tmp := filepath.Join(os.TempDir(), "COTW_Tracker_update.zip")
	defer os.Remove(tmp)
	resp, err := (&http.Client{Timeout: 10 * time.Minute}).Get(info.zipURL)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	if resp.StatusCode != 200 {
		return fmt.Errorf("download http %d", resp.StatusCode)
	}
	f, err := os.Create(tmp)
	if err != nil {
		return err
	}
	h := sha256.New()
	_, err = io.Copy(io.MultiWriter(f, h, &progressWriter{total: info.Size}), io.LimitReader(resp.Body, 500<<20))
	f.Close()
	if err != nil {
		return err
	}
	if info.shaURL != "" { // vérification de l'empreinte
		r, err := ghGet(info.shaURL)
		if err != nil {
			return err
		}
		b, _ := io.ReadAll(io.LimitReader(r.Body, 4096))
		r.Body.Close()
		want := strings.ToLower(strings.Fields(string(b) + " x")[0])
		if want != hex.EncodeToString(h.Sum(nil)) {
			return errors.New("checksum mismatch")
		}
	}
	setStatus("installing", 100, nil)
	return extractUpdate(tmp, exeDir())
}

// extractUpdate remplace les fichiers du dossier du tracker. L'exe en cours d'exécution
// ne peut pas être écrasé sous Windows, mais il peut être renommé : on le met de côté
// (COTW_Tracker.old.exe, supprimé au prochain démarrage) et on écrit le nouveau à sa place.
func extractUpdate(zipPath, dir string) error {
	zr, err := zip.OpenReader(zipPath)
	if err != nil {
		return err
	}
	defer zr.Close()
	self, _ := os.Executable()
	selfName := strings.ToLower(filepath.Base(self))
	base, _ := filepath.Abs(dir)
	for _, zf := range zr.File {
		name := filepath.FromSlash(zf.Name)
		dst := filepath.Join(base, name)
		if rel, err := filepath.Rel(base, dst); err != nil || strings.HasPrefix(rel, "..") {
			continue // chemin hors du dossier : ignoré
		}
		if zf.FileInfo().IsDir() {
			os.MkdirAll(dst, 0o755)
			continue
		}
		os.MkdirAll(filepath.Dir(dst), 0o755)
		if strings.ToLower(filepath.Base(dst)) == selfName || strings.EqualFold(filepath.Ext(dst), ".exe") {
			old := strings.TrimSuffix(dst, filepath.Ext(dst)) + ".old.exe"
			os.Remove(old)
			if _, err := os.Stat(dst); err == nil {
				if err := os.Rename(dst, old); err != nil {
					return err
				}
			}
		}
		rc, err := zf.Open()
		if err != nil {
			return err
		}
		out, err := os.Create(dst + ".part")
		if err == nil {
			_, err = io.Copy(out, rc)
			out.Close()
		}
		rc.Close()
		if err != nil {
			return err
		}
		os.Remove(dst)
		if err := os.Rename(dst+".part", dst); err != nil {
			return err
		}
	}
	return nil
}

// cleanupOld supprime l'ancien exe laissé par une mise à jour.
func cleanupOld() {
	self, err := os.Executable()
	if err != nil {
		return
	}
	old := strings.TrimSuffix(self, filepath.Ext(self)) + ".old.exe"
	for i := 0; i < 20; i++ {
		if err := os.Remove(old); err == nil || os.IsNotExist(err) {
			return
		}
		time.Sleep(500 * time.Millisecond)
	}
}
