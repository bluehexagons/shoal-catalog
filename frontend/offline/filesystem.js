// Go's js/wasm syscall package uses a subset of the Node fs callback API.
// Each request runs to completion before changed catalog files are committed.
const DIRECTORY = 0o40700;
const FILE = 0o100600;
const MAX_FILE_BYTES = 256 * 1024 * 1024;
const { O_WRONLY, O_RDWR, O_CREAT, O_TRUNC, O_APPEND, O_EXCL, O_DIRECTORY } = {
  O_WRONLY: 1,
  O_RDWR: 2,
  O_CREAT: 64,
  O_TRUNC: 512,
  O_APPEND: 1024,
  O_EXCL: 128,
  O_DIRECTORY: 65536,
};

function fsError(code) {
  return Object.assign(new Error(code), { code });
}

function resolvePath(...parts) {
  const path = [];
  for (const part of parts.join("/").split("/")) {
    if (part === "..") path.pop();
    else if (part !== "." && part !== "") path.push(part);
  }
  return "/" + path.join("/");
}

const parent = (path) => path.slice(0, path.lastIndexOf("/")) || "/";
const isCatalogFile = (path) =>
  path === "/data/cardhoard.sqlite3" || path.startsWith("/data/objects/");
const storedSize = (data) => (data instanceof Blob ? data.size : data.length);

function transactionDone(transaction) {
  return new Promise((resolve, reject) => {
    transaction.addEventListener("complete", resolve, { once: true });
    transaction.addEventListener(
      "abort",
      () => reject(transaction.error ?? new Error("Browser storage transaction was aborted.")),
      { once: true },
    );
  });
}

function openDatabase(name) {
  return new Promise((resolve, reject) => {
    const request = indexedDB.open(name, 1);
    request.addEventListener("upgradeneeded", () => request.result.createObjectStore("files"), {
      once: true,
    });
    request.addEventListener("success", () => resolve(request.result), { once: true });
    request.addEventListener("error", () => reject(request.error), { once: true });
    request.addEventListener(
      "blocked",
      () => reject(new Error("Close other tabs using this catalog and reload.")),
      { once: true },
    );
  });
}

const stat = (entry) => ({
  isDirectory: () => entry.mode === DIRECTORY,
  dev: 1,
  ino: entry.inode,
  mode: entry.mode,
  size: entry.size,
  nlink: 1,
  uid: 0,
  gid: 0,
  rdev: 0,
  blksize: 4096,
  blocks: Math.ceil(entry.size / 512),
  atimeMs: entry.mtime,
  mtimeMs: entry.mtime,
  ctimeMs: entry.mtime,
});

async function buffer(entry, size) {
  if (size > MAX_FILE_BYTES) throw fsError("ENOSPC");
  if (entry.data instanceof Blob) entry.data = new Uint8Array(await entry.data.arrayBuffer());
  if (entry.data.length < size) {
    const grown = new Uint8Array(
      Math.min(MAX_FILE_BYTES, Math.max(size, entry.data.length * 2, 4096)),
    );
    grown.set(entry.data.subarray(0, entry.size));
    entry.data = grown;
  }
  return entry.data;
}

