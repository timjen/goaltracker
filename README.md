# Goaltracker

Dein 5x5-Bingo für die Ziele des Jahres. Ziele und Einträge liegen im Browser des Geräts. Konten gibt es nicht. Ein kleiner Server liefert die Seite aus. Eine optionale Server-Speicherung mit Ende-zu-Ende-Verschlüsselung ist in Arbeit.

## Lokal starten

Voraussetzung ist Docker mit Compose.

```bash
cp .env.example .env
docker compose up -d --build --wait
```

Die App läuft dann unter <http://127.0.0.1:8080>. Unter „Mehr“ steht ganz unten die Version, bei einem lokalen Bau `dev`.

Ohne Docker geht es mit Go:

```bash
go run ./cmd/goaltracker
```

## Aufbau

| Pfad | Inhalt |
|---|---|
| `web/` | die App: `index.html`, Service Worker, Manifest, Icons |
| `cmd/goaltracker/` | Server, liefert `web/` aus (`serve`) und prüft sich selbst (`health`) |
| `internal/` | Konfiguration und HTTP-Handler |
| `compose*.yml` | Compose-Dateien, je Betriebsart eine |
| `docs/` | Threat Model, später Betrieb |

Die Compose-Dateien heißen wie auf dem Zielserver puma (`compose.yml` mit `name:` in der ersten Zeile), nicht `docker-compose.yml`. `COMPOSE_FILE` in der `.env` wählt die Betriebsart:

| Einsatz | `COMPOSE_FILE` |
|---|---|
| Laptop | `compose.yml:compose.local.yml` |
| Server hinter Traefik | `compose.yml:compose.traefik.yml` |

Eine Datei für Authelia gibt es nicht. Die App läuft absichtlich ohne Anmeldung, siehe `docs/threat-model.md`.

## Einstellungen

| Variable | Pflicht | Bedeutung |
|---|---|---|
| `GOALTRACKER_HOST` | auf dem Server | öffentlicher Hostname, etwa `gt.tim.j6n.eu`. Leer heißt lokaler Betrieb |
| `GOALTRACKER_PORT` | nein | Port im Container, Vorgabe `8080` |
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

`release.yml` prüft, ob der Tag auf `main` liegt, testet, baut `ghcr.io/timjen/goaltracker:v0.1.0` und erzeugt eine Build-Attestation. Auf puma legt Renovate daraufhin einen Pull-Request an, und der Betreiber gibt die Version frei. Ein hochgeladener Tag wird nie verschoben oder gelöscht.

## Auf den Startbildschirm legen

- **Android (Chrome):** Menü mit den drei Punkten, „Zum Startbildschirm hinzufügen“.
- **iPhone (Safari):** Teilen-Symbol, „Zum Home-Bildschirm“. Trag deine Ziele erst danach ein, denn die App auf dem Home-Bildschirm hat einen eigenen Speicher.

## Zwischen Geräten übertragen

Unter „Mehr“ die Datei schicken oder speichern und auf dem anderen Gerät „Datei importieren“ wählen. Beide Stände werden zusammengeführt, nichts zählt doppelt, bei Unterschieden gilt die neuere Änderung. Die Export-Datei enthält Ziele und Notizen lesbar.

Schrift und Symbole stehen unter freien Lizenzen, siehe `LIZENZEN.txt`.
