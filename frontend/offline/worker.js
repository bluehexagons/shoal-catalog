import "./wasm_exec.js";
import { installFilesystem } from "./filesystem.js";

const scope = new URL("./", self.location.href);
const storageName = "shoal-catalog:" + scope.pathname;
const maxRequestBytes = 256 * 1024 * 1024;
let pending = Promise.resolve();
let failed = false;

function stop(error) {
  if (failed) return;
  failed = true;
  self.postMessage({ error: error.message || String(error) }, []);
  self.close();
}

async function start() {
  const commit = await installFilesystem(storageName);
  const go = new Go();
  go.env = { PUBLIC_URL: scope.href, TMPDIR: "/tmp" };
  const ready = new Promise((resolve, reject) => {
    self.shoalReady = (error, dispatch) => (error ? reject(new Error(error)) : resolve(dispatch));
  });
  const response = await fetch(new URL("catalog.wasm", scope));
  if (!response.ok) throw new Error("The offline catalog engine could not be downloaded.");
  const { instance } = await WebAssembly.instantiate(await response.arrayBuffer(), go.importObject);
  go.run(instance).then(
    () => stop(new Error("The local catalog engine stopped. Reload to reopen it.")),
    stop,
  );
  const dispatch = await ready;
  await commit();

  self.addEventListener("message", ({ data: request }) => {
    pending = pending
      .then(async () => {
        if (failed) return;
        const { id, body } = request;
        if (body.byteLength > maxRequestBytes) {
          self.postMessage(
            {
              id,
              status: 413,
              headers: [["content-type", "application/json"]],
              body: new Blob([
                JSON.stringify({
                  error: "This file exceeds the offline edition's 256 MiB request limit.",
                }),
              ]),
            },
            [],
          );
          return;
        }
        const result = await new Promise((resolve) => {
          let status;
          let headers;
          const chunks = [];
          dispatch(
            { ...request, body: new Uint8Array(body) },
            {
              start(code, fields) {
                status = code;
                headers = fields;
              },
              write(chunk) {
                chunks.push(chunk);
              },
              finish() {
                resolve({ id, status, headers, body: new Blob(chunks) });
              },
            },
          );
        });
        try {
          await commit();
        } catch (error) {
          console.error("Local catalog storage write failed", error);
          throw new Error(
            "Browser storage could not save the change. Reload to reopen the last saved catalog.",
            { cause: error },
          );
        }
        self.postMessage(result, []);
      })
      .catch(stop);
  });
  self.postMessage({ ready: true }, []);
  // Keep exclusive ownership until the worker is terminated.
  await new Promise(() => {});
}

if (!navigator.locks || !globalThis.indexedDB) {
  stop(
    new Error(
      "The offline catalog needs a browser with Web Locks and IndexedDB on HTTPS or localhost.",
    ),
  );
} else {
  navigator.locks
    .request(storageName, { ifAvailable: true }, (lock) => {
      if (!lock)
        throw new Error("This catalog is open in another tab. Close that tab and reload here.");
      return start();
    })
    .catch(stop);
}
