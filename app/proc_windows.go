//go:build windows

package main

import (
	"io"
	"os"
	"os/exec"
	"strings"
	"syscall"
	"unsafe"

	"golang.org/x/sys/windows"
	"golang.org/x/sys/windows/registry"
)

// readShared lit un fichier en laissant le jeu libre de l'écrire, le remplacer ou le supprimer
// pendant la lecture (os.ReadFile bloque le remplacement du fichier tant qu'il est ouvert).
func readShared(p string) ([]byte, error) {
	name, err := windows.UTF16PtrFromString(p)
	if err != nil {
		return nil, err
	}
	h, err := windows.CreateFile(name, windows.GENERIC_READ,
		windows.FILE_SHARE_READ|windows.FILE_SHARE_WRITE|windows.FILE_SHARE_DELETE, nil,
		windows.OPEN_EXISTING, windows.FILE_ATTRIBUTE_NORMAL, 0)
	if err != nil {
		return nil, err
	}
	f := os.NewFile(uintptr(h), p)
	defer f.Close()
	return io.ReadAll(f)
}

// gameProc indique si le jeu tourne, avec son PID et son heure de lancement (ms).
func gameProc() (bool, uint32, int64) {
	snap, err := syscall.CreateToolhelp32Snapshot(syscall.TH32CS_SNAPPROCESS, 0)
	if err != nil {
		return false, 0, 0
	}
	defer syscall.CloseHandle(snap)
	var pe syscall.ProcessEntry32
	pe.Size = uint32(unsafe.Sizeof(pe))
	for err = syscall.Process32First(snap, &pe); err == nil; err = syscall.Process32Next(snap, &pe) {
		if !strings.EqualFold(syscall.UTF16ToString(pe.ExeFile[:]), "theHunterCotW_F.exe") {
			continue
		}
		var start int64
		if h, e := syscall.OpenProcess(0x1000, false, pe.ProcessID); e == nil { // PROCESS_QUERY_LIMITED_INFORMATION
			var c, x, k, u syscall.Filetime
			if syscall.GetProcessTimes(h, &c, &x, &k, &u) == nil {
				start = c.Nanoseconds() / 1e6
			}
			syscall.CloseHandle(h)
		}
		return true, pe.ProcessID, start
	}
	return false, 0, 0
}

func openFolder(p string) { exec.Command("explorer", p).Start() }

const canAutostart = true

const runKey = `Software\Microsoft\Windows\CurrentVersion\Run`

// setAutostart ajoute (ou retire) le tracker du démarrage de Windows, lancé en arrière-plan.
func setAutostart(on bool) {
	k, err := registry.OpenKey(registry.CURRENT_USER, runKey, registry.SET_VALUE)
	if err != nil {
		return
	}
	defer k.Close()
	if on {
		if exe, err := os.Executable(); err == nil {
			k.SetStringValue("COTW Tracker", `"`+exe+`" --background`)
		}
	} else {
		k.DeleteValue("COTW Tracker")
	}
}

func openURL(u string) { exec.Command("rundll32", "url.dll,FileProtocolHandler", u).Start() }

// steamDir : dossier d'installation de Steam (registre), pour lire le pseudo du joueur.
func steamDir() string {
	k, err := registry.OpenKey(registry.CURRENT_USER, `Software\Valve\Steam`, registry.QUERY_VALUE)
	if err != nil {
		return `C:\Program Files (x86)\Steam`
	}
	defer k.Close()
	v, _, err := k.GetStringValue("SteamPath")
	if err != nil || v == "" {
		return `C:\Program Files (x86)\Steam`
	}
	return v
}
