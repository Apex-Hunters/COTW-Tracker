package main

// Protection contre les plantages : une erreur inattendue (sauvegarde bizarre, donnée manquante…)
// est notée dans errors.log au lieu de fermer ou de figer le tracker.

import (
	"fmt"
	"os"
	"path/filepath"
	"runtime/debug"
	"sync"
	"time"
)

var (
	logMu   sync.Mutex
	logPath string
)

// setupCrashLog prépare errors.log et crash.log dans le dossier de données.
// crash.log reçoit aussi les plantages qu'on ne peut pas rattraper (pour comprendre ce qui s'est passé).
func setupCrashLog(dataDir string) {
	logPath = filepath.Join(dataDir, "errors.log")
	diagPath = filepath.Join(dataDir, "diag.log")
	if st, err := os.Stat(logPath); err == nil && st.Size() > 512<<10 {
		os.Rename(logPath, logPath+".old")
	}
	if f, err := os.OpenFile(filepath.Join(dataDir, "crash.log"), os.O_CREATE|os.O_WRONLY|os.O_APPEND, 0o644); err == nil {
		fmt.Fprintf(f, "\n--- démarrage v%s %s ---\n", AppVersion, time.Now().Format("2006-01-02 15:04:05"))
		debug.SetCrashOutput(f, debug.CrashOptions{})
	}
	diag("--- démarrage v%s (fuseau %s)", AppVersion, time.Now().Format("-07:00"))
}

// logError ajoute une ligne datée à errors.log.
func logError(format string, a ...interface{}) {
	if logPath == "" {
		return
	}
	logMu.Lock()
	defer logMu.Unlock()
	f, err := os.OpenFile(logPath, os.O_CREATE|os.O_WRONLY|os.O_APPEND, 0o644)
	if err != nil {
		return
	}
	defer f.Close()
	fmt.Fprintf(f, "%s v%s %s\n", time.Now().Format("2006-01-02 15:04:05"), AppVersion, fmt.Sprintf(format, a...))
}

// catchPanic s'utilise avec defer : rattrape une erreur et la note sans arrêter le tracker.
func catchPanic(where string) {
	if r := recover(); r != nil {
		logError("erreur rattrapée (%s) : %v\n%s", where, r, debug.Stack())
	}
}

// safe exécute f avec le verrou du moniteur. Le verrou est toujours rendu, même en cas d'erreur
// (avant, une erreur pendant la construction de la vue laissait le verrou pris et figeait tout).
func (mo *Monitor) safe(where string, f func()) {
	mo.mu.Lock()
	defer mo.mu.Unlock()
	defer catchPanic(where)
	f()
}

// diag ajoute une ligne à diag.log : ce que le tracker voit passer (compteur « non récupérés »,
// nouveaux prélèvements, lignes ajoutées au fil, échanges en multi). Sert à comprendre un souci
// signalé par un joueur sans avoir sa machine sous la main.
var diagPath string

func diag(format string, a ...interface{}) {
	if diagPath == "" {
		return
	}
	logMu.Lock()
	defer logMu.Unlock()
	if st, err := os.Stat(diagPath); err == nil && st.Size() > 1<<20 {
		os.Rename(diagPath, diagPath+".old")
	}
	f, err := os.OpenFile(diagPath, os.O_CREATE|os.O_WRONLY|os.O_APPEND, 0o644)
	if err != nil {
		return
	}
	defer f.Close()
	fmt.Fprintf(f, "%s %s\n", time.Now().Format("2006-01-02 15:04:05"), fmt.Sprintf(format, a...))
}
