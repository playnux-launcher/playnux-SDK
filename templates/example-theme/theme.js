// Example Theme is a small, plain-JavaScript Playnux theme. It only talks to
// the versioned theme bridge; it never imports Wails or reaches into the host
// DOM. Every visible value is inserted with textContent, because game names and
// descriptions are untrusted text.
//
// Page flow:
//   1. send `ready` so the host reveals the frame;
//   2. receive `state` with the public library snapshot;
//   3. render List/Grid and Big Picture from that snapshot;
//   4. send validated `action` messages for launch, install, favorite, and the
//      native screens;
//   5. request plugin data for the selected game only.
const channel = "playnux:theme";
const version = 1;
const byId = (id) => document.getElementById(id);

const gamesNode = byId("games");
const detailsNode = byId("details");
const countNode = byId("count");
const emptyNode = byId("empty");
const searchNode = byId("search");
const statusNode = byId("status");
const backdropNode = byId("backdrop");
const titleNode = byId("title");
const bigPictureNode = byId("big-picture");

let state = { surface: "library", textScale: 1, busy: false, games: [] };
let selectedId = "";
let view = "grid";
let query = "";
let plugin = { gameId: "", requestId: "", status: "idle", blocks: [], error: "" };
let requestSequence = 0;
let statusTimer = 0;

// Every message carries the channel and the contract version. The host ignores
// a message that does not match, so a future v2 cannot be handled by accident.
function send(type, data = {}) {
  parent.postMessage({ channel, version, type, ...data }, "*");
}

// Actions are requests, not commands. The host re-validates the game state and
// the manifest, asks for confirmation when needed, and reports the result.
function action(name, gameId) {
  if (state.busy) return; // at most one operation at a time
  send("action", { action: name, gameId });
}

function notice(message) {
  statusNode.textContent = message;
  statusNode.classList.add("is-visible");
  window.clearTimeout(statusTimer);
  statusTimer = window.setTimeout(() => statusNode.classList.remove("is-visible"), 3200);
}

function selected() {
  return state.games.find((game) => game.id === selectedId) ?? null;
}

function visibleGames() {
  const needle = query.trim().toLowerCase();
  return needle
    ? state.games.filter((game) => game.name.toLowerCase().includes(needle))
    : state.games;
}

function button(text, className, onClick) {
  const node = document.createElement("button");
  node.type = "button";
  node.textContent = text;
  if (className) node.className = className;
  node.addEventListener("click", onClick);
  return node;
}

function artwork(source, fallbackText, className = "") {
  if (!source) {
    const fallback = document.createElement("div");
    fallback.className = `game-fallback ${className}`.trim();
    fallback.textContent = fallbackText;
    return fallback;
  }
  const image = document.createElement("img");
  image.src = source;
  image.alt = "";
  image.loading = "lazy";
  image.decoding = "async";
  image.addEventListener("error", () => {
    const fallback = document.createElement("div");
    fallback.className = `game-fallback ${className}`.trim();
    fallback.textContent = fallbackText;
    image.replaceWith(fallback);
  }, { once: true });
  return image;
}

function initials(name) {
  return String(name || "?").split(/\s+/).filter(Boolean).slice(0, 2).map((word) => word[0]).join("").toUpperCase();
}

function playtime(seconds) {
  if (!seconds || seconds < 60) return "";
  const hours = Math.floor(seconds / 3600);
  return hours > 0 ? `${hours} h played` : `${Math.floor(seconds / 60)} min played`;
}

// List and Grid are two local presentations of the same public snapshot. The
// theme never asks the host to filter; it filters its own copy of `state.games`.
function renderGames() {
  const visible = visibleGames();
  const bigPicture = state.surface === "big-picture";
  const list = view === "list" && !bigPicture;
  gamesNode.classList.toggle("list", list);
  byId("view-grid").setAttribute("aria-pressed", String(!list));
  byId("view-list").setAttribute("aria-pressed", String(list));
  countNode.textContent = query.trim()
    ? `${visible.length} of ${state.games.length} games`
    : `${state.games.length} ${state.games.length === 1 ? "game" : "games"}`;
  emptyNode.hidden = visible.length !== 0 || state.games.length === 0;
  emptyNode.textContent = state.games.length === 0
    ? "The library is empty. Add a game or configure a source in Playnux."
    : "No game matches this filter.";

  let selectedCard = null;
  gamesNode.replaceChildren(...visible.map((game) => {
    const card = button("", "game", () => selectGame(game.id));
    card.setAttribute("aria-pressed", String(game.id === selectedId));
    if (game.id === selectedId) selectedCard = card;
    card.setAttribute("aria-label", game.name);
    card.title = game.name;
    card.append(artwork(game.cover, initials(game.name), "card-art"));
    const name = document.createElement("span");
    name.textContent = game.name;
    card.append(name);
    if (list) {
      const meta = document.createElement("span");
      meta.className = "source";
      meta.textContent = [game.source, game.installed ? "Installed" : "Not installed"].filter(Boolean).join(" · ");
      card.append(meta);
    }
    card.addEventListener("dblclick", () => primaryAction(game));
    return card;
  }));
  if (bigPicture && selectedCard) {
    requestAnimationFrame(() => selectedCard.scrollIntoView({ inline: "center", block: "nearest" }));
  }
}

