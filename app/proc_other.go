//go:build !windows

package main

import (
	"fmt"
	"os"
	"path/filepath"
)

// Version de test : le jeu « tourne » tant que /tmp/cotw_game existe (contenu : "pid debut_ms").
func gameProc() (bool, uint32, int64) {
	b, err := os.ReadFile("/tmp/cotw_game")
	if err != nil {
		return false, 0, 0
	}
	var pid uint32
	var st int64
	fmt.Sscan(string(b), &pid, &st)
	return true, pid, st
}

func openFolder(p string) {}

const canAutostart = false

func setAutostart(on bool) {}

func openURL(u string) {}

func readShared(p string) ([]byte, error) { return os.ReadFile(p) }

func steamDir() string {
	if d := os.Getenv("COTW_STEAM"); d != "" {
		return d
	}
	h, _ := os.UserHomeDir()
	return filepath.Join(h, ".steam", "steam")
}
