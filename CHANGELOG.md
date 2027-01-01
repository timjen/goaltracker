# Changelog

## v0.1.0 – 2027-01-01

Erste Version als Container. Keine Migrationen, keine Pflichtvariablen außer `GOALTRACKER_HOST` auf dem Server, kein Backup nötig: Die App speichert noch nichts auf dem Server. GitHub Pages liefert die App nicht mehr aus.

- Go-Server liefert die App aus, mit `/api/health` und Sicherheits-Headern (HSTS, CSP, `nosniff`, `no-referrer`)
- Dockerfile (distroless, Benutzer 65532, Healthcheck) und Compose-Dateien für Laptop und Traefik
- Die Version steht unter „Mehr“ und im Cache-Namen des Service Workers
- Der Service Worker leitet `/api/` immer ans Netz weiter
- Workflows für CI, Security (Trivy) und Release, Dependabot