function metaText(game) {
  return [
    game.source,
    game.installed ? "Installed" : "Not installed",
    game.releaseYear,
    playtime(game.playtime),
  ].filter(Boolean).join(" · ");
}

// `capabilities` is a hint copied from the host. The real decision happens in
// the Core after the action message arrives, so a stale snapshot is harmless.
function primaryAction(game) {
  if (state.busy) return;
  if (game.capabilities?.launch) action("launch", game.id);
  else if (game.capabilities?.install) action("install", game.id);
  else notice(game.capabilities?.launchReason || "No game action is available for this game.");
}

function operationLabel(game) {
  if (game.operation === "launching") return "Launching…";
  if (game.operation === "installing") return "Installing…";
  if (game.operation === "uninstalling") return "Uninstalling…";
  return "";
}

function renderActions(game) {
  const row = document.createElement("div");
  row.className = "actions";
  const busy = state.busy;
  const capabilities = game.capabilities ?? {};

  let primary;
  if (capabilities.launch) {
    primary = button(operationLabel(game) || "Play", "accent primary", () => action("launch", game.id));
    primary.disabled = busy;
    primary.title = capabilities.launchReason || `Play ${game.name}`;
  } else if (capabilities.install) {
    primary = button(operationLabel(game) || "Install", "accent primary", () => action("install", game.id));
    primary.disabled = busy;
    primary.title = `Install ${game.name}`;
  } else {
    primary = button("Unavailable", "primary", () => undefined);
    primary.disabled = true;
    primary.title = capabilities.launchReason || "This action is not available for this game.";
  }
  row.append(primary);

  if (capabilities.uninstall) {
    const uninstall = button(operationLabel(game) === "Uninstalling…" ? "Uninstalling…" : "Uninstall", "danger", () => action("uninstall", game.id));
    uninstall.disabled = busy;
    row.append(uninstall);
  }
  const properties = button("Properties", "", () => action("properties", game.id));
  properties.disabled = busy;
  row.append(properties);
  return row;
}

function scalar(value) {
  if (value === null || value === undefined) return "";
  if (typeof value === "boolean") return value ? "Yes" : "No";
  if (Array.isArray(value)) return value.map(scalar).filter(Boolean).join(", ");
  if (typeof value === "object") return JSON.stringify(value);
  return String(value);
}

const preferredKeys = [
  "tier", "status", "risk", "recommended", "confidence", "total", "basis",
  "warning", "anticheats", "notes", "version", "score", "url",
];

function structuredValue(value) {
  const wrapper = document.createElement("div");
  const list = document.createElement("dl");
  const keys = typeof value === "object" && value !== null && !Array.isArray(value)
    ? [...preferredKeys.filter((key) => key in value), ...Object.keys(value).filter((key) => !preferredKeys.includes(key))]
    : [];
  const shown = keys.filter((key) => value[key] !== null && value[key] !== undefined && typeof value[key] !== "object");
  for (const key of shown.slice(0, 8)) {
    const term = document.createElement("dt");
    term.textContent = key.replace(/_/g, " ");
    const description = document.createElement("dd");
    description.textContent = scalar(value[key]);
    list.append(term, description);
  }
  if (list.childElementCount) wrapper.append(list);

  const raw = document.createElement("details");
  const summary = document.createElement("summary");
  summary.textContent = "Raw JSON";
  const pre = document.createElement("pre");
  pre.textContent = JSON.stringify(value, null, 2);
  raw.append(summary, pre);
  wrapper.append(raw);
  return wrapper;
}

function renderField(field) {
  const wrapper = document.createElement("div");
  const isStructured = field.type === "json" || (field.value !== null && typeof field.value === "object");
  if (isStructured) {
    const label = document.createElement("strong");
    label.textContent = field.label;
    wrapper.append(label, structuredValue(field.value));
    return wrapper;
  }
  const text = scalar(field.value);
  if (!text) return null;
  const paragraph = document.createElement("p");
  const label = document.createElement("strong");
  label.textContent = `${field.label}: `;
  paragraph.append(label, document.createTextNode(text));
  wrapper.append(paragraph);
  return wrapper;
}

