// Package web holds the static files of the app. The server embeds them into the binary.
package web

import "embed"

//go:embed index.html sw.js manifest.webmanifest icon-180.png icon-192.png icon-512.png faq
var Files embed.FS
