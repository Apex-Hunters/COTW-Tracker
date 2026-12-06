//go:build !windows

package main

import (
	"fmt"
	"os"
)

// Version de test (Linux) : sert l'interface sans fenêtre.
func main() {
	loadData()
	mo := NewMonitor()
	if d := os.Getenv("COTW_SAVES"); d != "" {
		mo.saveDir = d
	}
	go mo.Run()
	url, err := startServer(mo)
	if err != nil {
		panic(err)
	}
	fmt.Println(url)
	select {}
}
