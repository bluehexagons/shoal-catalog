import { useEffect, useState, type FormEvent } from "react";
import { createRoot } from "react-dom/client";
import "./style.css";

type Session = { configured: boolean; authenticated: boolean; username: string };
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
  photos: Photo[];
};
type ItemInput = Pick<
  Item,
  "title" | "kind" | "condition" | "status" | "locationId" | "notes" | "quantity"
>;
const blankItem: ItemInput = {
  title: "",
  kind: "Trading card",
  condition: "",
  status: "owned",
  locationId: "",
  notes: "",
  quantity: 1,
};

async function api<T>(path: string, options: RequestInit = {}): Promise<T> {
  const res = await fetch(`/api${path}`, {
    credentials: "same-origin",
    ...options,
    headers: options.body instanceof FormData ? undefined : { "Content-Type": "application/json" },
  });
  if (!res.ok) {
    const body = await res.json().catch(() => ({ error: "Request failed" }));
    throw new Error(body.error || "Request failed");
  }
  if (res.status === 204) return undefined as T;
  return res.json() as Promise<T>;
}
const post = <T,>(path: string, value: unknown) =>
  api<T>(path, { method: "POST", body: JSON.stringify(value) });

function App() {
  const [session, setSession] = useState<Session | null>(null);
  const [collections, setCollections] = useState<Collection[]>([]);
  const [active, setActive] = useState<string>("");
  const [items, setItems] = useState<Item[]>([]);
  const [locations, setLocations] = useState<Location[]>([]);
  const [selected, setSelected] = useState<Item | null>(null);
  const [editing, setEditing] = useState(false);
  const [query, setQuery] = useState("");
  const [error, setError] = useState("");
  const [busy, setBusy] = useState(false);
  const [newCollection, setNewCollection] = useState("");
  const [newLocation, setNewLocation] = useState("");
  const [itemForm, setItemForm] = useState<ItemInput>(blankItem);
  const [authForm, setAuthForm] = useState({ username: "", password: "", token: "" });

  useEffect(() => {
    api<Session>("/session")
      .then(setSession)
      .catch((e) => setError(e.message));
  }, []);
  useEffect(() => {
    if (session?.authenticated) {
      api<Collection[]>("/collections")
        .then(setCollections)
        .catch((e) => setError(e.message));
    }
  }, [session]);
  useEffect(() => {
    if (!active) return;
    api<Location[]>(`/collections/${active}/locations`)
      .then(setLocations)
      .catch((e) => setError(e.message));
    const timer = window.setTimeout(() => {
      api<Item[]>(`/collections/${active}/items?q=${encodeURIComponent(query)}`)
        .then(setItems)
        .catch((e) => setError(e.message));
    }, 180);
    return () => window.clearTimeout(timer);
  }, [active, query]);

  const refreshItems = async () => {
    if (!active) return;
    setItems(await api<Item[]>(`/collections/${active}/items?q=${encodeURIComponent(query)}`));
    setCollections(await api<Collection[]>("/collections"));
  };
  const run = async (fn: () => Promise<void>) => {
    setError("");
    setBusy(true);
    try {
      await fn();
    } catch (e) {
      setError(e instanceof Error ? e.message : "Something went wrong");
    } finally {
      setBusy(false);
    }
  };
  const authenticate = (event: FormEvent) => {
    event.preventDefault();
    void run(async () => {
      const path = session?.configured ? "/login" : "/setup";
      await post(
        path,
        session?.configured
          ? { username: authForm.username, password: authForm.password }
          : authForm,
      );
      setSession(await api<Session>("/session"));
    });
  };
  const createCollection = (event: FormEvent) => {
    event.preventDefault();
    void run(async () => {
      const c = await post<Collection>("/collections", { name: newCollection, description: "" });
      setCollections(await api<Collection[]>("/collections"));
      setActive(c.id);
      setNewCollection("");
    });
  };
  const createLocation = (event: FormEvent) => {
    event.preventDefault();
    void run(async () => {
      await post(`/collections/${active}/locations`, { name: newLocation });
      setLocations(await api<Location[]>(`/collections/${active}/locations`));
      setNewLocation("");
    });
  };
  const saveItem = (event: FormEvent) => {
    event.preventDefault();
    void run(async () => {
      if (selected) {
        await api(`/items/${selected.id}`, { method: "PUT", body: JSON.stringify(itemForm) });
        setSelected(await api<Item>(`/items/${selected.id}`));
      } else {
        const item = await post<Item>(`/collections/${active}/items`, itemForm);
        setSelected(await api<Item>(`/items/${item.id}`));
      }
      setEditing(false);
      await refreshItems();
    });
  };
  const openItem = (id: string) => {
    void run(async () => {
      setSelected(await api<Item>(`/items/${id}`));
      setEditing(false);
    });
  };
  const upload = (file: File | undefined) => {
    if (!file || !selected) return;
    void run(async () => {
      const body = new FormData();
      body.append("photo", file);
      await api(`/items/${selected.id}/photos`, { method: "POST", body });
      setSelected(await api<Item>(`/items/${selected.id}`));
      await refreshItems();
    });
  };
  const archiveItem = () => {
    if (!selected || !window.confirm(`Archive “${selected.title}”?`)) return;
    void run(async () => {
      await api(`/items/${selected.id}`, { method: "DELETE" });
      setSelected(null);
      await refreshItems();
    });
  };
  const signOut = () =>
    void run(async () => {
      await api("/logout", { method: "POST" });
      setSession(await api<Session>("/session"));
      setActive("");
    });

  if (!session)
    return (
      <div className="loading">
        <span className="brandmark">✳</span> Loading Shoal Catalog…
      </div>
    );
  if (!session.authenticated)
    return (
      <div className="auth-page">
        <div className="auth-art">
          <div className="brand brand-light">
            <span className="brandmark">✳</span> shoal catalog
          </div>
          <div className="auth-art-content">
            <span className="eyebrow light">YOUR COLLECTION, YOUR WAY</span>
            <h1>Every piece has a story.</h1>
            <p>
              Keep your collectibles, their details, and their history together in a place you
              control.
            </p>
          </div>
          <div className="art-lines" aria-hidden="true">
            <span />
            <span />
            <span />
            <span />
          </div>
        </div>
        <div className="auth-panel">
          <form onSubmit={authenticate} className="auth-card">
            <span className="eyebrow">{session.configured ? "WELCOME BACK" : "GET STARTED"}</span>
            <h2>{session.configured ? "Sign in to your catalog" : "Create your owner account"}</h2>
            <p className="muted">
              {session.configured
                ? "Your collection is waiting."
                : "Enter the setup token supplied by your server operator."}
            </p>
            {error && (
              <div className="notice error" role="alert">
                {error}
              </div>
            )}
            {!session.configured && (
              <label>
                Setup token
                <input
                  required
                  type="password"
                  autoComplete="off"
                  value={authForm.token}
                  onChange={(e) => setAuthForm({ ...authForm, token: e.target.value })}
                />
              </label>
            )}
            <label>
              Username
              <input
                required
                autoComplete="username"
                minLength={3}
                value={authForm.username}
                onChange={(e) => setAuthForm({ ...authForm, username: e.target.value })}
              />
            </label>
            <label>
              Password
              <input
                required
                type="password"
                autoComplete={session.configured ? "current-password" : "new-password"}
                minLength={session.configured ? 1 : 12}
                value={authForm.password}
                onChange={(e) => setAuthForm({ ...authForm, password: e.target.value })}
              />
            </label>
            <button className="button primary full" disabled={busy}>
              {busy ? "Please wait…" : session.configured ? "Sign in" : "Create account"}
            </button>
          </form>
        </div>
      </div>
    );

  const current = collections.find((c) => c.id === active);
  return (
    <div className="app-shell">
      <aside className="sidebar">
        <div className="brand">
          <span className="brandmark">✳</span> shoal catalog
        </div>
        <div className="nav-label">YOUR SPACE</div>
        <button
          className={`nav-item ${!active ? "active" : ""}`}
          onClick={() => {
            setActive("");
            setSelected(null);
          }}
        >
          ⌂ <span>Overview</span>
        </button>
        <div className="nav-label collection-label">COLLECTIONS</div>
        <div className="collection-nav">
          {collections.map((c) => (
            <button
              key={c.id}
              className={`nav-item ${active === c.id ? "active" : ""}`}
              onClick={() => {
                setActive(c.id);
                setSelected(null);
                setQuery("");
              }}
            >
              <span className="nav-dot" /> <span>{c.name}</span>
              <small>{c.count}</small>
            </button>
          ))}
        </div>
        <div className="sidebar-bottom">
          <div className="avatar">{session.username.slice(0, 1).toUpperCase()}</div>
          <span>
            {session.username}
            <small>Owner</small>
          </span>
          <button title="Sign out" className="signout" onClick={signOut}>
            ↗
          </button>
        </div>
      </aside>
      <main className="main">
        <header className="topbar">
          <span>Private collection workspace</span>
          <span className="topbar-right">
            <span className="online-dot" /> Stored on your server
          </span>
          <button className="mobile-signout" onClick={signOut}>
            Sign out
          </button>
        </header>
        {error && (
          <div className="notice error" role="alert">
            {error}
            <button onClick={() => setError("")} aria-label="Dismiss error">
              ×
            </button>
          </div>
        )}
        {!current ? (
          <div className="page overview">
            <div className="page-intro">
              <span className="eyebrow">WELCOME TO YOUR SPACE</span>
              <h1>Good to have you here, {session.username}.</h1>
              <p>
                Give your collections a home. Start with one, then add the pieces that matter to
                you.
              </p>
            </div>
            <div className="overview-grid">
              <div className="hero-card">
                <span className="eyebrow light">A HOME FOR WHAT YOU COLLECT</span>
                <h2>
                  Keep the details.
                  <br />
                  Remember the story.
                </h2>
                <p>
                  From the first card to the rarest find, Shoal keeps every item and photo close at
                  hand.
                </p>
                <div className="hero-decoration" aria-hidden="true">
                  ✳
                </div>
              </div>
              <div className="stats-card">
                <span className="eyebrow">AT A GLANCE</span>
                <div className="stat">
                  <strong>{collections.length}</strong>
                  <span>Collections</span>
                </div>
                <div className="stat">
                  <strong>{collections.reduce((sum, c) => sum + c.count, 0)}</strong>
                  <span>Items catalogued</span>
                </div>
                <a href="/api/archive" className="text-link">
                  Download complete archive ↗
                </a>
              </div>
            </div>
            <section className="section">
              <div className="section-heading">
                <h2>Your collections</h2>
                <span>{collections.length} total</span>
              </div>
              <div className="collection-grid">
                {collections.map((c) => (
                  <button className="collection-card" key={c.id} onClick={() => setActive(c.id)}>
                    <div className="collection-icon">✳</div>
                    <h3>{c.name}</h3>
                    <p>{c.description || "A place for your finds."}</p>
                    <span>
                      {c.count} {c.count === 1 ? "item" : "items"} <b>↗</b>
                    </span>
                  </button>
                ))}
                <form className="new-collection" onSubmit={createCollection}>
                  <span className="plus-icon">＋</span>
                  <h3>Create a collection</h3>
                  <p>Make a space for something you love.</p>
                  <input
                    aria-label="Collection name"
                    placeholder="Collection name"
                    value={newCollection}
                    onChange={(e) => setNewCollection(e.target.value)}
                    required
                    maxLength={100}
                  />
                  <button className="button secondary" disabled={busy}>
                    Create collection
                  </button>
                </form>
              </div>
            </section>
          </div>
        ) : (
          <div className="page">
            <div className="page-intro collection-intro">
              <div>
                <span className="eyebrow">YOUR COLLECTION</span>
                <h1>{current.name}</h1>
                <p>{current.description || "Every item in its place."}</p>
              </div>
              <button
                className="button primary"
                onClick={() => {
                  setSelected(null);
                  setItemForm(blankItem);
                  setEditing(true);
                }}
              >
                ＋ Add item
              </button>
            </div>
            <div className="toolbar">
              <div className="search-wrap">
                <span>⌕</span>
                <input
                  placeholder="Search title, type, or notes…"
                  aria-label="Search items"
                  value={query}
                  onChange={(e) => setQuery(e.target.value)}
                />
              </div>
              <div className="item-count">
                {items.length} {items.length === 1 ? "item" : "items"}
              </div>
            </div>
            {items.length ? (
              <div className="item-grid">
                {items.map((item) => (
                  <button className="item-card" key={item.id} onClick={() => openItem(item.id)}>
                    <div className="item-image">
                      {item.photos[0] ? <img src={item.photos[0].url} alt="" /> : <span>✳</span>}
                    </div>
                    <div className="item-body">
                      <div className="item-type">{item.kind}</div>
                      <h3>{item.title}</h3>
                      <div className="item-meta">
                        <span className={`status ${item.status}`}>{item.status}</span>
                        <span>
                          {item.quantity > 1
                            ? `${item.quantity} in lot`
                            : item.condition || "No condition"}
                        </span>
                      </div>
                    </div>
                  </button>
                ))}
              </div>
            ) : (
              <div className="empty-state">
                <div className="empty-icon">✳</div>
                <h2>{query ? "No matching items" : "Start your collection"}</h2>
                <p>
                  {query
                    ? "Try a different search."
                    : "Add your first piece. You can always fill in more details later."}
                </p>
                {!query && (
                  <button
                    className="button primary"
                    onClick={() => {
                      setSelected(null);
                      setItemForm(blankItem);
                      setEditing(true);
                    }}
                  >
                    ＋ Add your first item
                  </button>
                )}
              </div>
            )}
            <section className="location-section">
              <div>
                <span className="eyebrow">ORGANIZE</span>
                <h2>Storage locations</h2>
                <p>Use names like “Binder A · Page 3” or “Display shelf”.</p>
              </div>
              <form onSubmit={createLocation}>
                <input
                  aria-label="New location name"
                  placeholder="New location name"
                  required
                  value={newLocation}
                  onChange={(e) => setNewLocation(e.target.value)}
                />
                <button className="button secondary" disabled={busy}>
                  Add location
                </button>
              </form>
              <div className="location-tags">
                {locations.map((l) => (
                  <span key={l.id}>{l.name}</span>
                ))}
              </div>
            </section>
          </div>
        )}
      </main>
      {(selected || editing) && (
        <div
          className="drawer-backdrop"
          role="presentation"
          onMouseDown={(e) => {
            if (e.target === e.currentTarget) {
              setSelected(null);
              setEditing(false);
            }
          }}
        >
          <dialog
            open
            className="drawer"
            aria-modal="true"
            aria-label={editing ? "Item editor" : "Item details"}
          >
            <div className="drawer-top">
              <span className="eyebrow">
                {editing ? (selected ? "EDIT ITEM" : "NEW ITEM") : "ITEM DETAILS"}
              </span>
              <button
                className="close"
                aria-label="Close"
                onClick={() => {
                  setSelected(null);
                  setEditing(false);
                }}
              >
                ×
              </button>
            </div>
            {editing ? (
              <form className="drawer-content item-form" onSubmit={saveItem}>
                <h2>{selected ? "Edit this piece" : "Add a piece"}</h2>
                <label>
                  Title
                  <input
                    autoFocus
                    required
                    maxLength={160}
                    placeholder="What is it?"
                    value={itemForm.title}
                    onChange={(e) => setItemForm({ ...itemForm, title: e.target.value })}
                  />
                </label>
                <div className="form-row">
                  <label>
                    Type
                    <select
                      value={itemForm.kind}
                      onChange={(e) => setItemForm({ ...itemForm, kind: e.target.value })}
                    >
                      {[
                        "Trading card",
                        "Graded card",
                        "Sealed product",
                        "Merchandise",
                        "Other",
                      ].map((x) => (
                        <option key={x}>{x}</option>
                      ))}
                    </select>
                  </label>
                  <label>
                    Quantity
                    <input
                      type="number"
                      min="1"
                      max="1000000"
                      value={itemForm.quantity}
                      onChange={(e) =>
                        setItemForm({ ...itemForm, quantity: Number(e.target.value) })
                      }
                    />
                  </label>
                </div>
                <div className="form-row">
                  <label>
                    Condition
                    <input
                      maxLength={100}
                      placeholder="e.g. Near mint"
                      value={itemForm.condition}
                      onChange={(e) => setItemForm({ ...itemForm, condition: e.target.value })}
                    />
                  </label>
                  <label>
                    Status
                    <select
                      value={itemForm.status}
                      onChange={(e) => setItemForm({ ...itemForm, status: e.target.value })}
                    >
                      {["owned", "available", "reserved", "sold", "traded"].map((x) => (
                        <option key={x} value={x}>
                          {x[0].toUpperCase() + x.slice(1)}
                        </option>
                      ))}
                    </select>
                  </label>
                </div>
                <label>
                  Storage location
                  <select
                    value={itemForm.locationId}
                    onChange={(e) => setItemForm({ ...itemForm, locationId: e.target.value })}
                  >
                    <option value="">Not set</option>
                    {locations.map((l) => (
                      <option key={l.id} value={l.id}>
                        {l.name}
                      </option>
                    ))}
                  </select>
                </label>
                <label>
                  Notes
                  <textarea
                    rows={5}
                    maxLength={10000}
                    placeholder="Story, provenance, or details worth remembering…"
                    value={itemForm.notes}
                    onChange={(e) => setItemForm({ ...itemForm, notes: e.target.value })}
                  />
                </label>
                <div className="form-actions">
                  <button
                    type="button"
                    className="button secondary"
                    onClick={() => {
                      setEditing(false);
                      if (!selected) setSelected(null);
                    }}
                  >
                    Cancel
                  </button>
                  <button className="button primary" disabled={busy}>
                    {busy ? "Saving…" : "Save item"}
                  </button>
                </div>
              </form>
            ) : (
              selected && (
                <div className="drawer-content details">
                  <div className="detail-hero">
                    {selected.photos[0] ? <img src={selected.photos[0].url} alt="" /> : "✳"}
                  </div>
                  <span className="eyebrow">{selected.kind}</span>
                  <h2>{selected.title}</h2>
                  <div className="detail-chips">
                    <span className={`status ${selected.status}`}>{selected.status}</span>
                    <span>
                      {selected.quantity} {selected.quantity === 1 ? "piece" : "pieces"}
                    </span>
                  </div>
                  <div className="detail-list">
                    <div>
                      <span>Condition</span>
                      <strong>{selected.condition || "Not set"}</strong>
                    </div>
                    <div>
                      <span>Location</span>
                      <strong>
                        {locations.find((l) => l.id === selected.locationId)?.name || "Not set"}
                      </strong>
                    </div>
                    <div>
                      <span>Added</span>
                      <strong>{new Date(selected.createdAt).toLocaleDateString()}</strong>
                    </div>
                  </div>
                  {selected.notes && (
                    <div className="detail-notes">
                      <span className="eyebrow">NOTES</span>
                      <p>{selected.notes}</p>
                    </div>
                  )}
                  <div className="photo-section">
                    <div className="section-heading">
                      <h3>Photos</h3>
                      <span>{selected.photos.length}</span>
                    </div>
                    {selected.photos.length > 0 && (
                      <div className="photo-grid">
                        {selected.photos.map((p) => (
                          <img key={p.id} src={p.url} alt={p.name} />
                        ))}
                      </div>
                    )}
                    <label className="upload-button">
                      ＋ Add photo
                      <input
                        type="file"
                        accept="image/jpeg,image/png"
                        onChange={(e) => {
                          upload(e.target.files?.[0]);
                          e.target.value = "";
                        }}
                        disabled={busy}
                      />
                    </label>
                    <p className="hint">JPEG or PNG, up to 10 MB. Photos stay private.</p>
                  </div>
                  <div className="form-actions">
                    <button
                      className="button secondary"
                      onClick={() => {
                        setItemForm({
                          title: selected.title,
                          kind: selected.kind,
                          condition: selected.condition,
                          status: selected.status,
                          locationId: selected.locationId,
                          notes: selected.notes,
                          quantity: selected.quantity,
                        });
                        setEditing(true);
                      }}
                    >
                      Edit details
                    </button>
                    <button className="button quiet" onClick={archiveItem}>
                      Archive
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
