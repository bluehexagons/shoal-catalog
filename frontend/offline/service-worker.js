/* The build prepends the version and asset integrity manifest. */
const scope = new URL(self.registration.scope);
const cachePrefix = "shoal-offline:" + scope.pathname + ":";
const cacheName = cachePrefix + version;
const files = new Map(assets.map(([path, integrity]) => [new URL(path, scope).href, integrity]));
const entry = new URL("index.html", scope);

function assetRequest(url) {
  return new Request(url, { cache: "reload", integrity: files.get(url) });
}

async function fillCache() {
  const cache = await caches.open(cacheName);
  const saved = new Set((await cache.keys()).map(({ url }) => url));
  const missing = [...files.keys()].filter((url) => !saved.has(url));
  if (missing.length) await cache.addAll(missing.map(assetRequest));
}

self.addEventListener("install", (event) => {
  event.waitUntil(fillCache());
});

self.addEventListener("activate", (event) => {
  event.waitUntil(
    (async () => {
      for (const name of await caches.keys()) {
        if (name.startsWith(cachePrefix) && name !== cacheName) await caches.delete(name);
      }
      await self.clients.claim();
    })(),
  );
});

self.addEventListener("message", (event) => {
  const port = event.ports[0];
  if (event.data !== "check-offline-cache" || !port) return;
  event.waitUntil(
    fillCache().then(
      () => port.postMessage(true),
      () => port.postMessage(false),
    ),
  );
});

self.addEventListener("fetch", (event) => {
  const request = event.request;
  if (request.method !== "GET") return;
  const url = new URL(request.url);
  const openingCatalog =
    request.mode === "navigate" &&
    url.origin === scope.origin &&
    (url.pathname === scope.pathname || url.pathname === entry.pathname);
  const asset = openingCatalog ? entry.href : url.href;
  if (!files.has(asset)) return;
  event.respondWith(
    (async () => {
      const cache = await caches.open(cacheName);
      return (await cache.match(asset)) ?? fetch(assetRequest(asset));
    })(),
  );
});
