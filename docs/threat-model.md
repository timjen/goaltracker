# Threat Model

Stand: 1. Januar 2027. Das Dokument wächst mit jeder Funktion, die eine Vertrauensgrenze berührt. Diese Fassung deckt Auslieferung, Build, Betrieb und den Speicher auf dem Server ab. Die Verschlüsselung im Browser (T4, T7) folgt mit dem Abgleich in der Oberfläche.

## Werte

- Ziele, Einträge und Notizen der Nutzer. Sie liegen im Browser und, wer ein Token hat, verschlüsselt auf dem Server.
- Die Tokens. Wer eines kennt, kann den Stand lesen, überschreiben und löschen.
- Namen und Notizen in `tokens.txt`: personenbezogene Daten, nur für den Betreiber.
- Die Integrität der ausgelieferten Seite. Wer sie verändert, kann alle Daten im Browser lesen.
- Der Server puma und seine anderen Dienste.

## Datenfluss und Vertrauensgrenzen

```
Browser ──HTTPS──> Traefik (puma) ──HTTP, eigenes Netz──> goaltracker :8080 ──> Volume /data (SQLite)
Betreiber ──Editor──> secrets/tokens.txt ──Ordner, nur lesend──> goaltracker /config
GitHub (timjen/goaltracker) ──Tag──> release.yml ──> ghcr.io ──Prüfung der Attestation──> puma
                                                            Minor und Patch automatisch, Major nach Freigabe durch den Betreiber
```

| Grenze | Wer steht außen |
|---|---|
| G1 Internet → Traefik → App | jeder, ohne Anmeldung |
| G2 GitHub → ghcr.io → puma | wer Tags im Repo setzen kann (Konten `timjen` und Kai) |
| G3 Container → puma | der Code im Image |
| G4 Token-Datei → App | wer `secrets/` auf puma ändern kann (nur `kai`) |

## Entscheidung: kein Authelia

Die App läuft ohne Authelia. Die Nutzer sollen keine Konten bekommen, und Aufrufe mit Bearer-Token scheitern an der Anmeldeseite. Ersatzschutz: Nutzerdaten gibt es nur gegen ein Token mit 128 Bit Zufall (ab der Server-Speicherung), dazu Ratenbegrenzung und Größengrenze. Ohne Token antworten nur die statischen Dateien und `/api/health`, belegt durch T12. Genehmigt vom Betreiber am 1. Januar 2027.

## Tokens und Schlüssel

Ein Token sind 16 Byte aus `crypto/rand` im UUID-Format. Aus ihm leitet der Browser per HKDF-SHA-256 (Salt `goaltracker`) zwei Schlüssel ab: `auth-v1` geht als Bearer an den Server, `enc-v1` verschlüsselt den Stand mit AES-GCM und verlässt das Gerät nie. `tokens.txt` enthält `sha256(auth-v1)`. Ein einfacher SHA-256 genügt, weil das Token 128 Bit Zufall hat. Go und Browser prüfen gegen dieselben Testvektoren (`internal/tokens/testdata/vectors.json`).

## Bedrohungen

