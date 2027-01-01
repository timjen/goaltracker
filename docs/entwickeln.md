# Von der Idee auf puma

Diese Anleitung ist für Tim. Sie beschreibt, wie eine Änderung am Goaltracker von deinem Rechner bis auf gt.tim.j6n.eu kommt. Auf puma selbst musst du dafür nichts tun: Du setzt ein Tag auf GitHub, den Rest erledigen GitHub und puma.

Der Weg in Kurzform:

1. Auf einem eigenen Branch entwickeln und lokal testen.
2. Einen Pull-Request gegen `main` öffnen, die CI muss grün sein.
3. Den PR mergen.
4. Den CHANGELOG auf die neue Versionsnummer umstellen, ebenfalls per PR.
5. Ein Tag `vX.Y.Z` auf `main` setzen und pushen.
6. GitHub baut das Image, puma spielt es ein.

## Einmal einrichten

Du brauchst Git, Go in der Version aus `go.mod`, Node.js 22 für die Browser-Tests und am besten Docker mit Compose.

```bash
git clone https://github.com/timjen/goaltracker.git
cd goaltracker
npm ci && npx playwright install chromium
```

Auf GitHub gilt für dein Konto: Zwei-Faktor-Anmeldung einschalten. Wer dein Konto übernimmt, kann sonst Code auf puma bringen (T14 im Threat Model).

## 1. Entwickeln

Jede Änderung bekommt einen eigenen Branch. Auf `main` arbeitest du nie direkt.

```bash
git switch main && git pull --ff-only
git switch -c feature/kurzer-name
```

Die App steckt fast vollständig in `web/index.html`, der Server in `cmd/` und `internal/`. Lokal starten:

```bash
cp .env.example .env          # nur beim ersten Mal
docker compose up -d --build --wait
```

Die App läuft dann unter <http://127.0.0.1:8080>. Ohne Docker geht es auch mit Go:

```bash
GOALTRACKER_DB_PATH=$PWD/goaltracker.db GOALTRACKER_TOKENS_FILE=$PWD/secrets.local/tokens.txt go run ./cmd/goaltracker
```

Zum Ausprobieren des Abgleichs öffnest du <http://127.0.0.1:8080/#sync=00000000-0000-4000-8000-000000000000> in zwei Browser-Profilen. Das Test-Token gilt nur lokal.

Vor jedem Commit laufen die Tests:

```bash
gofmt -l .                    # darf nichts ausgeben
go vet ./... && go test ./...
npm run e2e                   # Browser-Tests, etwa zwei Minuten
```

Für eine neue Funktion schreibst du einen Test dazu, für die Oberfläche in `e2e/`. Beispiele stehen in `e2e/board.test.mjs`.

Ändert sich die Oberfläche sichtbar, erneuerst du die Bilder der Hilfe unter „Mehr“ mit `npm run faq-shots`. Das Skript startet eine Testinstallation mit dem Test-Token und einem Beispiel-Bingo und schreibt je Bild eine Fassung fürs Handy und eine für den Desktop nach `web/faq/`. Fragen und Antworten stehen in `FAQ` in `web/index.html`.

Drei Regeln gelten immer:

- Keine Secrets ins Git, auch keine echten Tokens. Ein Secret im Git gilt als bekannt und muss sofort gesperrt werden.
- Neue Felder im gespeicherten Stand erhöhen `STATE_V` in `web/index.html`. Sonst löscht ein Gerät mit der alten Seite die neuen Felder beim Abgleich.
- Neue Abhängigkeiten und Actions mit fester Version, Actions auf den Commit-SHA festgelegt. Nie `latest`.

## 2. Pull-Request

```bash
git add -A && git commit -m "Add something useful"
git push -u origin feature/kurzer-name
```

Auf GitHub öffnest du den Pull-Request gegen `main`. Die CI führt vier Prüfungen aus: `test`, `browser`, `container` und `trivy`. Alle vier müssen grün sein. Ist eine rot, öffnest du sie, liest den Fehler und pushst die Korrektur auf denselben Branch.

Unter „Unveröffentlicht“ im `CHANGELOG.md` trägst du in einer Zeile ein, was sich für Nutzer ändert. Muss Papa auf puma etwas von Hand tun, zum Beispiel eine neue Variable in `.env` eintragen, steht das als erster Satz darunter, und du sagst es ihm vor dem Tag.

Berührt die Änderung eine Vertrauensgrenze, prüft sie vor dem Merge jemand, der den Code nicht geschrieben hat. Vertrauensgrenzen sind:

