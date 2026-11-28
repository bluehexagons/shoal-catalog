type WorkerResult =
  | { ready: true }
  | { error: string }
  | { id: number; status: number; headers: [string, string][]; body: Blob };

type Call = { resolve: (result: Response) => void; reject: (error: Error) => void };

const maxRequestBytes = 256 * 1024 * 1024;
export const offlineEdition = import.meta.env.MODE === "offline";
const scope = new URL(import.meta.env.BASE_URL, document.baseURI);
const sessionKey = "shoal-session:" + scope.pathname;
let cookie = "";
if (offlineEdition) {
  try {
    cookie = sessionStorage.getItem(sessionKey) ?? "";
  } catch {
    // The worker can still keep a session for the lifetime of the page.
  }
}

function setCookie(value: string) {
  cookie = value;
  try {
    if (value) sessionStorage.setItem(sessionKey, value);
    else sessionStorage.removeItem(sessionKey);
  } catch {
    // Leave the in-memory session active.
  }
}

let workerReady: Promise<Worker>;
let failure: Error | undefined;
let nextID = 0;
const pending = new Map<number, Call>();

function startWorker() {
  return new Promise<Worker>((resolve, reject) => {
    const worker = new Worker(new URL("worker.js", scope), { type: "module" });
    function fail(error: Error) {
      failure = error;
      worker.terminate();
      reject(error);
      for (const call of pending.values()) call.reject(error);
      pending.clear();
    }
    worker.addEventListener("error", () =>
      fail(new Error("The local catalog engine failed. Reload to reopen it.")),
    );
    worker.addEventListener("messageerror", () =>
      fail(new Error("The local catalog response could not be read. Reload to reopen it.")),
    );
    worker.addEventListener("message", ({ data }: MessageEvent<WorkerResult>) => {
      if ("error" in data) {
        fail(new Error(data.error));
      } else if ("ready" in data) {
        resolve(worker);
      } else {
        const call = pending.get(data.id);
        pending.delete(data.id);
        if (!call) return;
        const headers = new Headers(data.headers);
        const nextCookie = headers.get("Set-Cookie")?.split(";", 1)[0];
        if (nextCookie?.startsWith("shoal_session=")) {
          setCookie(nextCookie === "shoal_session=" ? "" : nextCookie);
        }
        headers.delete("Set-Cookie");
        const body = [204, 205, 304].includes(data.status) ? null : data.body;
        call.resolve(new Response(body, { status: data.status, headers }));
      }
    });
  });
}

export async function localFetch(path: string, options: RequestInit) {
  const signal = options.signal;
  signal?.throwIfAborted();
  if (!path.startsWith("/api/")) throw new Error("Invalid catalog request.");
  const attachmentBytes =
    options.body instanceof FormData
      ? [...options.body.values()].reduce(
          (total, part) => total + (part instanceof Blob ? part.size : part.length),
          0,
        )
      : options.body instanceof Blob
        ? options.body.size
        : 0;
  if (attachmentBytes > maxRequestBytes)
    throw new Error("This file exceeds the offline edition's 256 MiB request limit.");
  const request = new Request(new URL(path, scope), options);
  const body = await request.arrayBuffer();
  // Start once per page and check for a worker failure after startup too.
  workerReady ??= startWorker();
  const worker = await workerReady;
  if (failure) throw failure;
  signal?.throwIfAborted();
  const headers = Array.from(request.headers.entries()).filter(([name]) => name !== "cookie");
  if (cookie) headers.push(["cookie", cookie]);
  return new Promise<Response>((resolve, reject) => {
    const id = nextID++;
    const abort = () => reject(signal?.reason);
    signal?.addEventListener("abort", abort, { once: true });
    pending.set(id, {
      resolve: (result) => {
        signal?.removeEventListener("abort", abort);
        resolve(result);
      },
      reject: (error) => {
        signal?.removeEventListener("abort", abort);
        reject(error);
      },
    });
    try {
      worker.postMessage({ id, path, method: request.method, headers, body }, [body]);
    } catch (error) {
      pending.delete(id);
      signal?.removeEventListener("abort", abort);
      reject(error);
    }
  });
}

export async function enableOfflineReload() {
  if (!("serviceWorker" in navigator))
    throw new Error("This browser cannot cache the catalog for offline reload.");
  const registration = await navigator.serviceWorker.register(new URL("sw.js", scope));
  const worker = registration.active ?? registration.installing ?? registration.waiting;
  if (!worker) throw new Error("The offline catalog worker did not install.");
  await new Promise<void>((resolve, reject) => {
    function check() {
      if (worker?.state === "activated" || worker?.state === "redundant") {
        worker.removeEventListener("statechange", check);
        if (worker.state === "activated") resolve();
        else reject(new Error("The offline catalog worker did not activate."));
      }
    }
    worker.addEventListener("statechange", check);
    check();
  });

  await new Promise<void>((resolve, reject) => {
    const { port1, port2 } = new MessageChannel();
    const fail = () => complete(false);
    const timeout = window.setTimeout(fail, 60_000);
    function complete(ready: boolean) {
      window.clearTimeout(timeout);
      port1.close();
      if (ready) resolve();
      else reject(new Error("The offline cache could not be prepared."));
    }
    port1.addEventListener("message", ({ data }) => complete(data === true), { once: true });
    port1.addEventListener("messageerror", fail, { once: true });
    port1.start();
    try {
      worker.postMessage("check-offline-cache", [port2]);
    } catch {
      port2.close();
      fail();
    }
  });
}
