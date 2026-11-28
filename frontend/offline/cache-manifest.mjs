import { createHash } from "node:crypto";
import { readFile, readdir, writeFile } from "node:fs/promises";
import { join } from "node:path";

const directory = process.argv[2];
const paths = (await readdir(directory, { recursive: true, withFileTypes: true }))
  .filter((entry) => entry.isFile() && !entry.name.endsWith(".txt"))
  .map((entry) => join(entry.parentPath, entry.name).slice(directory.length + 1))
  .toSorted();
const assets = [];
for (const path of paths) {
  const digest = createHash("sha256")
    .update(await readFile(join(directory, path)))
    .digest("base64");
  assets.push([path, "sha256-" + digest]);
}
const worker = await readFile(new URL("./service-worker.js", import.meta.url), "utf8");
const manifest = JSON.stringify(assets);
const version = createHash("sha256").update(worker).update(manifest).digest("hex");
await writeFile(
  join(directory, "sw.js"),
  `const version = ${JSON.stringify(version)};\nconst assets = ${manifest};\n${worker}`,
);
