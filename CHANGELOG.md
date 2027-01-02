# Changelog

## v0.10.0 – 2027-01-02

Keine Handarbeit auf puma nötig. Geräte mit der alten Seite zeigen nach dem Update „Bitte lade die Seite neu“, bis sie die neue Version geladen haben.

- In die Schnellleiste passen jetzt bis zu acht Ziele statt drei. Reicht der Platz nicht, scrollt nur die Liste, das Bingo bleibt stehen. Auf kleinen Handys scrollt wie bisher die ganze Seite
- Behoben: Wer direkt nach dem Schließen eines Ziels das nächste öffnete, sah dessen Fenster manchmal gleich wieder verschwinden
- Stand-Version `v` steigt auf 3, weil Geräte mit der alten Seite die Schnellleiste beim Abgleich auf drei Ziele kürzen würden. Stände und Export-Dateien mit `v: 1` und `v: 2` liest die App weiter

## v0.9.2 – 2027-01-02

Keine Handarbeit auf puma nötig.

- Behoben: Beim Wischen im Rückblick flackerte die Leiste unten weiter. Die hereingleitende Karte machte die Seite kurz breiter als den Bildschirm, Chrome auf Android verschob dabei die Leiste

## v0.9.1 – 2027-01-02

Keine Handarbeit auf puma nötig.

- Die Leiste unten bleibt auf dem Handy stehen. Bisher baute die App sie bei jeder Änderung neu, auf Android flackerte sie dabei

## v0.9.0 – 2027-01-02

Keine Handarbeit auf puma nötig.

- Im Rückblick wechselst du die Karten jetzt auch durch Wischen: nach links zur nächsten, nach rechts zur vorigen. Die letzte Karte schließt weiterhin nur „Fertig“ ab
- Die Karten im Rückblick sind so hoch wie ihr Inhalt und passen ohne Scrollen auf den Bildschirm. Auf hohen Handys zog sich die Karte bisher bis unter die Leiste unten, „Zurück“ und „Weiter“ lagen halb dahinter. Auf kleinen Bildschirmen werden Symbol und Tage kleiner, eine lange Liste einmaliger Ziele scrollt innerhalb der Karte

## v0.8.2 – 2027-01-02

Keine Handarbeit auf puma nötig.

- Behoben: Am Desktop erschien bei „Anderer Tag“ statt des Datumsfelds der Text „[object HTMLLabelElement],[object HTMLInputElement]“. Der Tag ließ sich dort nicht wählen

## v0.8.1 – 2027-01-02

Keine Handarbeit auf puma nötig.

- Behoben: „Ans andere Gerät schicken“ funktionierte auf Android nicht. Chrome lehnt `.json`-Dateien beim Teilen mit `NotAllowedError` ab. Auf Android teilt die App die Datei jetzt als `.txt`, der Import liest sie genauso
- Schlägt das Teilen fehl, erscheint statt einer kurzen Meldung ein Dialog. Er nennt die Meldung des Browsers und speichert die Datei erst auf Wunsch. Die kurze Meldung war auf dem Handy vom Download-Dialog verdeckt und verschwand nach drei Sekunden

## v0.8.0 – 2027-01-02

Keine Handarbeit auf puma nötig.

- Unter „Mehr“ erklärt „Fragen und Antworten“ alle Funktionen der App, mit Bildern fürs Handy und für den Desktop. Die Einrichtung eines neuen Bingos verlinkt die Hilfe ebenfalls
- Lehnt das Handy das Teilen ab, speichert die App die Datei wie bisher, sagt das jetzt aber und nennt den Grund. Vorher sah „Ans andere Gerät schicken“ dann aus wie „Als Datei speichern“

## v0.7.0 – 2027-01-01

Keine Handarbeit auf puma nötig.

- Neue Symbole „Schmuck“ und „Waage“ (Lucide `gem`, `scale`)
- Neue Symbole „Haare“, „Stricken“ und „Familie“, eigene Zeichnungen im Stil von Lucide, weil Lucide dafür nichts Passendes hat