- Token
- Verschlüsselung
- API
- Prüfung gelesener Daten (`clean()`, Import, Abgleich)
- CSP und Header
- Workflows
- Dockerfile

Bei reinen Änderungen an Aussehen und Texten reicht deine eigene Prüfung.

## 3. Mergen

Ist die CI grün und gibt es keine offenen Punkte, mergst du den PR auf GitHub. Danach lokal:

```bash
git switch main && git pull --ff-only
git branch -d feature/kurzer-name
```

Mehrere PRs können sich sammeln, bevor du eine Version veröffentlichst.

## 4. Versionsnummer wählen

Die Nummer hat drei Teile, `vMAJOR.MINOR.PATCH`:

| Art der Änderung | Beispiel | Neue Nummer |
|---|---|---|
| Fehler behoben, nichts Neues | v0.4.0 → v0.4.1 | PATCH + 1 |
| neue Funktion | v0.4.1 → v0.5.0 | MINOR + 1, PATCH auf 0 |
| Bruch, den Nutzer oder Betreiber merken | v0.5.0 → v1.0.0 | MAJOR + 1 |

Welche Nummern es schon gibt, zeigt `git tag -l`. Minor- und Patch-Versionen spielt puma von selbst ein. Eine neue Major-Version gibt Papa erst frei. Vor `v1.0.0` erhöhen auch größere Brüche nur die mittlere Stelle und kämen damit automatisch. Deshalb sprichst du dich bei Handarbeit auf puma vorher mit Papa ab.

In einem kleinen PR benennst du im CHANGELOG „Unveröffentlicht“ in die neue Nummer mit Datum um, zum Beispiel `## v0.5.0 – 2027-03-14`. Diesen PR mergst du wie jeden anderen.

## 5. Tag setzen

Erst wenn die CI auf `main` grün ist:

```bash
git switch main && git pull --ff-only
git tag -a v0.5.0 -m "v0.5.0"
git push origin v0.5.0
```

Das Tag muss auf einem Commit in `main` liegen, sonst bricht der Release ab. Ein gepushtes Tag verschiebst oder löschst du nie, auch nicht bei einem Fehler. Stattdessen kommt eine neue Patch-Version.

## 6. Release und puma

Das Tag startet auf GitHub den Workflow `release` unter „Actions“. Er prüft das Tag, testet, baut `ghcr.io/timjen/goaltracker:v0.5.0` und erzeugt eine Build-Attestation. Das dauert einige Minuten. Läuft er rot, kommt nichts auf puma. Dann behebst du den Fehler und veröffentlichst die nächste Patch-Version.

puma holt das neue Image und spielt es nur ein, wenn die Attestation aus `release.yml` stammt. Nach dem Einspielen bekommt Papa eine Nachricht. Wann genau puma die Version holt, hängt vom Zeitplan auf puma ab. Frag Papa, wenn eine Version nach einem Tag noch nicht läuft.

Ob die neue Version läuft, siehst du so:

```bash
curl -s https://gt.tim.j6n.eu/api/health
```

Dort muss `"version":"v0.5.0"` stehen. In der App steht die Version unter „Mehr“ ganz unten. Geräte mit der alten Seite laden die neue beim nächsten Öffnen. Hat sich `STATE_V` erhöht, zeigen sie bis dahin „Bitte lade die Seite neu“.

## Wenn etwas schiefgeht

| Was passiert | Was du tust |
|---|---|
| CI im PR rot | Fehler im Log lesen, Korrektur auf denselben Branch pushen. Tests nie abschalten, um grün zu werden |
| `release` rot mit „tag is not on main“ | Das Tag liegt auf einem Commit außerhalb von `main`. Die nächste Nummer auf `main` taggen |
| `release` rot bei den Tests | Fehler beheben, per PR nach `main`, nächste Patch-Version taggen |
| Neue Version läuft, hat aber einen Fehler | Fehler beheben und eine Patch-Version veröffentlichen. Ist es dringend, sag Papa Bescheid: Er kann auf puma die vorige Version zurückholen, solange die neue die Datenbank nicht migriert hat |
| Tag versehentlich gepusht | Stehen lassen. Die nächste Version korrigiert es |

## Hilfe von Claude Code

Du kannst die Entwicklung auch Claude Code machen lassen. Es arbeitet auf einem eigenen Branch, öffnet den PR und behebt CI-Fehler. Mergen und Tags setzen bleiben bei dir. Änderungen an Vertrauensgrenzen prüft dann eine neue Sitzung, bevor du mergst.
