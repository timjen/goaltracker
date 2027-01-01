# Changelog

## Unveröffentlicht

Hinweis für das Update: GitHub Pages liefert die App nicht mehr aus. Die App läuft jetzt als Container.

- Go-Server liefert die App aus, mit `/api/health` und Sicherheits-Headern (HSTS, CSP, `nosniff`, `no-referrer`)
- Dockerfile (distroless, Benutzer 65532, Healthcheck) und Compose-Dateien für Laptop und Traefik
- Die Version steht unter „Mehr“ und im Cache-Namen des Service Workers
- Der Service Worker leitet `/api/` immer ans Netz weiter
- Workflows für CI, Security (Trivy) und Release, Dependabot
