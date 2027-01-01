# Threat Model

Stand: 1. Januar 2027. Das Dokument wächst mit jeder Funktion, die eine Vertrauensgrenze berührt. Diese Fassung deckt Auslieferung, Build und Betrieb ab. Die Server-Speicherung (Tokens, API, Verschlüsselung) folgt mit ihren Bedrohungen in den nächsten Schritten.

## Werte

- Ziele, Einträge und Notizen der Nutzer. Sie liegen im Browser, später verschlüsselt auf dem Server.
- Die Integrität der ausgelieferten Seite. Wer sie verändert, kann alle Daten im Browser lesen.
- Der Server puma und seine anderen Dienste.

## Datenfluss und Vertrauensgrenzen

```
Browser ──HTTPS──> Traefik (puma) ──HTTP, eigenes Netz──> goaltracker :8080 ──> Volume /data
GitHub (timjen/goaltracker) ──Tag──> release.yml ──> ghcr.io ──Renovate-PR, Freigabe durch Betreiber──> puma
```

| Grenze | Wer steht außen |
|---|---|
| G1 Internet → Traefik → App | jeder, ohne Anmeldung |
| G2 GitHub → ghcr.io → puma | wer Tags im Repo setzen kann (Konten `timjen` und Kai) |
| G3 Container → puma | der Code im Image |

## Entscheidung: kein Authelia

Die App läuft ohne Authelia. Die Nutzer sollen keine Konten bekommen, und Aufrufe mit Bearer-Token scheitern an der Anmeldeseite. Ersatzschutz: Nutzerdaten gibt es nur gegen ein Token mit 128 Bit Zufall (ab der Server-Speicherung), dazu Ratenbegrenzung und Größengrenze. Ohne Token antworten nur die statischen Dateien und `/api/health`, belegt durch T12. Genehmigt vom Betreiber am 1. Januar 2027.

## Bedrohungen

| ID | Grenze | Angriff (STRIDE) | Maßnahme | Test |
|---|---|---|---|---|
| T12 | G1 | Zugriff auf Pfade, die Daten oder Dateien des Servers liefern (I) | feste Liste ausgelieferter Dateien, alles andere 404, unter `/api/` nur `health` | `TestOnlyKnownPathsAnswer` |
| T16 | G1 | Seite in fremdem Rahmen, Skripte von fremden Quellen, MIME-Verwechslung (T, E) | CSP mit `frame-ancestors 'none'` und `default-src 'none'`, `nosniff`, HSTS, auf jeder Antwort | `TestSecurityHeadersEverywhere` |
| T17 | G1 | veraltete Seite aus dem Cache nach einem Sicherheitsupdate (T) | Cache-Name des Service Workers enthält die Version, Dateien mit `no-cache` und ETag | `TestServiceWorkerCacheChangesWithVersion`, `TestETag` |
| T14 | G2 | übernommenes GitHub-Konto bringt Code auf puma (S, T, E) | Actions auf Commit-SHA festgelegt, Tag muss SemVer sein und auf `main` liegen, Build-Attestation, kein Automerge: der Betreiber gibt jede Version frei. Offen: Tag-Ruleset und 2FA für beide Konten | Prüfschritt in `release.yml` |
| T15 | G3 | bösartiges oder verwundbares Image auf puma (E, I) | Benutzer 65532, `read_only`, `cap_drop: ALL`, `no-new-privileges`, `mem_limit`, eigenes Netz nur zu Traefik, kein Docker-Socket, Trivy bei jedem PR und täglich | CI prüft Benutzer und `read_only`, `security.yml` |

## Restrisiken

Die Annahme durch den Betreiber steht noch aus.

- Ein bösartiges Image erreicht Traefik über das gemeinsame Netz.
- Die Attestation belegt die Herkunft eines Images, nicht, dass der Code harmlos ist.
