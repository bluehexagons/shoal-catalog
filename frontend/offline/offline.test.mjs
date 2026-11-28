import assert from "node:assert/strict";
import { readFile } from "node:fs/promises";
import { createServer } from "node:http";
import { extname } from "node:path";
import { test } from "node:test";
import { chromium } from "playwright";

const directory = new URL("../../bin/pages/", import.meta.url);
const mount = "/shoal-catalog/";
const mime = {
  ".html": "text/html",
  ".js": "text/javascript",
  ".css": "text/css",
  ".svg": "image/svg+xml",
  ".txt": "text/plain",
  ".wasm": "application/wasm",
};

async function serveBuild(t, transform = (_path, bytes) => bytes) {
  const requests = [];
  const server = createServer(async (request, response) => {
    requests.push(request.url);
    const url = new URL(request.url, "http://localhost");
    const path = url.pathname.slice(mount.length) || "index.html";
    if (!url.pathname.startsWith(mount) || !/^[\w.-]+(?:\/[\w.-]+)*$/.test(path)) {
      response.writeHead(404).end();
      return;
    }
    try {
      const bytes = await readFile(new URL(path, directory));
      response.setHeader("Content-Type", mime[extname(path)] ?? "application/octet-stream");
      response.end(transform(path, bytes));
    } catch {
      response.writeHead(404).end();
    }
  });
  await new Promise((resolve, reject) => {
    server.on("error", reject);
    server.listen(0, "127.0.0.1", resolve);
  });
  t.after(() => {
    if (server.listening) return new Promise((resolve) => server.close(resolve));
  });
  return { url: "http://127.0.0.1:" + server.address().port + mount, server, requests };
}

async function openBrowser(t) {
  const browser = await chromium.launch({ channel: process.env.SHOAL_BROWSER_CHANNEL });
  t.after(() => browser.close());
  const context = await browser.newContext();
  const page = await context.newPage();
  page.setDefaultTimeout(15_000);
  return { context, page };
}

test("the Pages build supports offline reload, edits, search, photos and archives", async (t) => {
  const { url, server, requests } = await serveBuild(t);
  const { context, page } = await openBrowser(t);
  const external = [];
  context.on("request", (request) => {
    if (/^https?:/.test(request.url()) && !request.url().startsWith(url))
      external.push(request.url());
  });

  await page.goto(url);
  await page.getByRole("heading", { name: "Set up your catalog" }).waitFor();
  await page.getByText("Ready to reopen offline.").waitFor();
  assert.equal(await page.getByLabel("Setup token").count(), 0);
  const password = page.getByLabel("Password", { exact: true });
  assert.equal(await password.getAttribute("minlength"), "8");
  await page.getByLabel("Username").fill("offline-test");
  await password.fill("tidepool");
  await page.getByRole("button", { name: "Create account" }).click();
  await page.getByRole("navigation", { name: "Main navigation" }).waitFor();

  // Simulate a missing cached resource without disrupting catalog startup.
  const favicon = new URL("favicon.svg", url).href;
  const cacheName = await page.evaluate(async (asset) => {
    const name = (await caches.keys()).find((key) => key.startsWith("shoal-offline:"));
    const cache = await caches.open(name);
    if (!(await cache.delete(asset))) throw new Error("The fixture asset was not cached.");
    return name;
  }, favicon);
  await page.reload();
  await page.getByRole("button", { name: "Account & preferences" }).click();
  await page.getByText("Ready to reopen offline.").waitFor();
  assert.equal(
    await page.evaluate(
      async ({ name, asset }) => {
        const cache = await caches.open(name);
        return Boolean(await cache.match(asset));
      },
      { name: cacheName, asset: favicon },
    ),
    true,
  );

  await new Promise((resolve) => server.close(resolve));
  await context.setOffline(true);
  await page.reload();
  await page.getByRole("button", { name: "Account & preferences" }).click();
  await page.getByLabel("Current password").fill("tidepool");
  await page.getByLabel("New password (optional)").fill("seagrass");
  await page.getByRole("button", { name: "Save account" }).click();
  await page.getByText("Account updated.").waitFor();
  await page.getByRole("button", { name: "Sign out" }).click();
  await page.getByRole("heading", { name: "Sign in" }).waitFor();
  await page.getByLabel("Username").fill("offline-test");
  await password.fill("seagrass");
  await page.getByRole("button", { name: "Sign in" }).click();
  await page.getByRole("button", { name: "New collection" }).click();
  await page.getByLabel("Name", { exact: true }).fill("Browser test collection");
  await page.getByRole("button", { name: "Create collection" }).click();
  await page
    .getByRole("button", { name: /Browser test collection/ })
    .first()
    .click();
  await page.getByRole("button", { name: "Add item", exact: true }).click();
  const editor = page.getByRole("dialog", { name: "Add item" });
  await editor.getByLabel("Title", { exact: true }).fill("Café browser card");
  await editor.getByRole("button", { name: "Add item", exact: true }).click();
  const item = page.getByRole("dialog", { name: "Café browser card" });
  await item.waitFor();

  const png = await page.evaluate(() => {
    const canvas = document.createElement("canvas");
    canvas.width = canvas.height = 8;
    const drawing = canvas.getContext("2d");
    drawing.fillStyle = "#148f88";
    drawing.fillRect(0, 0, 8, 8);
    return canvas.toDataURL("image/png").split(",")[1];
  });
  await item.getByLabel("Add photos (JPEG / PNG)").setInputFiles({
    name: "fixture.png",
    mimeType: "image/png",
    buffer: Buffer.from(png, "base64"),
  });
  await item.getByRole("button", { name: "Upload 1 photos" }).click();
  await page.waitForFunction(() =>
    [...document.images].some(
      (image) =>
        image.alt === "Café browser card" &&
        image.naturalWidth === 8 &&
        image.src.startsWith("blob:"),
    ),
  );

  const duplicate = await context.newPage();
  await duplicate.goto(url);
  await duplicate.getByText(/This catalog is open in another tab/).waitFor();
  await duplicate.close();

  await page.reload();
  await page.getByRole("button", { name: "Inventory & listings" }).click();
  await page.getByLabel("Search mode").selectOption("fulltext");
  await page.getByPlaceholder("Title, SKU, or detail").fill("cafe");
  const match = page.getByText("Café browser card", { exact: true });
  await match.waitFor();
  await match.click();
  await page.waitForFunction(() =>
    [...document.images].some(
      (image) => image.alt === "Café browser card" && image.naturalWidth === 8,
    ),
  );
  await item.getByRole("button", { name: "Close", exact: true }).click();

  await page.getByRole("button", { name: "Account & preferences" }).click();
  const downloadEvent = page.waitForEvent("download");
  await page.getByRole("button", { name: "Download archive" }).click();
  const download = await downloadEvent;
  assert.equal(download.suggestedFilename(), "shoal-archive.zip");
  const archive = await readFile(await download.path());
  assert.equal(archive.subarray(0, 4).toString("hex"), "504b0304");
  await page.getByLabel("Import archive (.zip)").setInputFiles({
    name: "shoal-archive.zip",
    mimeType: "application/zip",
    buffer: archive,
  });
  page.once("dialog", (dialog) => void dialog.accept());
  await page.getByRole("button", { name: "Import archive", exact: true }).click();
  await page.getByText(/Imported 1 collections, 1 items, 1 photos/).waitFor();
  await page.reload();
  await page
    .getByRole("button", { name: /Browser test collection/ })
    .nth(1)
    .waitFor();
  assert.deepEqual(external, [], "the browser requested a URL outside the Pages mount");
  assert.equal(
    requests.some((path) => path.includes("/api/")),
    false,
  );
});