## v0.6.1 – 2027-01-01

Keine Handarbeit auf puma nötig.

- Behoben: Bei 9 Zielen ließ sich nicht auf 3×3 wechseln. Passen die Ziele nur ohne das voreingestellte Freifeld hinein, fällt es jetzt weg

## v0.6.0 – 2027-01-01

Keine Handarbeit auf puma nötig.

- Läuft auf dem Server eine neuere Version als die Seite auf dem Gerät, zeigt die App „Es gibt eine neue Version“ mit dem Knopf „Neu laden“. Sie fragt dafür beim Start, beim Zurückkehren und nach dem Wiederverbinden höchstens alle zehn Minuten `/api/health`

## v0.5.3 – 2027-01-01

Keine Handarbeit auf puma nötig.

- Neue Symbole „Aufräumen“ und „Putzen“ (Lucide `broom-sparkles`, `brush-cleaning`)

## v0.5.2 – 2027-01-01

Keine Handarbeit auf puma nötig.

- Neue Symbole „Kopfhörer“, „Manuskript“ und „Schreibblock“ (Lucide `headphones`, `scroll-text`, `notepad-text`)
- Neues Symbol „Schreibmaschine“, eine eigene Zeichnung im Stil von Lucide, weil Lucide keine Schreibmaschine hat

## v0.5.1 – 2027-01-01

Keine Handarbeit auf puma nötig.

- Neues Symbol „Motorrad“ (Lucide `motorbike`)

## v0.5.0 – 2027-01-01

Keine Handarbeit auf puma nötig.

- Behoben: Änderte ein Gerät Größe oder Freifelder, bevor es den neuesten Stand geholt hatte, löschte der Abgleich auf allen Geräten Ziele, die nicht mehr ins Raster passten. Jetzt gilt ein Raster nur, wenn alle Ziele hineinpassen, und der Abgleich löscht nie ein Ziel wegen der Größe
- „Anderes Bingo auf dem Server“ bietet zusätzlich „Mein Bingo behalten“. Dann ersetzt das Bingo des Geräts das auf dem Server

## v0.4.0 – 2027-01-01

Keine Handarbeit auf puma nötig. Geräte mit der alten Seite zeigen nach dem Update „Bitte lade die Seite neu“, bis sie die neue Version geladen haben.

- Größe 3×3, 4×4 oder 5×5 und frei wählbare Freifelder, einstellbar in der Einrichtung bis zum ersten Eintrag
- „Alle Einträge löschen“ und „Bingo neu anfangen“ unter „Mehr“, beide mit „Rückgängig“ und über den Abgleich auf allen Geräten
- „Als Vorlage teilen“: eine Datei mit Titel, Größe, Freifeldern, Farbpalette und Zielen, ohne Einträge. „Datei importieren“ lädt sie in ein Bingo ohne Einträge
- Stand-Version `v` steigt auf 2 (neue Felder `size`, `free`, `layoutAt`). Stände und Export-Dateien mit `v: 1` liest die App weiter

## v0.3.0 – 2027-01-01

Keine Handarbeit auf puma nötig.