export async function installFilesystem(storageName) {
  const database = await openDatabase(storageName);
  const nodes = new Map();
  const dirty = new Set();
  const descriptors = new Map();
  let nextDescriptor = 3;
  let nextInode = 1;
  const node = (mode, data) => ({
    mode,
    data,
    size: data ? storedSize(data) : 0,
    inode: nextInode++,
    mtime: Date.now(),
  });

  function mkdirParents(path) {
    if (nodes.has(path)) return;
    if (path !== "/") mkdirParents(parent(path));
    nodes.set(path, node(DIRECTORY));
  }

  mkdirParents("/");
  mkdirParents("/tmp");
  mkdirParents("/data/objects");
  const load = database.transaction("files");
  const loaded = transactionDone(load);
  const cursor = load.objectStore("files").openCursor();
  cursor.addEventListener("success", () => {
    const entry = cursor.result;
    if (!entry) return;
    mkdirParents(parent(entry.key));
    nodes.set(entry.key, node(FILE, entry.value));
    entry.continue();
  });
  await loaded;

  function get(path) {
    const entry = nodes.get(path);
    if (!entry) throw fsError("ENOENT");
    return entry;
  }

  function directory(path) {
    const entry = get(path);
    if (entry.mode !== DIRECTORY) throw fsError("ENOTDIR");
    return entry;
  }

  function descriptor(fd) {
    const entry = descriptors.get(fd);
    if (!entry) throw fsError("EBADF");
    return entry;
  }

  function changed(path, entry) {
    if (entry) entry.mtime = Date.now();
    if (isCatalogFile(path) && (!entry || entry.mode === FILE)) dirty.add(path);
  }

  function children(path) {
    return [...nodes.keys()].filter((key) => key !== path && parent(key) === path);
  }

  function moveTree(from, to) {
    const subtree = [...nodes].filter(([path]) => path === from || path.startsWith(from + "/"));
    for (const [path, entry] of subtree) {
      nodes.delete(path);
      changed(path, entry);
      const destination = to + path.slice(from.length);
      nodes.set(destination, entry);
      changed(destination, entry);
    }
  }

  const methods = {
    async open(name, flags) {
      const path = resolvePath(name);
      const writable = Boolean(flags & (O_WRONLY | O_RDWR));
      let entry = nodes.get(path);
      if (entry && flags & O_CREAT && flags & O_EXCL) throw fsError("EEXIST");
      if (!entry) {
        if (!(flags & O_CREAT)) throw fsError("ENOENT");
        directory(parent(path));
        entry = node(FILE, new Uint8Array());
        nodes.set(path, entry);
        changed(path, entry);
      }
      if (entry.mode === DIRECTORY && writable) throw fsError("EISDIR");
      if (entry.mode !== DIRECTORY && flags & O_DIRECTORY) throw fsError("ENOTDIR");
      if (writable && flags & O_TRUNC) {
        entry.data = new Uint8Array();
        entry.size = 0;
        changed(path, entry);
      }
      if (path === "/data/cardhoard.sqlite3" && entry.data instanceof Blob)
        await buffer(entry, entry.size);
      const fd = nextDescriptor++;
      descriptors.set(fd, {
        path,
        entry,
        position: flags & O_APPEND ? entry.size : 0,
        writable,
        append: flags & O_APPEND,
      });
      return fd;
    },
    close(fd) {
      descriptor(fd);
      descriptors.delete(fd);
    },
    stat: (path) => stat(get(resolvePath(path))),
    lstat: (path) => stat(get(resolvePath(path))),
    fstat: (fd) => stat(descriptor(fd).entry),
    fsync: (fd) => {
      descriptor(fd);
    },
    readdir(name) {
      const path = resolvePath(name);
      directory(path);
      return children(path).map((child) => child.slice(child.lastIndexOf("/") + 1));
    },
    mkdir(name) {
      const path = resolvePath(name);
      if (nodes.has(path)) throw fsError("EEXIST");
      directory(parent(path));
      nodes.set(path, node(DIRECTORY));
    },
    unlink(name) {
      const path = resolvePath(name);
      const entry = get(path);
      if (entry.mode === DIRECTORY) throw fsError("EISDIR");
      nodes.delete(path);
      changed(path, entry);
    },
    rmdir(name) {
      const path = resolvePath(name);
      directory(path);
      if (children(path).length) throw fsError("ENOTEMPTY");
      nodes.delete(path);
    },
    rename(oldName, newName) {
      const from = resolvePath(oldName);
      const to = resolvePath(newName);
      const source = get(from);
      if (from === to) return;
      directory(parent(to));
      if (to.startsWith(from + "/")) throw fsError("EINVAL");
      const target = nodes.get(to);
      if (target) {
        if (source.mode !== target.mode)
          throw fsError(target.mode === DIRECTORY ? "EISDIR" : "ENOTDIR");
        if (target.mode === DIRECTORY && children(to).length) throw fsError("ENOTEMPTY");
      }
      moveTree(from, to);
    },
    async read(fd, bytes, offset, length, position) {
      const file = descriptor(fd);
      if (file.entry.mode === DIRECTORY) throw fsError("EISDIR");
      const start = position ?? file.position;
      const count = Math.max(0, Math.min(length, file.entry.size - start));
      const data = file.entry.data;
      const chunk =
        data instanceof Blob
          ? new Uint8Array(await data.slice(start, start + count).arrayBuffer())
          : data.subarray(start, start + count);
      bytes.set(chunk, offset);
      if (position === null) file.position += count;
      return count;
    },
    async write(fd, bytes, offset, length, position) {
      if (fd === 1 || fd === 2) return consoleWrite(fd, bytes.subarray(offset, offset + length));
      const file = descriptor(fd);
      if (!file.writable) throw fsError("EBADF");
      const { path, entry } = file;
      const start = file.append ? entry.size : (position ?? file.position);
      const end = start + length;
      const data = await buffer(entry, end);
      if (start > entry.size) data.fill(0, entry.size, start);
      data.set(bytes.subarray(offset, offset + length), start);
      entry.size = Math.max(entry.size, end);
      if (position === null) file.position = end;
      changed(path, entry);
      return length;
    },
    async ftruncate(fd, size) {
      const { entry, path, writable } = descriptor(fd);
      if (!writable) throw fsError("EBADF");
      const data = await buffer(entry, size);
      if (size > entry.size) data.fill(0, entry.size, size);
      entry.size = size;
      changed(path, entry);
    },
  };

  const consoleWrite = globalThis.fs.writeSync.bind(globalThis.fs);
  const callbacks = Object.fromEntries(
    Object.entries(methods).map(([name, operation]) => [
      name,
      (...args) => {
        const callback = args.pop();
        Promise.resolve()
          .then(() => operation(...args))
          .then(
            (result) => callback(null, result),
            (error) => callback(typeof error.code === "string" ? error : fsError("EIO")),
          );
      },
    ]),
  );
  Object.assign(globalThis.fs, callbacks);
  globalThis.fs.constants = { O_WRONLY, O_RDWR, O_CREAT, O_TRUNC, O_APPEND, O_EXCL, O_DIRECTORY };
  globalThis.process.cwd = () => "/";
  globalThis.path.resolve = resolvePath;
  globalThis.shoalExchange = (first, second) => {
    try {
      directory(first);
      directory(second);
      const staging = "/tmp/" + crypto.randomUUID();
      moveTree(first, staging);
      moveTree(second, first);
      moveTree(staging, second);
      return "";
    } catch (error) {
      return String(error);
    }
  };

  return async function commit() {
    if (dirty.size === 0) return;
    const transaction = database.transaction("files", "readwrite", { durability: "strict" });
    const done = transactionDone(transaction);
    try {
      const store = transaction.objectStore("files");
      for (const path of dirty) {
        const entry = nodes.get(path);
        if (!entry || entry.mode !== FILE) {
          store.delete(path);
          continue;
        }
        const data =
          entry.data instanceof Blob ? entry.data : new Blob([entry.data.subarray(0, entry.size)]);
        store.put(data, path);
        if (path !== "/data/cardhoard.sqlite3") entry.data = data;
      }
    } catch (error) {
      // A synchronous failure does not roll back requests already queued.
      transaction.abort();
      await done.catch(() => {});
      throw error;
    }
    await done;
    dirty.clear();
  };
}
