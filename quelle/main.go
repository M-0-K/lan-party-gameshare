// lanparty: lokale Spieleseite für die LAN-Party. Eine Datei, keine Installation.
package main

import (
	"fmt"
	"os"
	"path/filepath"
)

func main() {
	wurzel, err := os.Getwd()
	if exe, e := os.Executable(); e == nil && os.Getenv("LANPARTY_ORDNER") == "" {
		wurzel = filepath.Dir(exe)
	} else if o := os.Getenv("LANPARTY_ORDNER"); o != "" {
		wurzel, err = filepath.Abs(o)
	}
	if err == nil {
		if _, e := os.Stat(filepath.Join(wurzel, "LANPARTY.html")); e != nil {
			err = fmt.Errorf("LANPARTY.html fehlt in %s", wurzel)
		}
	}
	befehl := "start"
	if len(os.Args) > 1 {
		befehl = os.Args[1]
	}
	if err == nil {
		switch befehl {
		case "start":
			err = starten(wurzel)
		case "bauen":
			err = bauen(wurzel)
		case "laden":
			err = laden(wurzel)
		case "vorab":
			err = vorab(wurzel)
		case "stick":
			if len(os.Args) < 3 {
				err = fmt.Errorf("Laufwerk fehlt, zum Beispiel: lanparty.exe stick E:\\")
			} else {
				err = stick(wurzel, os.Args[2])
			}
		case "seite":
			if len(os.Args) < 3 {
				err = fmt.Errorf("Zielordner fehlt, zum Beispiel: lanparty.exe seite public")
			} else {
				err = seite(wurzel, os.Args[2])
			}
		default:
			err = fmt.Errorf("unbekannter Befehl %q (start, bauen, laden, stick, vorab, seite)", befehl)
		}
	}
	if err != nil {
		fmt.Println("FEHLER:", err)
		os.Exit(1)
	}
}
