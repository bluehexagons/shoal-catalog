import { createHash } from "node:crypto";
import { readFile, readdir, writeFile } from "node:fs/promises";
import { join } from "node:path";

const directory = process.argv[2];
const assets = (await readdir(directory, { recursive: true, withFileTypes: true }))
  .filter((entry) => entry.isFile() && !entry.name.endsWith(".txt"))
  .map((entry) => join(entry.parentPath, entry.name).slice(directory.length + 1))
  .toSorted();
const worker = await readFile(new URL("./service-worker.js", import.meta.url), "utf8");
const hash = createHash("sha256").update(worker);
for (const asset of assets) {
  hash.update(asset);
  hash.update(await readFile(join(directory, asset)));
}
await writeFile(
  join(directory, "sw.js"),
  `const version = ${JSON.stringify(hash.digest("hex"))};\nconst assets = ${JSON.stringify(assets)};\n${worker}`,
);
