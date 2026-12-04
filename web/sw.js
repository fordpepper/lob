// Offline cache for the installed (https) app. lob's own server never registers this.
// Cache-first, forever: after the first visit nothing is fetched again. A new deploy only
// takes effect when this file changes, so bump V whenever anything in FILES changes.
const V = 'lob-4';
const FILES = ['./', 'index.html', 'archivo.woff2', 'lib/qrcode.js', 'lib/fountain.js', 'lib/beam.js', 'lib/qrworker.js', 'lib/zxing-reader.js', 'lib/zxing_reader.wasm', 'manifest.json', 'icon.svg', 'icon-192.png', 'icon-512.png'];
self.addEventListener('install', e => e.waitUntil(
  caches.open(V).then(c => c.addAll(FILES.map(f => new Request(f, { cache: 'reload' })))).then(() => self.skipWaiting())));
self.addEventListener('activate', e => e.waitUntil(
  caches.keys().then(ks => Promise.all(ks.filter(k => k !== V).map(k => caches.delete(k)))).then(() => self.clients.claim())));
self.addEventListener('fetch', e => {
  if (e.request.method !== 'GET') return;
  const nav = e.request.mode === 'navigate';
  e.respondWith(caches.open(V).then(c => c.match(nav ? './' : e.request, { ignoreSearch: true }))
    .then(r => r || fetch(e.request)));
});
