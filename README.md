# Goaltracker

Dein 5x5-Bingo für die Ziele des Jahres. Ziele und Einträge liegen im Browser des Geräts. Konten gibt es nicht. Ein kleiner Server liefert die Seite aus und speichert auf Wunsch einen verschlüsselten Stand je Token. Die Oberfläche für den Abgleich ist in Arbeit.

## Lokal starten

Voraussetzung ist Docker mit Compose.

```bash
cp .env.example .env
docker compose up -d --build --wait
```

Die App läuft dann unter <http://127.0.0.1:8080>. Unter „Mehr“ steht ganz unten die Version, bei einem lokalen Bau `dev`.

Lokal gilt ein festes Test-Token aus `secrets.local/tokens.txt`: `00000000-0000-4000-8000-000000000000`. Auf einem Server mit gesetztem `GOALTRACKER_HOST` verweigert die App den Start, solange dieses Token in der Liste steht.

Ohne Docker geht es mit Go:

```bash
GOALTRACKER_DB_PATH=$PWD/goaltracker.db GOALTRACKER_TOKENS_FILE=$PWD/secrets.local/tokens.txt go run ./cmd/goaltracker
```

## Tokens

Ein Token besteht aus 128 Bit Zufall und sieht aus wie eine UUID. Es bleibt auf den Geräten der Person. Der Server kennt nur einen Hash davon, aus dem sich weder die Daten entschlüsseln noch eine Anmeldung ableiten lässt.

```bash
docker compose run --rm --no-deps goaltracker token new "Oma" "iPhone und Laptop"
```

Der Befehl gibt das Token, den Link zum Einrichten und eine Zeile für `tokens.txt` aus:

```
<sha256>  Oma  # iPhone und Laptop
```

Name (bis 60 Zeichen) und Notiz (bis 200 Zeichen) sind freier Text für den Betreiber. Die App liest sie nicht aus und schreibt sie nie ins Log. Die App liest `tokens.txt` bei jeder Änderung neu ein, spätestens nach zehn Sekunden. Zum Sperren löschst du die Zeile: Das Token gilt sofort nicht mehr, die gespeicherten Daten löscht die App nach `GOALTRACKER_PURGE_DAYS` Tagen. Kommt die Zeile vorher zurück, bleiben die Daten erhalten.

## Aufbau

| Pfad | Inhalt |
|---|---|
| `web/` | die App: `index.html`, Service Worker, Manifest, Icons |
| `cmd/goaltracker/` | Server (`serve`), Selbsttest (`health`), Tokens anlegen (`token new`) |
| `internal/` | Konfiguration, HTTP-Handler, Tokens, SQLite-Speicher, API |
| `secrets.local/` | Token-Liste mit dem Test-Token für den Laptop |
| `compose*.yml` | Compose-Dateien, je Betriebsart eine |
| `docs/` | Threat Model, später Betrieb |

Die Compose-Dateien heißen wie auf dem Zielserver puma (`compose.yml` mit `name:` in der ersten Zeile), nicht `docker-compose.yml`. `COMPOSE_FILE` in der `.env` wählt die Betriebsart:

| Einsatz | `COMPOSE_FILE` |
|---|---|
| Laptop | `compose.yml:compose.local.yml` |
| Server hinter Traefik | `compose.yml:compose.traefik.yml` |

## API

| Methode und Pfad | Verhalten |
|---|---|
| `GET /api/health` | 200 mit Status und Version |
| `GET /api/v1/store` | verschlüsselter Stand mit `ETag`, 404 ohne Stand |
| `PUT /api/v1/store` | braucht `If-Match: "<rev>"` oder `If-None-Match: *`, 412 bei veralteter Revision, 413 über der Größengrenze |
| `DELETE /api/v1/store` | löscht den Stand, 204 |

Alle Pfade unter `/api/v1/` verlangen `Authorization: Bearer <Schlüssel>`, sonst 401. Nach zehn Fehlversuchen pro Minute und IP folgt 429. `PUT` und `DELETE` verlangen den eigenen `Origin`.

Eine Datei für Authelia gibt es nicht. Die App läuft absichtlich ohne Anmeldung, siehe `docs/threat-model.md`.

## Einstellungen

| Variable | Pflicht | Bedeutung |
|---|---|---|
| `GOALTRACKER_HOST` | auf dem Server | öffentlicher Hostname, etwa `gt.tim.j6n.eu`. Leer heißt lokaler Betrieb |
| `GOALTRACKER_PORT` | nein | Port im Container, Vorgabe `8080` |
| `GOALTRACKER_DB_PATH` | nein | SQLite-Datei, Vorgabe `/data/goaltracker.db` |
| `GOALTRACKER_TOKENS_FILE` | nein | Token-Liste, Vorgabe `/config/tokens.txt`. Eingebunden wird der Ordner, nicht die Datei |
| `GOALTRACKER_MAX_BLOB` | nein | größter Upload in Byte, Vorgabe `4194304` |
| `GOALTRACKER_PURGE_DAYS` | nein | Tage bis zum Löschen der Daten eines gesperrten Tokens, Vorgabe `30` |
| `GOALTRACKER_HOST_PORT` | nein | Port auf dem Laptop, Vorgabe `8080` |
| `TRAEFIK_NETWORK`, `TRAEFIK_CERTRESOLVER` | auf dem Server | Netz und Zertifikats-Resolver von Traefik |

`GOALTRACKER_VERSION` setzt der Build aus dem Git-Tag. Sie gehört nicht in die `.env`.

## Entwickeln

```bash
go vet ./... && go test ./...
```

Die CI führt dazu einen Probebau, `docker compose config -q` für beide Betriebsarten und einen Start wie auf einem frischen Laptop aus. Der Security-Workflow prüft Code, Abhängigkeiten, Secrets, Dockerfile und Image mit Trivy.

## Release

Die Nummern folgen [Semantic Versioning](https://semver.org/lang/de/), die erste Version ist `v0.1.0`. `CHANGELOG.md` ergänzen und per Pull-Request nach `main` bringen. Ist die CI auf `main` grün:

```bash
git switch main && git pull --ff-only
git tag -a v0.1.0 -m "v0.1.0"
git push origin v0.1.0
```

`release.yml` prüft, ob der Tag auf `main` liegt, testet, baut `ghcr.io/timjen/goaltracker:v0.1.0` und erzeugt eine Build-Attestation. Minor- und Patch-Versionen spielt puma nach Prüfung der Attestation automatisch ein, Major-Versionen gibt der Betreiber frei. Vor `v1.0.0` erhöhen auch Änderungen mit Handarbeit nur die mittlere Stelle und kämen damit automatisch. Solche Handarbeit steht deshalb ganz oben im CHANGELOG, und der Betreiber erfährt vor dem Tag davon. Ein hochgeladener Tag wird nie verschoben oder gelöscht.

## Auf den Startbildschirm legen

- **Android (Chrome):** Menü mit den drei Punkten, „Zum Startbildschirm hinzufügen“.
- **iPhone (Safari):** Teilen-Symbol, „Zum Home-Bildschirm“. Trag deine Ziele erst danach ein, denn die App auf dem Home-Bildschirm hat einen eigenen Speicher.

## Zwischen Geräten übertragen

Unter „Mehr“ die Datei schicken oder speichern und auf dem anderen Gerät „Datei importieren“ wählen. Beide Stände werden zusammengeführt, nichts zählt doppelt, bei Unterschieden gilt die neuere Änderung. Die Export-Datei enthält Ziele und Notizen lesbar.

Schrift und Symbole stehen unter freien Lizenzen, siehe `LIZENZEN.txt`.