// Plugin data arrives per game. Keep the loading, empty, error, and ready
// states distinct, and keep the raw JSON available for structured values.
function renderPlugins() {
  const section = document.createElement("section");
  section.className = "plugins";
  const heading = document.createElement("h3");
  heading.textContent = "Plugin data";
  section.append(heading);

  if (plugin.status === "loading") {
    const note = document.createElement("p");
    note.className = "plugin-note";
    note.textContent = "Loading plugin data…";
    section.append(note);
    return section;
  }
  if (plugin.status === "error") {
    const note = document.createElement("p");
    note.className = "plugin-note";
    note.textContent = plugin.error || "The plugin data could not be loaded.";
    section.append(note);
    section.append(button("Try again", "", requestPlugins));
    return section;
  }
  const blocks = plugin.blocks ?? [];
  if (plugin.status === "empty" || blocks.length === 0) {
    const note = document.createElement("p");
    note.className = "plugin-note";
    note.textContent = "No plugin data for this game.";
    section.append(note);
    return section;
  }

  for (const block of blocks) {
    const card = document.createElement("article");
    card.className = "plugin";
    const head = document.createElement("div");
    head.className = "plugin-head";
    const name = document.createElement("strong");
    name.textContent = block.name || block.plugin_id;
    head.append(name);
    card.append(head);
    if (block.stale && block.checked_at) {
      const saved = document.createElement("small");
      saved.textContent = `Saved report from ${new Date(block.checked_at).toLocaleDateString()}`;
      card.append(saved);
    }
    if (block.error) {
      const error = document.createElement("p");
      error.textContent = block.error;
      card.append(error);
    }
    const fields = [...(block.fields ?? [])].sort((a, b) => (a.priority ?? 0) - (b.priority ?? 0));
    for (const field of fields) {
      const node = renderField(field);
      if (node) card.append(node);
    }
    section.append(card);
  }
  return section;
}

function renderDetails() {
  const game = selected();
  backdropNode.hidden = !game;
  if (game) {
    const backdrop = game.background || game.cover;
    if (backdrop) backdropNode.src = backdrop;
    else backdropNode.removeAttribute("src");
  } else {
    backdropNode.removeAttribute("src");
  }

  detailsNode.replaceChildren();
  if (!game) {
    const empty = document.createElement("p");
    empty.className = "empty";
    empty.textContent = "Select a game to see its artwork, actions, and plugin data.";
    detailsNode.append(empty);
    return;
  }

  const hero = document.createElement("div");
  hero.className = "hero";
  const heroArt = game.background || game.cover;
  if (heroArt) {
    const image = document.createElement("img");
    image.src = heroArt;
    image.alt = "";
    hero.append(image);
  } else {
    const fallback = document.createElement("div");
    fallback.className = "hero-fallback";
    fallback.textContent = initials(game.name);
    hero.append(fallback);
  }

  const title = document.createElement("h2");
  title.textContent = game.name;
  const source = document.createElement("p");
  source.className = "source";
  source.textContent = metaText(game);

  const description = document.createElement("p");
  description.className = "description";
  description.textContent = game.description || "No description was provided.";

  const chips = document.createElement("ul");
  chips.className = "chips";
  for (const genre of (game.genres ?? []).slice(0, 4)) {
    const item = document.createElement("li");
    item.textContent = genre;
    chips.append(item);
  }

  const availability = document.createElement("p");
  availability.className = "availability";
  if (state.busy) {
    availability.textContent = "Playnux is completing an operation. Actions are temporarily disabled.";
  } else if (!game.capabilities?.launch && !game.capabilities?.install) {
    availability.textContent = game.capabilities?.launchReason || "No game action is available for this game.";
  }

  detailsNode.append(hero, title, source, chips, renderActions(game), availability, description, renderPlugins());
}

function render() {
  const bigPicture = state.surface === "big-picture";
  document.body.classList.toggle("big-picture", bigPicture);
  document.documentElement.style.fontSize = `${(state.textScale || 1) * 100}%`;
  titleNode.textContent = bigPicture ? "Big Picture" : "Example Theme";
  document.title = bigPicture ? "Example Theme — Big Picture" : "Example Theme";
  bigPictureNode.textContent = bigPicture ? "Exit Big Picture" : "Big Picture";
  bigPictureNode.classList.toggle("accent", true);
  byId("view-grid").hidden = bigPicture;
  byId("view-list").hidden = bigPicture;
  byId("add-game").hidden = bigPicture;
  renderGames();
  renderDetails();
}