| ID | Grenze | Angriff (STRIDE) | Maßnahme | Test |
|---|---|---|---|---|
| T1 | G1 | Token raten (S) | 128 Bit Zufall, 429 nach 10 Fehlversuchen pro Minute und IP. Auf puma teilen sich alle IPv6-Clients eine Adresse (Gateway des Docker-Netzes), die Grenze gilt für sie also gemeinsam. Deshalb prüft die App zuerst das Token: Ein gültiges Token bekommt nie 429, nur falsche Tokens zählen und werden gesperrt | `TestNewToken`, `TestFailureLimit` |
| T2 | G1 | Token landet im Log oder in einer Adresse (I) | kein Log von Token, Bearer, Hash oder Name. Im Browser nur im Fragment (folgt mit der Oberfläche) | `TestNoSecretsInLogsOrDatabase` |
| T3 | G1, G4 | Datenbank, Token-Datei oder Backup werden gelesen (I) | Server speichert nur Chiffrat, die Liste nur Hashes, der Server prüft das Format des Blobs | `TestNoSecretsInLogsOrDatabase`, `TestSizeAndFormat` |
| T5 | G1 | riesige Uploads füllen Platte oder Speicher (D) | 413 über `GOALTRACKER_MAX_BLOB`, ein Blob je Token, 60 Änderungen pro Minute und Token | `TestSizeAndFormat`, `TestWriteLimit` |
| T6 | G1 | CSRF: fremde Seite ändert oder löscht Daten (T) | Bearer im Header statt Cookie, `PUT` und `DELETE` nur mit eigenem `Origin` | `TestOrigin`, `TestLaptopOrigin` |
| T8 | G4 | Tippfehler in `tokens.txt` löscht Daten (D) | Token sofort ungültig, Daten erst nach 30 Tagen gelöscht, Aufräumen entfällt, wenn die Datei nicht lesbar ist | `TestPurgeGrace`, `TestMissingFileKeepsList` |
| T9 | G1 | zwei Geräte überschreiben sich gegenseitig (T) | Revisionen mit `If-Match`, 412 mit aktueller `ETag`, Zusammenführen im Browser. Nach `DELETE` bleibt die Zeile ohne Daten mit erhöhter Revision stehen, eine alte Revision gilt nie wieder | `TestPutRevisions`, `TestConflict`, `TestDeleteKeepsRevision` |
| T10 | G4 | Test-Token vom Laptop gilt auf dem Server (S) | Startabbruch, solange sein Hash in der Liste steht und `GOALTRACKER_HOST` gesetzt ist, zur Laufzeit wird die Zeile übersprungen | `TestServerRefusesTestToken`, `TestParseFile` |
| T11 | G1 | gefälschtes `X-Forwarded-For` umgeht die Ratenbegrenzung (S) | nur der letzte Eintrag zählt, den Traefik anhängt. Die App hat auf dem Server kein `ports:`. Für IPv6-Clients ist dieser Eintrag auf puma das Gateway des Docker-Netzes, siehe T1 | `TestForgedForwardedFor` |
| T13 | G4 | gesperrtes Token gilt weiter, weil ein Editor die Datei ersetzt (E) | Ordner eingebunden, Neuladen bei Änderung von Zeit, Größe oder Inode | `TestReloadAfterReplace`, `TestRevokedByReplace` |
| T18 | G1 | fehlerhafte Migration hinterlässt halbe Tabellen, ältere App startet auf neuerem Schema (T) | alle Migrationen in einer Transaktion, Start bricht bei neuerem Schema ab | `TestFailedMigrationRollsBack`, `TestNewerSchemaRefused` |
| T12 | G1 | Zugriff auf Pfade, die Daten oder Dateien des Servers liefern (I) | feste Liste ausgelieferter Dateien, alles andere 404. Unter `/api/` antwortet ohne Token nur `health`, jede Methode auf `/api/v1/store` verlangt ein gültiges Token | `TestOnlyKnownPathsAnswer`, `TestEveryRouteNeedsToken` |
| T16 | G1 | Seite in fremdem Rahmen, Skripte von fremden Quellen, MIME-Verwechslung (T, E) | CSP mit `frame-ancestors 'none'` und `default-src 'none'`, `nosniff`, HSTS, auf jeder Antwort | `TestSecurityHeadersEverywhere` |
| T17 | G1 | veraltete Seite aus dem Cache nach einem Sicherheitsupdate (T) | Cache-Name des Service Workers enthält die Version, Dateien mit `no-cache` und ETag | `TestServiceWorkerCacheChangesWithVersion`, `TestETag` |
| T14 | G2 | übernommenes GitHub-Konto bringt Code auf puma (S, T, E) | Actions auf Commit-SHA festgelegt, Tag muss SemVer sein und auf `main` liegen, puma spielt nur Images mit gültiger Build-Attestation aus `release.yml` ein. Minor und Patch laufen danach automatisch, Major-Versionen gibt der Betreiber frei. Offen: Tag-Ruleset und 2FA für beide Konten | Prüfschritt in `release.yml`, Attestation-Prüfung auf puma |
| T15 | G3 | bösartiges oder verwundbares Image auf puma (E, I) | Benutzer 65532, `read_only`, `cap_drop: ALL`, `no-new-privileges`, `mem_limit`, eigenes Netz nur zu Traefik, kein Docker-Socket, Trivy bei jedem PR und täglich | CI prüft Benutzer und `read_only`, `security.yml` |

## Restrisiken

Die Annahme durch den Betreiber steht noch aus.

- Ein bösartiges Image erreicht Traefik über das gemeinsame Netz.
- Die Attestation belegt die Herkunft eines Images, nicht, dass der Code harmlos ist.
- Über die gemeinsame IPv6-Adresse auf puma kann ein Angreifer mit falschen Tokens die Fehlversuche aller IPv6-Clients aufbrauchen. Vertippt sich dann jemand, bekommt er eine Minute lang 429. Gültige Tokens sind nicht betroffen.
- Minor- und Patch-Versionen kommen ohne Freigabe auf puma. Ein übernommenes GitHub-Konto kann deshalb Code auf puma bringen, sofern es über `release.yml` baut (T14, T15).
- Wer ein Token kennt, kann den Stand dieses Tokens löschen. Geräte mit lokalem Stand laden ihn beim nächsten Abgleich wieder hoch.
- Der Server kann einen älteren, gültig verschlüsselten Stand zurückgeben. Dabei gehen keine Daten verloren, weil der Browser zusammenführt.
- Ein verlorenes Token heißt ein verlorener Server-Stand. Die Geräte und Export-Dateien bleiben.
- IP-Adressen stehen im Access-Log von Traefik.
- Auf puma gibt es bisher kein Backup-Ziel außerhalb des Servers.
