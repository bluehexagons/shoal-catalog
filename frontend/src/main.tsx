import { useEffect, useRef, useState, type FormEvent, type ReactNode } from "react";
import { createRoot } from "react-dom/client";
import "./style.css";

type Theme = "auto" | "light" | "dark";
type Session = { configured: boolean; authenticated: boolean; username?: string };
type Account = { username: string; theme: Theme };
type Collection = { id: string; name: string; description: string; count: number };
type Location = { id: string; name: string };
type Photo = { id: string; name: string; url: string };
type Item = {
  id: string;
  collectionId: string;
  title: string;
  kind: string;
  condition: string;
  status: string;
  locationId: string;
  notes: string;
  quantity: number;
  createdAt: string;
  details: Record<string, string>;
  photos: Photo[];
};
type ItemDraft = Pick<
  Item,
  "title" | "kind" | "condition" | "status" | "locationId" | "notes" | "quantity" | "details"
>;
type View = "overview" | "collection" | "account";
type ImportResult = { collections: number; items: number; photos: number };

const kinds = [
  "Trading card",
  "Graded card",
  "Sealed product",
  "Video game",
  "Merchandise",
  "Other",
];
const statuses = ["owned", "available", "reserved", "sold", "traded"];
const detailFields: Record<string, [string, string][]> = {
  "Trading card": [
    ["franchise", "Game / franchise"],
    ["set", "Set"],
    ["cardNumber", "Card number"],
    ["rarity", "Rarity"],
    ["finish", "Finish / variant"],
    ["language", "Language"],
    ["edition", "Edition"],
    ["year", "Year"],
  ],
  "Graded card": [
    ["franchise", "Game / franchise"],
    ["set", "Set"],
    ["cardNumber", "Card number"],
    ["rarity", "Rarity"],
    ["finish", "Finish / variant"],
    ["language", "Language"],
    ["grader", "Grader"],
    ["grade", "Grade"],
    ["certNumber", "Certificate number"],
  ],
  "Sealed product": [
    ["franchise", "Game / franchise"],
    ["set", "Set / series"],
    ["edition", "Edition"],
    ["language", "Language"],
    ["year", "Year"],
  ],
  "Video game": [
    ["platform", "Platform"],
    ["region", "Region"],
    ["edition", "Edition"],
    ["publisher", "Publisher"],
    ["year", "Release year"],
    ["completeness", "Completeness"],
    ["serial", "Serial / product code"],
  ],
  Merchandise: [
    ["franchise", "Franchise"],
    ["manufacturer", "Manufacturer"],
    ["series", "Series"],
    ["year", "Year"],
    ["identifier", "Identifier"],
  ],
  Other: [
    ["franchise", "Franchise"],
    ["year", "Year"],
    ["identifier", "Identifier"],
  ],
};
const commonFields: [string, string][] = [
  ["acquiredFrom", "Acquired from"],
  ["acquiredOn", "Acquired on"],
  ["identifier", "Identifier / SKU"],
];
const emptyDraft = (): ItemDraft => ({
  title: "",
  kind: "Trading card",
  condition: "",
  status: "owned",
  locationId: "",
  notes: "",
  quantity: 1,
  details: {},
});

async function api<T>(path: string, options: RequestInit = {}): Promise<T> {
  const headers = new Headers(options.headers);
  if (options.body && !(options.body instanceof FormData))
    headers.set("Content-Type", "application/json");
  const response = await fetch(path, { ...options, headers, credentials: "same-origin" });
  if (!response.ok) {
    const body = await response.json().catch(() => ({}));
    throw new Error(
      typeof body.error === "string" ? body.error : `Request failed (${response.status})`,
    );
  }
  if (response.status === 204) return undefined as T;
  return response.json() as Promise<T>;
}

function BrandMark({ size = 32 }: { size?: number }) {
  return (
    <svg width={size} height={size} viewBox="0 0 48 48" fill="none" aria-hidden="true">
      <path
        d="M5 17c7-5 13-5 19 0s12 5 19 0M5 25c7-5 13-5 19 0s12 5 19 0M5 33c7-5 13-5 19 0s12 5 19 0"
        stroke="currentColor"
        strokeWidth="3"
        strokeLinecap="round"
      />
    </svg>
  );
}