function selectGame(id) {
  if (id === selectedId) return;
  selectedId = id;
  plugin = { gameId: "", requestId: "", status: "idle", blocks: [], error: "" };
  render();
  requestPlugins();
}

function requestPlugins() {
  const game = selected();
  if (!game) {
    plugin = { gameId: "", requestId: "", status: "empty", blocks: [], error: "" };
    renderDetails();
    return;
  }
  const requestId = `example-theme-${++requestSequence}`;
  plugin = { gameId: game.id, requestId, status: "loading", blocks: [], error: "" };
  renderDetails();
  send("request", { request: "gamePlugins", gameId: game.id, requestId });
}

// The host is the source of truth. Replace the local snapshot, keep the
// selection when it still exists, and request plugin data for a new selection.
function applyState(data) {
  const previous = selectedId;
  state = {
    surface: data.surface === "big-picture" ? "big-picture" : "library",
    textScale: Number(data.textScale) || 1,
    busy: Boolean(data.busy),
    games: Array.isArray(data.games) ? data.games : [],
  };
  if (!state.games.some((game) => game.id === selectedId)) {
    selectedId = state.games[0]?.id ?? "";
  }
  render();
  if (selectedId && selectedId !== previous) {
    plugin = { gameId: "", requestId: "", status: "idle", blocks: [], error: "" };
    requestPlugins();
  } else if (!selectedId) {
    plugin = { gameId: "", requestId: "", status: "empty", blocks: [], error: "" };
    renderDetails();
  }
}

// A delayed answer for another game is ignored. This is the only race the
// bridge exposes; there is no partial update to merge.
function applyPlugins(data) {
  if (data.gameId !== selectedId || data.requestId !== plugin.requestId) return;
  if (data.status === "error") {
    plugin = { ...plugin, status: "error", blocks: [], error: data.error || "" };
  } else {
    const blocks = Array.isArray(data.blocks) ? data.blocks : [];
    plugin = {
      ...plugin,
      status: data.status === "empty" || blocks.length === 0 ? "empty" : "ready",
      blocks,
      error: "",
    };
  }
  renderDetails();
}

// Accept messages only from the parent frame, on the same channel and version.
// A response that arrives after the selection changed is discarded by the
// gameId/requestId check inside applyPlugins.
window.addEventListener("message", ({ source, data }) => {
  if (source !== parent || data?.channel !== channel || data.version !== version) return;
  if (data.type === "state") applyState(data);
  else if (data.type === "plugins") applyPlugins(data);
});

byId("view-grid").addEventListener("click", () => { view = "grid"; render(); });
byId("view-list").addEventListener("click", () => { view = "list"; render(); });
byId("add-game").addEventListener("click", () => action("addGame"));
byId("open-store").addEventListener("click", () => action("store"));
byId("open-installed").addEventListener("click", () => action("installed"));
byId("open-settings").addEventListener("click", () => action("settings"));
bigPictureNode.addEventListener("click", () => {
  send("action", { action: state.surface === "big-picture" ? "exitBigPicture" : "enterBigPicture" });
});
searchNode.addEventListener("input", () => {
  query = searchNode.value;
  renderGames();
});
searchNode.addEventListener("keydown", (event) => {
  if (event.key === "Escape") {
    searchNode.value = "";
    query = "";
    renderGames();
    searchNode.blur();
  }
});

document.addEventListener("keydown", (event) => {
  const target = event.target;
  if (target instanceof HTMLElement && (target.tagName === "INPUT" || target.tagName === "TEXTAREA" || target.isContentEditable)) return;
  if (event.key === "Escape" && state.surface === "big-picture") {
    send("action", { action: "exitBigPicture" });
    return;
  }
  if (event.key === "/" && state.surface !== "big-picture") {
    event.preventDefault();
    searchNode.focus();
    return;
  }
  if (!["ArrowLeft", "ArrowRight", "ArrowUp", "ArrowDown"].includes(event.key)) return;
  const visible = visibleGames();
  if (!visible.length) return;
  event.preventDefault();
  const current = Math.max(0, visible.findIndex((game) => game.id === selectedId));
  const step = event.key === "ArrowLeft" || event.key === "ArrowUp" ? -1 : 1;
  selectGame(visible[(current + step + visible.length) % visible.length].id);
});

// The host waits for this message before revealing the frame. All listeners are
// attached above, so no first state message can be lost.
send("ready");
