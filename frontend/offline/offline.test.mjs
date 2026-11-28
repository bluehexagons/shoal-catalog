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
  ".wasm": "application/wasm",
};

test("the Pages build supports offline reload, edits, search, photos and archives", async (t) => {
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
      response.end(bytes);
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
  const origin = "http://127.0.0.1:" + server.address().port;
  const url = origin + mount;
  const browser = await chromium.launch({ channel: process.env.SHOAL_BROWSER_CHANNEL });
  t.after(() => browser.close());
  const context = await browser.newContext();
  const page = await context.newPage();
  page.setDefaultTimeout(15_000);
  const external = [];
  context.on("request", (request) => {
    if (/^https?:/.test(request.url()) && !request.url().startsWith(url))
      external.push(request.url());
  });

  await page.goto(url);
  await page.getByRole("heading", { name: "Set up your catalog" }).waitFor();
  await page.getByText("Ready to reopen offline.").waitFor();
  assert.equal(await page.getByLabel("Setup token").count(), 0);
  await page.getByLabel("Username").fill("offline-test");
  await page.getByLabel("Password", { exact: true }).fill("offline-test-password");
  await page.getByRole("button", { name: "Create account" }).click();
  await page.getByRole("navigation", { name: "Main navigation" }).waitFor();

  await new Promise((resolve) => server.close(resolve));
  await context.setOffline(true);
  await page.reload();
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
