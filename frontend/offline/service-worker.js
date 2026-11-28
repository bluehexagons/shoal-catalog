/* The build prepends the version and asset list. */
const scope = new URL(self.registration.scope);
const cachePrefix = "shoal-offline:" + scope.pathname + ":";
const cacheName = cachePrefix + version;
const files = new Set(assets.map((path) => new URL(path, scope).href));
const entry = new URL("index.html", scope).href;

self.addEventListener("install", (event) => {
  event.waitUntil(
    caches
      .open(cacheName)
      .then((cache) =>
        cache.addAll([...files].map((url) => new Request(url, { cache: "reload" }))),
      ),
  );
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

self.addEventListener("fetch", (event) => {
  const request = event.request;
  if (request.method !== "GET") return;
  const url = new URL(request.url);
  const openingCatalog =
    request.mode === "navigate" &&
    url.origin === scope.origin &&
    (url.pathname === scope.pathname || url.pathname === new URL(entry).pathname);
  const asset = openingCatalog ? entry : url.href;
  if (!files.has(asset)) return;
  event.respondWith(
    (async () => {
      const cache = await caches.open(cacheName);
      return (await cache.match(asset)) ?? fetch(request);
    })(),
  );
});