function Field({
  label,
  children,
  wide = false,
}: {
  label: string;
  children: ReactNode;
  wide?: boolean;
}) {
  return (
    <label className={`field${wide ? " wide" : ""}`}>
      <span>{label}</span>
      {children}
    </label>
  );
}

function App() {
  const [session, setSession] = useState<Session | null>(null);
  const [account, setAccount] = useState<Account | null>(null);
  const [collections, setCollections] = useState<Collection[]>([]);
  const [view, setView] = useState<View>("overview");
  const [activeId, setActiveId] = useState<string | null>(null);
  const [items, setItems] = useState<Item[]>([]);
  const [locations, setLocations] = useState<Location[]>([]);
  const [query, setQuery] = useState("");
  const [loading, setLoading] = useState(false);
  const [selected, setSelected] = useState<Item | null>(null);
  const [editor, setEditor] = useState<"new" | "edit" | null>(null);
  const [draft, setDraft] = useState<ItemDraft>(emptyDraft);
  const [error, setError] = useState("");
  const [notice, setNotice] = useState("");
  const [busy, setBusy] = useState(false);
  const [authName, setAuthName] = useState("");
  const [authPassword, setAuthPassword] = useState("");
  const [setupToken, setSetupToken] = useState("");
  const [newCollectionName, setNewCollectionName] = useState("");
  const [newCollectionDescription, setNewCollectionDescription] = useState("");
  const [showCollectionForm, setShowCollectionForm] = useState(false);
  const [newLocationName, setNewLocationName] = useState("");
  const [showLocationForm, setShowLocationForm] = useState(false);
  const [nextUsername, setNextUsername] = useState("");
  const [accountPassword, setAccountPassword] = useState("");
  const [nextPassword, setNextPassword] = useState("");
  const [archiveFile, setArchiveFile] = useState<File | null>(null);
  const selectedRequest = useRef(0);
  const collectionRequest = useRef(0);

  const active = collections.find((c) => c.id === activeId) ?? null;

  useEffect(() => {
    api<Session>("/api/session")
      .then(setSession)
      .catch((e) => setError(e.message));
  }, []);
  useEffect(() => {
    if (!session?.authenticated) return;
    api<Collection[]>("/api/collections")
      .then(setCollections)
      .catch((e) => setError(e.message));
    api<Account>("/api/account")
      .then((value) => {
        setAccount(value);
        setNextUsername(value.username);
      })
      .catch((e) => setError(e.message));
  }, [session?.authenticated]);
  useEffect(() => {
    document.documentElement.dataset.theme = account?.theme ?? "auto";
  }, [account?.theme]);
  useEffect(() => {
    if (view !== "collection" || !activeId || !session?.authenticated) return;
    const controller = new AbortController();
    const timer = window.setTimeout(
      () => {
        Promise.all([
          api<Item[]>(`/api/collections/${activeId}/items?q=${encodeURIComponent(query)}`, {
            signal: controller.signal,
          }),
          api<Location[]>(`/api/collections/${activeId}/locations`, { signal: controller.signal }),
        ])
          .then(([found, places]) => {
            if (!controller.signal.aborted) {
              setItems(found);
              setLocations(places);
              setLoading(false);
            }
          })
          .catch((e) => {
            if (!controller.signal.aborted) {
              setError(e.message);
              setLoading(false);
            }
          });
      },
      query ? 180 : 0,
    );
    return () => {
      controller.abort();
      window.clearTimeout(timer);
    };
  }, [activeId, query, view, session?.authenticated]);

  async function act(task: () => Promise<void>) {
    setError("");
    setNotice("");
    setBusy(true);
    try {
      await task();
    } catch (e) {
      setError(e instanceof Error ? e.message : "Something went wrong");
    } finally {
      setBusy(false);
    }
  }
  async function refreshCollections() {
    setCollections(await api<Collection[]>("/api/collections"));
  }
  async function refreshItems(id = activeId) {
    if (!id) return;
    const request = collectionRequest.current;
    const [found, places] = await Promise.all([
      api<Item[]>(`/api/collections/${id}/items?q=${encodeURIComponent(query)}`),
      api<Location[]>(`/api/collections/${id}/locations`),
    ]);
    if (collectionRequest.current === request) {
      setItems(found);
      setLocations(places);
    }
    await refreshCollections();
  }
  function navigate(next: View, id: string | null = null) {
    selectedRequest.current++;
    collectionRequest.current++;
    setSelected(null);
    setEditor(null);
    setQuery("");
    setError("");
    setNotice("");
    setShowCollectionForm(false);
    setShowLocationForm(false);
    setActiveId(id);
    setView(next);
    if (next === "collection") {
      setLoading(true);
      setItems([]);
      setLocations([]);
    }
  }
  async function openItem(id: string) {
    const request = ++selectedRequest.current;
    setSelected(null);
    setEditor(null);
    setError("");
    try {
      const item = await api<Item>(`/api/items/${id}`);
      if (selectedRequest.current === request) setSelected(item);
    } catch (e) {
      if (selectedRequest.current === request)
        setError(e instanceof Error ? e.message : "Could not load item");
    }
  }
  function closeDrawer() {
    selectedRequest.current++;
    setSelected(null);
    setEditor(null);
  }
  async function signIn(event: FormEvent) {
    event.preventDefault();
    await act(async () => {
      const path = session?.configured ? "/api/login" : "/api/setup";
      await api(path, {
        method: "POST",
        body: JSON.stringify(
          session?.configured
            ? { username: authName, password: authPassword }
            : { username: authName, password: authPassword, token: setupToken },
        ),
      });
      setAuthPassword("");
      setSetupToken("");
      setSession({ configured: true, authenticated: true, username: authName });
    });
  }
  async function signOut() {
    await act(async () => {
      await api("/api/logout", { method: "POST" });
      selectedRequest.current++;
      setSession({ configured: true, authenticated: false });
      setAccount(null);
      setCollections([]);
      setItems([]);
      setLocations([]);
      setView("overview");
      setActiveId(null);
      setSelected(null);
      setEditor(null);
    });
  }
  async function createCollection(event: FormEvent) {
    event.preventDefault();
    await act(async () => {
      const collection = await api<Collection>("/api/collections", {
        method: "POST",
        body: JSON.stringify({ name: newCollectionName, description: newCollectionDescription }),
      });
      await refreshCollections();
      setNewCollectionName("");
      setNewCollectionDescription("");
      setShowCollectionForm(false);
      navigate("collection", collection.id);
    });
  }
  async function createLocation() {
    if (!activeId) return;
    await act(async () => {
      const location = await api<Location>(`/api/collections/${activeId}/locations`, {
        method: "POST",
        body: JSON.stringify({ name: newLocationName }),
      });
      setLocations((old) => [...old, location].toSorted((a, b) => a.name.localeCompare(b.name)));
      setNewLocationName("");
      setShowLocationForm(false);
      setDraft((old) => ({ ...old, locationId: location.id }));
    });
  }
  async function saveItem(event: FormEvent) {
    event.preventDefault();
    if (!activeId) return;
    await act(async () => {
      const cleaned = {
        ...draft,
        details: Object.fromEntries(
          Object.entries(draft.details)
            .filter(([, value]) => value.trim())
            .map(([key, value]) => [key, value.trim()]),
        ),
      };
      if (editor === "edit" && selected) {
        await api(`/api/items/${selected.id}`, { method: "PUT", body: JSON.stringify(cleaned) });
        await openItem(selected.id);
      } else {
        const created = await api<Item>(`/api/collections/${activeId}/items`, {
          method: "POST",
          body: JSON.stringify(cleaned),
        });
        await openItem(created.id);
      }
      setEditor(null);
      await refreshItems(activeId);
    });
  }
  async function archiveItem() {
    if (
      !selected ||
      !window.confirm(`Archive “${selected.title}”? It will be removed from this collection.`)
    )
      return;
    await act(async () => {
      await api(`/api/items/${selected.id}`, { method: "DELETE" });
      closeDrawer();
      await refreshItems();
    });
  }
  async function uploadPhoto(event: FormEvent<HTMLFormElement>) {
    event.preventDefault();
    if (!selected) return;
    const input = event.currentTarget.elements.namedItem("photo") as HTMLInputElement;
    const file = input.files?.[0];
    if (!file) return;
    const itemId = selected.id;
    await act(async () => {
      const body = new FormData();
      body.append("photo", file);
      await api(`/api/items/${itemId}/photos`, { method: "POST", body });
      input.value = "";
      await openItem(itemId);
      await refreshItems();
    });
  }
  async function saveTheme(theme: Theme) {
    await act(async () => {
      const updated = await api<Account>("/api/account", {
        method: "PATCH",
        body: JSON.stringify({ theme }),
      });
      setAccount(updated);
      setNotice("Theme saved.");
    });
  }
  async function saveAccount(event: FormEvent) {
    event.preventDefault();
    await act(async () => {
      const updated = await api<Account>("/api/account", {
        method: "PATCH",
        body: JSON.stringify({
          username: nextUsername,
          currentPassword: accountPassword,
          ...(nextPassword ? { newPassword: nextPassword } : {}),
        }),
      });
      setAccount(updated);
      setSession((old) => (old ? { ...old, username: updated.username } : old));
      setAccountPassword("");
      setNextPassword("");
      setNotice("Account updated.");
    });
  }
  async function importArchive(event: FormEvent) {
    event.preventDefault();
    if (!archiveFile) return;
    if (
      !window.confirm(
        "Import this archive? Its collections and items will be added as copies. Importing the same archive twice will add them twice.",
      )
    )
      return;
    await act(async () => {
      const body = new FormData();
      body.append("archive", archiveFile);
      const result = await api<ImportResult>("/api/archive/import", { method: "POST", body });
      await refreshCollections();
      setArchiveFile(null);
      const input = document.getElementById("archive-file") as HTMLInputElement | null;
      if (input) input.value = "";
      setNotice(
        `Imported ${result.collections} collections, ${result.items} items, and ${result.photos} photos.`,
      );
    });
  }

  if (!session)
    return (
      <div className="loading-screen">
        <BrandMark size={52} />
        <p>Loading catalog…</p>
        {error && <p className="error">{error}</p>}
      </div>
    );
  if (!session.authenticated)
    return (
      <main className="auth-shell">
        <div className="auth-card">
          <div className="brand auth-brand">
            <BrandMark />
            <span>Shoal Catalog</span>
          </div>
          <h1>{session.configured ? "Sign in" : "Set up your catalog"}</h1>
          <p className="muted">
            {session.configured
              ? "Sign in to access your catalog."
              : "Create the owner account for this installation."}
          </p>
          <form onSubmit={signIn} className="stack">
            <Field label="Username">
              <input
                autoComplete="username"
                value={authName}
                onChange={(e) => setAuthName(e.target.value)}
                required
                maxLength={100}
              />
            </Field>
            <Field label="Password">
              <input
                type="password"
                autoComplete={session.configured ? "current-password" : "new-password"}
                value={authPassword}
                onChange={(e) => setAuthPassword(e.target.value)}
                required
                minLength={12}
              />
            </Field>
            {!session.configured && (
              <Field label="Setup token">
                <input
                  type="password"
                  value={setupToken}
                  onChange={(e) => setSetupToken(e.target.value)}
                  required
                />
              </Field>
            )}
            <button className="button primary" disabled={busy}>
              {session.configured ? "Sign in" : "Create account"}
            </button>
          </form>
          {error && (
            <p className="error" role="alert">
              {error}
            </p>
          )}
        </div>
      </main>
    );

  return (
    <div className="app-shell">
      <aside className="sidebar">
        <button className="brand brand-button" onClick={() => navigate("overview")}>
          <BrandMark />
          <span>Shoal Catalog</span>
        </button>
        <div className="nav-label">Workspace</div>
        <nav aria-label="Main navigation">
          <button
            className={`nav-link${view === "overview" ? " current" : ""}`}
            onClick={() => navigate("overview")}
          >
            Overview
          </button>
          <div className="nav-heading">
            Collections <span>{collections.length}</span>
          </div>
          <div className="collection-nav">
            {collections.map((c) => (
              <button
                key={c.id}
                className={`nav-link collection-link${view === "collection" && activeId === c.id ? " current" : ""}`}
                onClick={() => navigate("collection", c.id)}
                title={c.name}
              >
                <span>{c.name}</span>
                <small>{c.count}</small>
              </button>
            ))}
          </div>
          <button
            className={`nav-link${view === "account" ? " current" : ""}`}
            onClick={() => navigate("account")}
          >
            Account & preferences
          </button>
        </nav>
        <div className="sidebar-bottom">
          <div className="signed-in">
            Signed in as <strong>{account?.username ?? session.username}</strong>
          </div>
          <button className="button signout" onClick={signOut} disabled={busy}>
            Sign out
          </button>
        </div>
      </aside>
      <main className="main-area">
        {error && (
          <div className="banner error" role="alert">
            {error}
            <button onClick={() => setError("")} aria-label="Dismiss error">
              ×
            </button>
          </div>
        )}
        {notice && (
          <output className="banner notice">
            {notice}
            <button onClick={() => setNotice("")} aria-label="Dismiss message">
              ×
            </button>
          </output>
        )}
        {view === "overview" && (
          <div className="page">
            <div className="page-head">
              <div>
                <p className="eyebrow">Catalog</p>
                <h1>Overview</h1>
                <p className="muted">
                  {collections.length} collections ·{" "}
                  {collections.reduce((sum, c) => sum + c.count, 0)} items
                </p>
              </div>
              <button className="button primary" onClick={() => setShowCollectionForm(true)}>
                New collection
              </button>
            </div>
            {showCollectionForm && (
              <form className="panel compact-form" onSubmit={createCollection}>
                <h2>New collection</h2>
                <div className="form-grid">
                  <Field label="Name">
                    <input
                      value={newCollectionName}
                      onChange={(e) => setNewCollectionName(e.target.value)}
                      required
                      maxLength={100}
                    />
                  </Field>
                  <Field label="Description">
                    <input
                      value={newCollectionDescription}
                      onChange={(e) => setNewCollectionDescription(e.target.value)}
                      maxLength={1000}
                    />
                  </Field>
                </div>
                <div className="actions">
                  <button className="button primary" disabled={busy}>
                    Create collection
                  </button>
                  <button
                    type="button"
                    className="button quiet"
                    onClick={() => setShowCollectionForm(false)}
                  >
                    Cancel
                  </button>
                </div>
              </form>
            )}
            <div className="section-head">
              <h2>Collections</h2>
            </div>
            {collections.length === 0 ? (
              <div className="empty panel">
                <BrandMark size={45} />
                <h2>No collections yet</h2>
                <p>Create a collection to start recording items.</p>
              </div>
            ) : (
              <div className="collection-grid">
                {collections.map((c) => (
                  <button
                    className="collection-card"
                    key={c.id}
                    onClick={() => navigate("collection", c.id)}
                  >
                    <span className="collection-glyph">
                      <BrandMark size={29} />
                    </span>
                    <strong>{c.name}</strong>
                    <span className="muted">{c.description || "No description"}</span>
                    <span className="card-foot">
                      {c.count} {c.count === 1 ? "item" : "items"}
                      <span aria-hidden="true">→</span>
                    </span>
                  </button>
                ))}
              </div>
            )}
          </div>
        )}
        {view === "collection" && (
          <div className="page">
            <div className="page-head">
              <div>
                <button className="breadcrumb" onClick={() => navigate("overview")}>
                  Collections
                </button>
                <h1>{active?.name ?? "Collection"}</h1>
                {active?.description && <p className="muted">{active.description}</p>}
              </div>
              <button
                className="button primary"
                onClick={() => {
                  setDraft(emptyDraft());
                  setSelected(null);
                  setEditor("new");
                }}
              >
                Add item
              </button>
            </div>
            <div className="toolbar">
              <label className="search">
                <span className="sr-only">Search items</span>
                <input
                  placeholder="Search title, notes, or details"
                  value={query}
                  onChange={(e) => {
                    collectionRequest.current++;
                    setQuery(e.target.value);
                    setLoading(true);
                    setItems([]);
                  }}
                />
              </label>
              <span className="toolbar-count">
                {loading ? "Loading…" : `${items.length} ${items.length === 1 ? "item" : "items"}`}
              </span>
            </div>
            {loading ? (
              <output className="empty panel">Loading items…</output>
            ) : items.length === 0 ? (
              <div className="empty panel">
                <BrandMark size={45} />
                <h2>{query ? "No matching items" : "No items yet"}</h2>
                <p>{query ? "Try a different search." : "Add an item to this collection."}</p>
              </div>
            ) : (
              <div className="item-grid">
                {items.map((item) => (
                  <button
                    className="item-card"
                    key={item.id}
                    onClick={() => void openItem(item.id)}
                  >
                    <div className="item-image">
                      {item.photos[0] ? (
                        <img src={item.photos[0].url} alt="" />
                      ) : (
                        <BrandMark size={48} />
                      )}
                    </div>
                    <div className="item-card-body">
                      <span className="item-kind">{item.kind}</span>
                      <strong>{item.title}</strong>
                      <div className="item-meta">
                        <span>{item.condition || "Condition unrecorded"}</span>
                        <span className={`status status-${item.status}`}>{item.status}</span>
                      </div>
                    </div>
                  </button>
                ))}
              </div>
            )}
          </div>
        )}
        {view === "account" && (
          <div className="page account-page">
            <div className="page-head">
              <div>
                <p className="eyebrow">Settings</p>
                <h1>Account & preferences</h1>
              </div>
            </div>
            <section className="panel">
              <h2>Appearance</h2>
              <p className="muted">Choose how Shoal Catalog looks when you sign in.</p>
              <fieldset className="theme-options">
                <legend className="sr-only">Theme preference</legend>
                {(["auto", "light", "dark"] as Theme[]).map((theme) => (
                  <button
                    key={theme}
                    className={`theme-option${account?.theme === theme ? " selected" : ""}`}
                    onClick={() => void saveTheme(theme)}
                    disabled={busy}
                    aria-pressed={account?.theme === theme}
                  >
                    <strong>
                      {theme === "auto" ? "Auto" : theme === "light" ? "Light" : "Dark"}
                    </strong>
                    <small>
                      {theme === "auto"
                        ? "Use device setting"
                        : theme === "light"
                          ? "Light colors"
                          : "Dark colors"}
                    </small>
                  </button>
                ))}
              </fieldset>
            </section>
            <section className="panel">
              <h2>Account</h2>
              <p className="muted">
                Update your username or password. Enter your current password to save.
              </p>
              <form onSubmit={saveAccount} className="form-grid">
                <Field label="Username">
                  <input
                    autoComplete="username"
                    value={nextUsername}
                    onChange={(e) => setNextUsername(e.target.value)}
                    required
                    maxLength={100}
                  />
                </Field>
                <Field label="Current password">
                  <input
                    type="password"
                    autoComplete="current-password"
                    value={accountPassword}
                    onChange={(e) => setAccountPassword(e.target.value)}
                    required
                  />
                </Field>
                <Field label="New password (optional)">
                  <input
                    type="password"
                    autoComplete="new-password"
                    value={nextPassword}
                    onChange={(e) => setNextPassword(e.target.value)}
                    minLength={12}
                  />
                </Field>
                <div className="form-submit">
                  <button className="button primary" disabled={busy}>
                    Save account
                  </button>
                </div>
              </form>
            </section>
            <section className="panel">
              <h2>Archive</h2>
              <p className="muted">
                Download a full backup or import a Shoal Catalog archive into this account.
              </p>
              <div className="archive-actions">
                <a className="button secondary" href="/api/archive" download>
                  Download archive
                </a>
                <form onSubmit={importArchive} className="archive-import">
                  <Field label="Import archive (.zip)">
                    <input
                      id="archive-file"
                      type="file"
                      accept=".zip,application/zip"
                      onChange={(e) => setArchiveFile(e.target.files?.[0] ?? null)}
                      required
                    />
                  </Field>
                  <button className="button primary" disabled={busy || !archiveFile}>
                    Import archive
                  </button>
                </form>
              </div>
              <p className="hint">
                Import adds copies of the archived collections and items. Reimporting the same file
                adds another copy.
              </p>
            </section>
          </div>
        )}
      </main>
      {(selected || editor) && (
        <div className="drawer-scrim">
          <button className="scrim-close" onClick={closeDrawer} aria-label="Close item panel" />
          <dialog
            open
            className="drawer"
            aria-modal="true"
            aria-label={editor ? (editor === "new" ? "Add item" : "Edit item") : selected?.title}
          >
            <div className="drawer-head">
              <div>
                <p className="eyebrow">
                  {editor === "new" ? "New item" : editor === "edit" ? "Edit item" : selected?.kind}
                </p>
                <h2>
                  {editor === "new"
                    ? "Add item"
                    : editor === "edit"
                      ? "Edit item"
                      : selected?.title}
                </h2>
              </div>
              <button className="icon-button" onClick={closeDrawer} aria-label="Close">
                ×
              </button>
            </div>
            {editor ? (
              <form onSubmit={saveItem} className="drawer-body">
                <div className="form-grid">
                  <Field label="Title" wide>
                    <input
                      value={draft.title}
                      onChange={(e) => setDraft({ ...draft, title: e.target.value })}
                      required
                      maxLength={160}
                      autoFocus
                    />
                  </Field>
                  <Field label="Type">
                    <select
                      value={draft.kind}
                      onChange={(e) => setDraft({ ...draft, kind: e.target.value })}
                    >
                      {kinds.map((kind) => (
                        <option key={kind}>{kind}</option>
                      ))}
                    </select>
                  </Field>
                  <Field label="Quantity">
                    <input
                      type="number"
                      min={1}
                      max={1000000}
                      value={draft.quantity}
                      onChange={(e) => setDraft({ ...draft, quantity: Number(e.target.value) })}
                      required
                    />
                  </Field>
                  <Field label="Condition">
                    <input
                      value={draft.condition}
                      onChange={(e) => setDraft({ ...draft, condition: e.target.value })}
                      maxLength={100}
                      placeholder="e.g. Near Mint, CIB"
                    />
                  </Field>
                  <Field label="Status">
                    <select
                      value={draft.status}
                      onChange={(e) => setDraft({ ...draft, status: e.target.value })}
                    >
                      {statuses.map((status) => (
                        <option key={status} value={status}>
                          {status[0].toUpperCase() + status.slice(1)}
                        </option>
                      ))}
                    </select>
                  </Field>
                  <Field label="Location">
                    <select
                      value={draft.locationId}
                      onChange={(e) => setDraft({ ...draft, locationId: e.target.value })}
                    >
                      <option value="">No location</option>
                      {locations.map((location) => (
                        <option key={location.id} value={location.id}>
                          {location.name}
                        </option>
                      ))}
                    </select>
                  </Field>
                  <div className="field location-add">
                    <button
                      type="button"
                      className="text-button"
                      onClick={() => setShowLocationForm(!showLocationForm)}
                    >
                      + Add location
                    </button>
                  </div>
                </div>
                {showLocationForm && (
                  <div className="inline-form">
                    <Field label="Location name">
                      <input
                        value={newLocationName}
                        onChange={(e) => setNewLocationName(e.target.value)}
                        maxLength={100}
                      />
                    </Field>
                    <button
                      type="button"
                      className="button secondary"
                      onClick={() => void createLocation()}
                      disabled={busy || !newLocationName.trim()}
                    >
                      Create
                    </button>
                  </div>
                )}
                <h3>Collectible details</h3>
                <div className="form-grid">
                  {[...(detailFields[draft.kind] ?? detailFields.Other), ...commonFields]
                    .filter(
                      ([key], index, all) =>
                        all.findIndex(([candidate]) => candidate === key) === index,
                    )
                    .map(([key, label]) => (
                      <Field key={key} label={label}>
                        <input
                          value={draft.details[key] ?? ""}
                          onChange={(e) =>
                            setDraft({
                              ...draft,
                              details: { ...draft.details, [key]: e.target.value },
                            })
                          }
                          maxLength={200}
                        />
                      </Field>
                    ))}
                  {Object.keys(draft.details)
                    .filter(
                      (key) =>
                        ![
                          ...(detailFields[draft.kind] ?? detailFields.Other),
                          ...commonFields,
                        ].some(([known]) => known === key),
                    )
                    .map((key) => (
                      <Field key={key} label={key}>
                        <input
                          value={draft.details[key]}
                          onChange={(e) =>
                            setDraft({
                              ...draft,
                              details: { ...draft.details, [key]: e.target.value },
                            })
                          }
                          maxLength={200}
                        />
                      </Field>
                    ))}
                </div>
                <Field label="Notes" wide>
                  <textarea
                    value={draft.notes}
                    onChange={(e) => setDraft({ ...draft, notes: e.target.value })}
                    rows={4}
                    maxLength={10000}
                  />
                </Field>
                <div className="drawer-actions">
                  <button className="button primary" disabled={busy}>
                    {editor === "new" ? "Add item" : "Save changes"}
                  </button>
                  <button
                    type="button"
                    className="button quiet"
                    onClick={() => (editor === "edit" ? setEditor(null) : closeDrawer())}
                  >
                    Cancel
                  </button>
                </div>
              </form>
            ) : (
              selected && (
                <div className="drawer-body">
                  <div className="detail-photo">
                    {selected.photos[0] ? (
                      <img src={selected.photos[0].url} alt={selected.title} />
                    ) : (
                      <BrandMark size={60} />
                    )}
                  </div>
                  <div className="detail-top">
                    <span className="item-kind">{selected.kind}</span>
                    <span className={`status status-${selected.status}`}>{selected.status}</span>
                  </div>
                  <dl className="detail-list">
                    <div>
                      <dt>Quantity</dt>
                      <dd>{selected.quantity}</dd>
                    </div>
                    <div>
                      <dt>Condition</dt>
                      <dd>{selected.condition || "—"}</dd>
                    </div>
                    <div>
                      <dt>Location</dt>
                      <dd>{locations.find((l) => l.id === selected.locationId)?.name || "—"}</dd>
                    </div>
                    {Object.entries(selected.details ?? {})
                      .filter(([, value]) => value)
                      .map(([key, value]) => (
                        <div key={key}>
                          <dt>
                            {[...Object.values(detailFields).flat(), ...commonFields].find(
                              ([known]) => known === key,
                            )?.[1] ?? key}
                          </dt>
                          <dd>{value}</dd>
                        </div>
                      ))}
                  </dl>
                  {selected.notes && (
                    <section className="notes">
                      <h3>Notes</h3>
                      <p>{selected.notes}</p>
                    </section>
                  )}
                  <section className="photos-section">
                    <div className="section-head">
                      <h3>Photos</h3>
                      {selected.photos.length > 0 && (
                        <a href={`/api/items/${selected.id}/photos.zip`} className="text-button">
                          Download all (.zip)
                        </a>
                      )}
                    </div>
                    {selected.photos.length > 0 && (
                      <div className="photo-list">
                        {selected.photos.map((photo) => (
                          <div className="photo-row" key={photo.id}>
                            <img src={photo.url} alt="" />
                            <span title={photo.name}>{photo.name}</span>
                            <a href={`${photo.url}?download=1`} download={photo.name}>
                              Download
                            </a>
                          </div>
                        ))}
                      </div>
                    )}
                    <form onSubmit={uploadPhoto} className="photo-upload">
                      <Field label="Add photo (JPEG or PNG, up to 10 MB)">
                        <input name="photo" type="file" accept="image/jpeg,image/png" required />
                      </Field>
                      <button className="button secondary" disabled={busy}>
                        Upload photo
                      </button>
                    </form>
                  </section>
                  <div className="drawer-actions">
                    <button
                      className="button primary"
                      onClick={() => {
                        setDraft({
                          title: selected.title,
                          kind: selected.kind,
                          condition: selected.condition,
                          status: selected.status,
                          locationId: selected.locationId,
                          notes: selected.notes,
                          quantity: selected.quantity,
                          details: selected.details ?? {},
                        });
                        setEditor("edit");
                      }}
                    >
                      Edit item
                    </button>
                    <button className="button danger" onClick={archiveItem} disabled={busy}>
                      Archive item
                    </button>
                  </div>
                </div>
              )
            )}
          </dialog>
        </div>
      )}
    </div>
  );
}

createRoot(document.getElementById("root")!).render(<App />);
