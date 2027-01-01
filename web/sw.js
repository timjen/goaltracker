// Hält die Seite offline bereit. Deine Daten liegen nicht hier, sondern im Speicher des Browsers.
const CACHE = 'goaltracker-__VERSION__';
const FILES = ['./', 'manifest.webmanifest', 'icon-180.png', 'icon-192.png', 'icon-512.png'];
self.addEventListener('install', (e) => e.waitUntil(caches.open(CACHE).then((c) => c.addAll(FILES)).then(() => self.skipWaiting())));
self.addEventListener('activate', (e) => e.waitUntil(caches.keys().then((ks) => Promise.all(ks.filter((k) => k.startsWith('goaltracker-') && k !== CACHE).map((k) => caches.delete(k)))).then(() => self.clients.claim())));
self.addEventListener('fetch', (e) => {
  const r = e.request;
  const u = new URL(r.url);
  // Die API geht immer ans Netz und landet nie im Cache.
  if (r.method !== 'GET' || u.origin !== location.origin || u.pathname.startsWith('/api/')) return;
  if (r.mode === 'navigate') {
    const net = fetch(r).then((res) => { if (res.ok && !res.redirected) { const copy = res.clone(); caches.open(CACHE).then((c) => c.put('./', copy)); } return res; });
    const late = new Promise((ok) => setTimeout(ok, 3000)).then(() => caches.match('./')).then((m) => m || net);
    e.respondWith(Promise.race([net, late]).catch(() => caches.match('./')));
    return;
  }
  // Bilder der Hilfe kommen beim ersten Ansehen in den Cache.
  const keep = (res) => { if (res.ok && u.pathname.startsWith('/faq/')) { const copy = res.clone(); caches.open(CACHE).then((c) => c.put(r, copy)); } return res; };
  e.respondWith(caches.match(r).then((m) => m || fetch(r).then(keep)));
});
