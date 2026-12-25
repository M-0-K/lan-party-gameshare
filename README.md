# LANPARTY

Spieleseite für die LAN-Party: stöbern, herunterladen, einrichten, abstimmen.

| Wo | Was geht |
|---|---|
| LAN-Server (`Server_starten.cmd`) | alles |
| USB-Stick (`LANPARTY.html` doppelklicken) | alles außer Likes, Abstimmung und Kaufspielen |
| GitHub Pages, Vorab-Paket | ansehen, Anleitungen, Links zu Originalseiten |

## Einrichten

1. Repo klonen oder den Inhalt in den vorhandenen LANPARTY-Ordner legen.
2. `lanparty.exe` aus GitHub Actions (Artefakt `windows-exe`) in den Ordner legen oder selbst bauen:
   `cd quelle`, dann `go build -o ..\lanparty.exe .`
3. `Fehlende_Dateien_laden.cmd` starten, solange Internet da ist. Holt die Utilities.
4. `Server_starten.cmd` starten.

Optional `einstellungen.beispiel.json` als `einstellungen.json` kopieren: Titel, Port, Stimmen pro
Person und `admin_pin`. Runden beenden darf der Server-PC immer, andere Geräte nur mit PIN.

## Online-Seite

Einmalig auf GitHub unter *Settings > Pages* als Quelle *GitHub Actions* wählen. Danach baut jeder
Push auf `main` die Seite neu. Mit einem kostenlosen GitHub-Konto geht das nur in öffentlichen Repos.

## Neues Spiel

1. Spiel nach `Spiele\<Name>\` legen. Bei Kaufspielen bleibt der Ordner bis auf `_info` leer.
2. `Spiele\_Vorlage\_info` hineinkopieren und `info.json` ausfüllen. Unbenutzte Felder löschen.
3. Bilder nach `_info\` legen: `cover.jpg` wird das Titelbild, alle anderen werden Screenshots.
   Sie bleiben lokal (Server und Stick) und kommen nie ins Repo oder auf die Online-Seite.
   Bilder mit freier Lizenz dürfen nach `_info\online\`. Dazu Urheber und Lizenz in `bildnachweis` eintragen,
   zum Beispiel `["Teeworlds-Team, CC BY-SA 3.0"]`. Ohne Nachweis erscheinen sie nicht online.
4. `Aktualisieren.cmd` starten. Fehler nennt das Programm mit Spiel und Zeile.
5. `info.json` und `_info\online` committen, dann erscheint das Spiel auch online.

Wichtige Felder:

- `bezug`: `gratis`, `kauf` oder `unklar` (Lizenz noch nicht geklärt). Nur Gratis-Spiele werden gepackt und angeboten.
- `packen`: `true` baut aus dem Spielordner eine ZIP.
- `installation`: `keine`, `setup` oder `steam`
- `fuer_besitzer`: Installationsdateien für Kaufspiele. Gibt es nur am LAN-Server und erst, wenn der Gast
  bestätigt, dass er das Spiel gekauft hat. Nie auf dem Stick, online oder im Repo. Dateien mit Keys oder
  Cracks im Namen lässt das Programm weg, weitere Ausnahmen stehen in `ohne`.
- `key`: `finden` und `eingeben`, je eine Liste mit Schritten. Echte Keys gehören nie in die `info.json`.
- `online`: `true` stellt ein eigenes `.cmd`-Skript auch auf die Online-Seite und ins Vorab-Paket.
- `status`: `getestet` (Partie mit mehreren PCs), `server` (LAN-Server antwortet), `startet` oder `ungetestet`
- `downloads`, `patches`: `datei` liegt in `_info\dateien\`. Mit `url` lädt das Programm sie selbst,
  mit `quelle` holt es sie aus der Sammlung, zum Beispiel `Setups/Spiel/Patches`. Ordner werden gepackt.
- `braucht`: Ordnernamen aus `Utilities`

Utilities funktionieren genauso, nur im Ordner `Utilities`.

## Was öffentlich ist

Der Server gibt nur die Website, Bilder, `_info\dateien` und `Downloads\*.zip` heraus.
Die `.gitignore` lässt nur Website, Infos, Bilder aus `_info\online` und Quelltext ins Repo.

## Befehle

`lanparty.exe` kennt `start`, `bauen`, `laden`, `stick E:\`, `vorab` und `seite <ordner>`.
