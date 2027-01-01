# Betrieb auf puma

Stand: 1. Januar 2027, gilt ab v0.3.0. Alle Befehle laufen als `kai` im Stack-Ordner:

```bash
cd /home/kai/docker/stacks/goaltracker
```

| Was | Wo |
|---|---|
| Compose-Dateien und `.env` | `/home/kai/docker/stacks/goaltracker` |
| Token-Liste | `secrets/tokens.txt`, im Container `/config/tokens.txt`, nur lesend |
| Datenbank | Volume `goaltracker_data`, im Container `/data/goaltracker.db`, auf puma `/var/lib/docker/volumes/goaltracker_data/_data/goaltracker.db` |
| Adresse | <https://gt.tim.j6n.eu> |

Zwischen 21:55 und 23:20 Uhr laufen Backup (22:35) und Komodo (23:00). In dieser Zeit startest du nichts außer der Reihe. Tokens anlegen und sperren geht jederzeit, weil dabei kein Container neu startet.

## Token anlegen

```bash
docker compose exec goaltracker /goaltracker token new "Oma" "iPhone und Laptop"
```

Der Befehl speichert nichts. Er gibt drei Dinge aus:

- das Token, zum Beispiel `1a2b3c4d-…`
- den Link `https://gt.tim.j6n.eu/#sync=<token>`
- die Zeile für die Liste, `<sha256>  Oma  # iPhone und Laptop`

Die Zeile hängst du an `secrets/tokens.txt` an. Den Link schickst du der Person über einen Weg, dem du traust, am besten direkt und nicht in eine Gruppe. Danach löschst du Token und Link aus Terminal-Verlauf und Chat, soweit das geht. Wer das Token kennt, kann das Bingo lesen und ändern, du als Betreiber eingeschlossen. Der Dialog beim Verbinden sagt das den Nutzern.

Name und Notiz sind freier Text, höchstens 60 und 200 Zeichen. Die App liest sie nicht aus und schreibt sie nie ins Log. Sie sind personenbezogene Daten und stehen nur in `tokens.txt`, die im Backup, aber nicht im Git liegt.

Die App liest die Datei spätestens nach zehn Sekunden neu ein. Ob sie die Liste angenommen hat, zeigt das Log:

```bash
docker compose logs --since 1m goaltracker | grep "token file"
```

Erwartet ist `token file loaded tokens=<Anzahl>`. Bei `invalid line, skipped line=<n>` stimmt die Zeile `n` nicht, meist fehlt ein Zeichen des Hashes. Bei `not readable, keeping previous list` kann die App die Datei nicht lesen und arbeitet mit der alten Liste weiter. Dann prüfst du die Rechte mit `ls -ln secrets/`: Gruppe 65532 muss die Datei lesen dürfen.

## Token sperren

Die Zeile aus `secrets/tokens.txt` löschen. Das Token gilt nach dem Neueinlesen nicht mehr, die App antwortet darauf mit 401, nach mehreren Versuchen auch mit 429. Der Nutzer sieht „Der Server nimmt diesen Schlüssel nicht an“ oder „Der Server bittet um eine Pause“. Seine Daten auf den Geräten bleiben.

Den gespeicherten Stand löscht die App nach 30 Tagen (`GOALTRACKER_PURGE_DAYS`). Kommt die Zeile vorher zurück, bleibt der Stand erhalten. Den Aufräumlauf protokolliert die App einmal täglich als `cleanup marked=… restored=… deleted=…`. Ist die Token-Datei nicht lesbar, fällt der Lauf aus (`cleanup skipped`), damit ein Fehler in der Datei keine Daten löscht.

Ein Token, das bekannt geworden ist, sperrst du und gibst der Person ein neues. Auf ihren Geräten wählt sie dafür „Dieses Gerät trennen“ und verbindet sich mit dem neuen Link. Ihr Bingo bleibt auf den Geräten und wandert beim ersten Abgleich unter dem neuen Token auf den Server.

## Updates

Minor- und Patch-Versionen spielt puma nach Prüfung der Attestation automatisch ein, Major-Versionen erst nach deiner Freigabe. Steht im CHANGELOG oben unter der neuen Version Handarbeit, erledigst du sie vor dem Einspielen, spätestens aber so, wie der Eintrag es verlangt.

Prüfung nach einem Update:

```bash
curl -s https://gt.tim.j6n.eu/api/health
curl -s -o /dev/null -w '%{http_code}\n' https://gt.tim.j6n.eu/api/v1/store
docker compose logs --since 10m goaltracker | grep -E "started|token file"
```

