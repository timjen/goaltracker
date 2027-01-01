# Changelog

## Unveröffentlicht

Handarbeit beim Update auf puma, vor dem Merge des Renovate-PRs:

- Ordner `secrets/` mit `tokens.txt` und die Zeile `- ./secrets:/config:ro` in `compose.yml` (auf puma seit 1.1.2027 erledigt). Mit leerer Liste startet die App normal und lehnt jeden Datenzugriff ab.
- Die Datenbank `/var/lib/docker/volumes/goaltracker_data/_data/goaltracker.db` in `backup/databases.txt` eintragen, `goaltracker` in `backup/restore.sh` und `backup/README.md` aufnehmen. Sie läuft im WAL-Modus: nur mit der Backup-Funktion von SQLite sichern, `goaltracker.db-wal` und `-shm` nicht einzeln kopieren.
- Migration 1 legt beim ersten Start die Tabelle `blobs` an. Ein Backup vorher ist nicht nötig, weil noch keine Daten existieren.

Änderungen:

- Verschlüsselter Speicher je Token: `GET`, `PUT` und `DELETE /api/v1/store` mit Revisionen (`ETag`, `If-Match`)
- Token-Liste `tokens.txt` mit Hash, Name und Notiz. Die App liest sie bei Änderung neu ein, auch wenn ein Editor die Datei ersetzt
- `token new "Name" "Notiz"` erzeugt ein Token mit 128 Bit und gibt Link und Zeile für die Liste aus
- Ratenbegrenzung (10 Fehlversuche pro Minute und IP, 60 Änderungen pro Minute und Token), Größengrenze, `Origin`-Prüfung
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