test("a partially deployed Pages build cannot activate an inconsistent cache", async (t) => {
  let stale = true;
  const { url } = await serveBuild(t, (path, bytes) =>
    stale && path === "tide-lines.svg" ? Buffer.concat([bytes, Buffer.from("\n")]) : bytes,
  );
  const { page } = await openBrowser(t);

  await page.goto(url);
  await page.getByRole("heading", { name: "Set up your catalog" }).waitFor();
  await page.getByText("Offline caching failed. Reload while online to try again.").waitFor();
  assert.equal(await page.evaluate(() => navigator.serviceWorker.controller), null);

  stale = false;
  await page.reload();
  await page.getByText("Ready to reopen offline.").waitFor();
});

test("a synchronous storage failure rolls back the whole catalog write", async (t) => {
  const { url } = await serveBuild(t);
  const { page } = await openBrowser(t);
  await page.goto(new URL("licenses/shoal-catalog.txt", url).href);
  const result = await page.evaluate(async (moduleURL) => {
    const { installFilesystem } = await import(moduleURL);
    const fs = (globalThis.fs = { writeSync() {} });
    globalThis.process = {};
    globalThis.path = {};
    const name = "shoal-storage-test";
    const commit = await installFilesystem(name);
    const call = (method, ...args) =>
      new Promise((resolve, reject) =>
        fs[method](...args, (error, value) => (error ? reject(error) : resolve(value))),
      );
    async function write(path, text) {
      const { O_WRONLY, O_CREAT, O_TRUNC } = fs.constants;
      const fd = await call("open", path, O_WRONLY | O_CREAT | O_TRUNC);
      const data = new TextEncoder().encode(text);
      await call("write", fd, data, 0, data.length, null);
      await call("close", fd);
    }
    const catalog = "/data/cardhoard.sqlite3";
    const photo = "/data/objects/test.png";
    await write(catalog, "saved catalog");
    await commit();
    await write(catalog, "unsaved catalog");
    await write(photo, "new photo");

    const originalPut = IDBObjectStore.prototype.put;
    IDBObjectStore.prototype.put = function (value, key) {
      if (key === photo) throw new Error("Injected storage failure");
      return originalPut.call(this, value, key);
    };
    let failure;
    try {
      await commit();
    } catch (error) {
      failure = error.message;
    } finally {
      IDBObjectStore.prototype.put = originalPut;
    }

    const database = await new Promise((resolve, reject) => {
      const request = indexedDB.open(name);
      request.addEventListener("success", () => resolve(request.result), { once: true });
      request.addEventListener("error", () => reject(request.error), { once: true });
    });
    const store = database.transaction("files").objectStore("files");
    const read = (method, ...args) =>
      new Promise((resolve, reject) => {
        const request = store[method](...args);
        request.addEventListener("success", () => resolve(request.result), { once: true });
        request.addEventListener("error", () => reject(request.error), { once: true });
      });
    const [data, keys] = await Promise.all([read("get", catalog), read("getAllKeys")]);
    database.close();
    return { failure, keys, saved: await data.text() };
  }, new URL("filesystem.js", url).href);
  assert.deepEqual(result, {
    failure: "Injected storage failure",
    keys: ["/data/cardhoard.sqlite3"],
    saved: "saved catalog",
  });
});