Erwartet sind `"version":"vX.Y.Z"` mit der neuen Nummer, dann `401` und im Log `goaltracker started … mode=server schema=<n>` sowie `token file loaded`. Startet der Container nicht, steht der Grund im Log hinter `serve failed` oder `invalid configuration`. Die häufigsten Gründe:

- `the laptop test token is in the token file`: Die Zeile mit dem Test-Token `97006bc1…` gehört nicht in die Liste auf puma.
- `database schema … is newer than this app`: Ein älteres Image läuft auf einer schon migrierten Datenbank. Dann gehört die neuere Version zurück, oder die Datenbank aus dem Backup vor dem Update.
- `invalid configuration … GOALTRACKER_… must …`: Eine Variable in `.env` hat einen ungültigen Wert, die Meldung nennt sie.

Die App migriert die Datenbank beim Start selbst, alle Schritte in einer Transaktion. Schlägt eine Migration fehl, bleibt die Datenbank, wie sie war, und der Container startet nicht.

## Backup und Zurückspielen

Das Backup um 22:35 sichert die Datenbank über `backup/databases.txt` mit der Backup-Funktion von SQLite. Die Datenbank läuft im WAL-Modus. Kopien von `goaltracker.db` allein, ohne die Backup-Funktion, können deshalb unvollständig sein, und `goaltracker.db-wal` und `-shm` kopierst du nie einzeln. `secrets/tokens.txt` liegt im normalen Backup des Stack-Ordners.

Zum Zurückspielen gilt der Ablauf aus `backup/README.md` auf puma. Für goaltracker kommt es auf drei Dinge an:

1. Vorher `docker compose stop goaltracker`, damit die App nicht gleichzeitig schreibt.
2. `goaltracker.db` ersetzen und die alten `goaltracker.db-wal` und `goaltracker.db-shm` löschen. Die Datei muss danach 65532 gehören.
3. `docker compose up -d --wait`, danach die Prüfung wie nach einem Update.

Die Geräte der Nutzer bemerken ein zurückgespieltes Backup nur am Stand: Beim nächsten Abgleich führen sie ihren lokalen Stand mit dem älteren vom Server zusammen und laden das Ergebnis hoch. Verloren geht dabei nichts, was noch auf einem Gerät liegt.

## Meldungen der Nutzer

| Meldung in der App | Bedeutung | Was zu tun ist |
|---|---|---|
| „Der Server nimmt diesen Schlüssel nicht an“ | 401: Token nicht in der Liste | Zeile in `tokens.txt` prüfen, Tippfehler beim Eingeben ausschließen |
| „Der Server bittet um eine Pause“ | 429: zu viele Fehlversuche von dieser Adresse oder zu viele Änderungen | nichts, die App versucht es nach der Pause selbst. Auf puma teilen sich alle IPv6-Clients eine Adresse, die Fehlversuche anderer zählen also mit |
| „Der Server ist gerade nicht erreichbar“ | kein Netz, Container gestoppt oder 5xx | Container und Log prüfen |
| „Der Stand auf dem Server lässt sich mit diesem Schlüssel nicht lesen“ | Entschlüsseln scheitert | die Datenbank kann beschädigt sein. Der Nutzer behält seine Daten. Abhilfe: „Server-Speicherung beenden“ auf einem Gerät, danach lädt das nächste Gerät seinen Stand neu hoch |
| „Bitte lade die Seite neu, dein Goaltracker ist veraltet“ | auf dem Server liegt ein Stand einer neueren Version | Seite neu laden. Hilft das nicht, liefert puma noch die alte Version aus |
| „Anderes Bingo auf dem Server“ | Gerät und Server haben für dasselbe Jahr verschiedene Bingos | der Nutzer entscheidet selbst. Vorher exportieren schadet nicht |
| „Dein Bingo ist zu groß für den Server“ | 413 über `GOALTRACKER_MAX_BLOB` (4 MiB) | im Alltag nicht zu erreichen. Sonst die Grenze in `.env` erhöhen |

## Was du nicht tun musst

- Keine Nutzerkonten, keine Passwörter, keine Anmeldung über Authelia. Die Ausnahme ist seit dem 1. Januar 2027 genehmigt, siehe `docs/threat-model.md`.
- Keine Daten aus der Datenbank lesen oder exportieren: Sie enthält nur Hashes der Tokens und verschlüsselte Blobs.
- Kein Aufräumen von Hand: Den Stand gesperrter Tokens löscht die App selbst.