- Abgleich im Browser unter „Mehr“: einrichten per Link (`#sync=`), Eingabe oder QR-Code, automatisch nach Änderungen, beim Start, beim Zurückkehren, wenn das Gerät wieder online ist, und auf Knopfdruck
- Verschlüsselung im Browser mit AES-GCM, der Schlüssel entsteht per HKDF aus dem Token und verlässt das Gerät nie
- Bei 412 lädt die App den Stand neu, führt zusammen und lädt erneut hoch. Nach einem `DELETE` legt sie mit `If-None-Match: *` neu an
- 429 zeigt die App als „später noch einmal“ und fragt vor Ablauf von `Retry-After` nur auf Knopfdruck wieder an. 401 zeigt sie als „Schlüssel nicht angenommen“
- Ein veränderter oder unlesbarer Stand auf dem Server wird verworfen, der lokale bleibt, und die App überschreibt nichts
- „Dieses Gerät trennen“ und „Server-Speicherung beenden“
- Der Dialog beim Verbinden sagt, dass jeder mit dem Schlüssel das Bingo lesen und ändern kann, auch die Person, von der er stammt
- Nach einem Import lädt die App erst hoch, wenn „Rückgängig“ nicht mehr geht. So bleibt Rückgängig auch mit Abgleich wirksam
- Ein Stand von einer neueren Version wird weder übernommen noch überschrieben. Die App bittet dann, die Seite neu zu laden
- Der CSP-Header erlaubt nur noch das eingebettete Skript über seinen Hash
- Browser-Tests mit Playwright in der CI

## v0.2.0 – 2027-01-01

Hinweise für puma: v0.2.0 ist eine Minor-Version und kommt nach Prüfung der Attestation ohne Freigabe automatisch auf puma.

- Der Ordner `secrets/` mit `tokens.txt` ist seit 1.1.2027 eingebunden. Mit leerer Liste startet die App normal und lehnt jeden Datenzugriff ab.
- Migration 1 legt beim ersten Start die Datenbank `/data/goaltracker.db` mit der Tabelle `blobs` an. Ein Backup vorher ist nicht nötig, weil noch keine Daten existieren.
- Direkt nach dem ersten Start die Datenbank ins Backup aufnehmen: `/var/lib/docker/volumes/goaltracker_data/_data/goaltracker.db` in `backup/databases.txt`, `goaltracker` in `backup/restore.sh` und `backup/README.md`. Sie läuft im WAL-Modus, also nur mit der Backup-Funktion von SQLite sichern und `goaltracker.db-wal` und `-shm` nicht einzeln kopieren. Tokens erst verteilen, wenn das Backup läuft.

Änderungen:

- Verschlüsselter Speicher je Token: `GET`, `PUT` und `DELETE /api/v1/store` mit Revisionen (`ETag`, `If-Match`). Nach `DELETE` gilt keine alte Revision mehr
- Token-Liste `tokens.txt` mit Hash, Name und Notiz. Die App liest sie bei Änderung neu ein, auch wenn ein Editor die Datei ersetzt
- `token new "Name" "Notiz"` erzeugt ein Token mit 128 Bit und gibt Link und Zeile für die Liste aus
- Ratenbegrenzung (10 Fehlversuche pro Minute und IP, 60 Änderungen pro Minute und Token), Größengrenze, `Origin`-Prüfung. Ein gültiges Token bekommt nie 429 wegen Fehlversuchen
- Daten eines gesperrten Tokens löscht die App nach 30 Tagen
- Festes Test-Token für den Laptop. Mit `GOALTRACKER_HOST` verweigert die App den Start, solange es in der Liste steht
- Neue optionale Variablen: `GOALTRACKER_DB_PATH`, `GOALTRACKER_TOKENS_FILE`, `GOALTRACKER_MAX_BLOB`, `GOALTRACKER_PURGE_DAYS`

## v0.1.0 – 2027-01-01

Erste Version als Container. Keine Migrationen, keine Pflichtvariablen außer `GOALTRACKER_HOST` auf dem Server, kein Backup nötig: Die App speichert noch nichts auf dem Server. GitHub Pages liefert die App nicht mehr aus.

- Go-Server liefert die App aus, mit `/api/health` und Sicherheits-Headern (HSTS, CSP, `nosniff`, `no-referrer`)
- Dockerfile (distroless, Benutzer 65532, Healthcheck) und Compose-Dateien für Laptop und Traefik
- Die Version steht unter „Mehr“ und im Cache-Namen des Service Workers
- Der Service Worker leitet `/api/` immer ans Netz weiter
- Workflows für CI, Security (Trivy) und Release, Dependabot
