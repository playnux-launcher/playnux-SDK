// Example Theme is a small, plain-JavaScript Playnux theme. It talks to the
// versioned theme bridge through the shared runtime, which owns the channel,
// the ready handshake, controller/keyboard input, navigation, glyphs, the
// settings drawer, the on-screen keyboard, formatting, and preferences. It
// never imports Wails or reaches into the host DOM. Every visible value is
// inserted with textContent, because game names and descriptions are untrusted
// text.
//
// Page flow:
//   1. connect through the runtime and send `ready` so the host reveals the
//      frame;
//   2. receive `state` and query the library with `getGames`;
//   3. render List/Grid and Big Picture from the returned pages;
//   4. send validated `action` messages for launch, install, favorite, and the
//      native screens;
//   5. request aggregated game data for the selected game only.
const runtime = window.PlaynuxTheme;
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

let state = { surface: "library", textScale: 1, busy: false };
let games = [];
let totalGames = 0;
let libraryRequest = 0;
let loaded = false;
let selectedId = "";
let view = "grid";
let query = "";
let plugin = { gameId: "", requestId: "", status: "idle", data: null, error: "" };
let requestSequence = 0;
let statusTimer = 0;
const gameCards = new Map();
const bigPictureCards = new Map();

let theme = null; // assigned by the connect call at the end of this file

// The runtime wraps the envelope: channel, version, and the ready handshake.
function send(type, data = {}) {
  if (!theme) return;
  if (type === "action") {
    const { action: name, gameId, ...extra } = data;
    theme.action(name, gameId, extra);
    return;
  }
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
  return games.find((game) => game.id === selectedId) ?? null;
}

function visibleGames() {
  return games;
}

function loadGames() {
  const sequence = ++libraryRequest;
  const request = { sort: { field: "name", order: "asc" } };
  const needle = query.trim();
  if (needle) request.search = needle;
  void theme.getGames(request).then((page) => {
    if (sequence !== libraryRequest) return;
    games = page.items;
    totalGames = needle ? page.counts.all : page.total;
    loaded = true;
    if (!games.some((game) => game.id === selectedId)) selectedId = games[0]?.id ?? "";
    render();
    if (selectedId) requestGameData();
  }).catch(() => {
    if (sequence !== libraryRequest) return;
    loaded = true;
    render();
  });
}

function mergeGames(updated) {
  if (updated.some((game) => game.hidden)) {
    loadGames();
    return;
  }
  const byID = new Map(updated.map((game) => [game.id, game]));
  if (updated.some((game) => {
    const previous = games.find((item) => item.id === game.id);
    // The Core owns search membership and name order. Re-query when either can change.
    return !previous || previous.name !== game.name;
  })) {
    loadGames();
    return;
  }
  games = games.map((game) => byID.get(game.id) ?? game);
  render();
}

function button(text, className, onClick) {
  const node = document.createElement("button");
  node.type = "button";
  node.textContent = text;
  if (className) node.className = className;
  node.addEventListener("click", onClick);
  return node;
}

function artwork(source, fallbackText, className = "", role = "cover") {
  if (!source) {
    const fallback = document.createElement("div");
    fallback.className = `game-fallback ${className}`.trim();
    fallback.textContent = fallbackText;
    return fallback;
  }
  const image = document.createElement("img");
  image.alt = "";
  image.loading = "lazy";
  image.decoding = "async";
  runtime.data.loadArtwork(image, source, role, () => {
    const fallback = document.createElement("div");
    fallback.className = `game-fallback ${className}`.trim();
    fallback.textContent = fallbackText;
    if (image.isConnected) image.replaceWith(fallback);
  });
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

// List and Grid present the page queried from the Core. Search asks the Core
// again instead of applying business filters locally.
function renderGames() {
  const visible = visibleGames();
  const bigPicture = state.surface === "big-picture";
  const list = view === "list" && !bigPicture;
  gamesNode.classList.toggle("list", list);
  byId("view-grid").setAttribute("aria-pressed", String(!list));
  byId("view-list").setAttribute("aria-pressed", String(list));
  countNode.textContent = query.trim()
    ? `${visible.length} of ${totalGames} games`
    : `${visible.length} ${visible.length === 1 ? "game" : "games"}`;
  emptyNode.hidden = visible.length !== 0 || totalGames === 0;
  emptyNode.textContent = totalGames === 0
    ? "The library is empty. Add a game or configure a source in Playnux."
    : "No game matches this filter.";

  const visibleIDs = new Set(visible.map((game) => game.id));
  for (const [id, card] of gameCards) {
    if (visibleIDs.has(id)) continue;
    card.remove();
    gameCards.delete(id);
  }
  let selectedCard = null;
  const cards = visible.map((game) => {
    let card = gameCards.get(game.id);
    if (!card) {
      card = button("", "game", () => selectGame(card.dataset.id));
      card.dataset.id = game.id;
      const art = artwork(game.cover, initials(game.name), "card-art");
      const name = document.createElement("span");
      name.className = "card-name";
      card.append(art, name);
      gameCards.set(game.id, card);
      card.addEventListener("dblclick", () => {
        const current = games.find((item) => item.id === card.dataset.id);
        if (current) primaryAction(current);
      });
    }
    card.dataset.id = game.id;
    card.setAttribute("aria-pressed", String(game.id === selectedId));
    if (game.id === selectedId) selectedCard = card;
    card.setAttribute("aria-label", game.name);
    card.title = game.name;
    const oldArt = card.querySelector(".card-art");
    if (card.dataset.cover !== (game.cover || "")) {
      card.dataset.cover = game.cover || "";
      oldArt?.replaceWith(artwork(game.cover, initials(game.name), "card-art"));
    } else if (!oldArt) {
      card.insertBefore(artwork(game.cover, initials(game.name), "card-art"), card.firstChild);
    }
    card.querySelector(".card-name").textContent = game.name;
    if (list) {
      let meta = card.querySelector(".source");
      if (!meta) {
        meta = document.createElement("span");
        meta.className = "source";
        card.append(meta);
      }
      meta.textContent = [game.source, game.installed ? "Installed" : "Not installed"].filter(Boolean).join(" · ");
    } else card.querySelector(".source")?.remove();
    return card;
  });
  if (cards.some((card, index) => gamesNode.children[index] !== card)) {
    const focusedID = gamesNode.contains(document.activeElement) ? document.activeElement.dataset.id : "";
    gamesNode.replaceChildren(...cards);
    const target = focusedID && gamesNode.querySelector(`[data-id="${CSS.escape(focusedID)}"]`)
      || gamesNode.querySelector(`[data-id="${CSS.escape(selectedId)}"]`);
    target?.focus({ preventScroll: true });
  }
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
// the Core after the action message arrives, so stale local data is harmless.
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
    section.append(button("Try again", "", requestGameData));
    return section;
  }
  const namespaces = Object.entries(plugin.data?.plugins ?? {});
  if (plugin.status === "empty" || namespaces.length === 0) {
    const note = document.createElement("p");
    note.className = "plugin-note";
    note.textContent = "No plugin data for this game.";
    section.append(note);
    return section;
  }

  for (const [namespace, data] of namespaces) {
    const card = document.createElement("article");
    card.className = "plugin";
    const head = document.createElement("div");
    head.className = "plugin-head";
    const name = document.createElement("strong");
    name.textContent = data.name || namespace;
    head.append(name);
    card.append(head);
    if (data.expiresAt && Date.parse(data.expiresAt) <= Date.now() && data.checkedAt) {
      const saved = document.createElement("small");
      saved.textContent = `Saved report from ${new Date(data.checkedAt).toLocaleDateString()}`;
      card.append(saved);
    }
    const fields = (data.definition ?? [])
      .filter((definition) => !definition.entity || definition.entity === "game")
      .filter((definition) => Object.hasOwn(data.fields ?? {}, definition.key))
      .sort((a, b) => (a.priority ?? 0) - (b.priority ?? 0))
      .map((definition) => ({ ...definition, value: data.fields[definition.key] }));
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
  // The runtime applies the text scale; the theme only switches surfaces.
  bpNode.hidden = !bigPicture;
  const shell = document.querySelector("main");
  if (shell) shell.hidden = bigPicture;
  titleNode.textContent = bigPicture ? "Big Picture" : "Example Theme";
  document.title = bigPicture ? "Example Theme — Big Picture" : "Example Theme";
  bigPictureNode.textContent = bigPicture ? "Exit Big Picture" : "Big Picture";
  bigPictureNode.classList.toggle("accent", true);
  byId("view-grid").hidden = bigPicture;
  byId("view-list").hidden = bigPicture;
  byId("add-game").hidden = bigPicture;
  renderGames();
  renderDetails();
  if (bigPicture) renderBigPicture();
}

function selectGame(id) {
  if (id === selectedId) return;
  selectedId = id;
  plugin = { gameId: "", requestId: "", status: "idle", data: null, error: "" };
  render();
  requestGameData();
}

function requestGameData() {
  const game = selected();
  if (!game) {
    plugin = { gameId: "", requestId: "", status: "empty", data: null, error: "" };
    renderDetails();
    return;
  }
  const requestId = `example-theme-${++requestSequence}`;
  plugin = { gameId: game.id, requestId, status: "loading", data: null, error: "" };
  renderDetails();
  void theme.getGameData(game.id)
    .then((data) => applyGameData({ gameId: game.id, requestId, data }))
    .catch((error) => applyGameData({ gameId: game.id, requestId, error: String(error?.message || error) }));
}

// The host is the source of truth. Refresh the cached games, keep the
// selection when it still exists, and request plugin data for a new selection.
function applyState(data) {
  const previous = selectedId;
  const changedSurface = state.surface !== (data.surface === "big-picture" ? "big-picture" : "library");
  state = {
    surface: data.surface === "big-picture" ? "big-picture" : "library",
    textScale: Number(data.textScale) || 1,
    busy: Boolean(data.busy),
  };
  if (!loaded) {
    loadGames();
    return;
  }
  render();
  if (selectedId && (selectedId !== previous || changedSurface)) {
    plugin = { gameId: "", requestId: "", status: "idle", data: null, error: "" };
    requestGameData();
  } else if (!selectedId) {
    plugin = { gameId: "", requestId: "", status: "empty", data: null, error: "" };
    renderDetails();
  }
}

// A delayed response for a previous selection is ignored.
function applyGameData(data) {
  if (data.gameId !== selectedId || data.requestId !== plugin.requestId) return;
  plugin = { ...plugin, status: data.error ? "error" : "ready", data: data.data || null, error: data.error || "" };
  renderDetails();
}

// Big Picture -----------------------------------------------------------------
//
// The runtime supplies the controller/keyboard stream, the glyphs, the drawer,
// and the on-screen keyboard. This screen only decides where focus goes.

const bpNode = byId("bp");
const bpGames = byId("bp-games");
const bpHints = byId("bp-hints");
const bpOverlay = byId("bp-search-overlay");
const bpInput = byId("bp-input");

const controllerScheme = () => {
  const value = theme ? theme.preferences.get("controller", "xbox") : "xbox";
  return value === "playstation" ? "playstation" : "xbox";
};
const hintsVisible = () => (theme ? theme.preferences.get("hints", true) !== false : true);

const settings = runtime.settings.createSettings({
  root: byId("bp-settings-panel"),
  title: "Theme controls",
  description: "Choose the symbols shown in the navigation hints.",
  rows: () => [
    {
      type: "segmented",
      label: "Controls",
      icon: '<path d="M6.5 8h11l3 4v5h-4l-2-2h-5l-2 2h-4v-5l3-4Z"/>',
      value: controllerScheme(),
      choices: [
        { value: "xbox", label: "Xbox", note: "A · B · X · Y" },
        { value: "playstation", label: "PlayStation", note: "× · ○ · □ · △" },
      ],
      onChange(value) {
        theme.preferences.set("controller", value);
        runtime.glyphs.setScheme(value);
        renderHints();
      },
    },
    {
      type: "toggle",
      label: "Show navigation hints",
      icon: '<path d="M4 6h16v12H4z"/><path d="m10 9 5 3-5 3V9Z"/>',
      value: hintsVisible(),
      onChange(value) {
        theme.preferences.set("hints", value);
        renderHints();
      },
    },
    {
      type: "action",
      label: "Playnux settings",
      icon: '<circle cx="12" cy="12" r="4"/><path d="M12 3v2m0 14v2M3 12h2m14 0h2"/>',
      onClick: () => action("settings"),
    },
    {
      type: "action",
      label: "Exit Big Picture",
      icon: '<path d="M12 3v9m-5.2-6a8 8 0 1 0 10.4 0"/>',
      onClick: () => action("exitBigPicture"),
    },
  ],
});

const keyboard = runtime.keyboard.createKeyboard({
  root: byId("bp-keyboard"),
  input: bpInput,
  // The search controller owns the query and the results; the keyboard only
  // types into the field, and Enter folds the keys away without closing the
  // search.
  onChange() {
    renderBigPicture();
  },
  onSubmit() {
    bpSearch.submit();
  },
});

// The runtime owns the whole search flow: the query lives only while the
// overlay is open, Enter hides the keys and keeps the results, and closing the
// overlay clears the filter behind it.
const bpSearch = runtime.search.createSearch({
  overlay: bpOverlay,
  input: bpInput,
  keyboard,
  games: () => games,
  sort: "name",
  // Enter hands the pad to these cards: the results stay under the query.
  results: () => byId("bp-games"),
  onChange() {
    renderBigPicture();
  },
  returnFocus: () => byId("bp-search"),
});

function bpGamesList() {
  return bpSearch.results();
}

function renderHints() {
  bpHints.hidden = !hintsVisible();
  runtime.glyphs.render(bpHints, [
    { button: "accept", label: "Select" },
    { button: "back", label: "Back" },
    { button: "options", label: "Settings" },
    { button: "view", label: "Search" },
  ]);
}

function renderBigPicture() {
  const list = bpGamesList();
  const ids = new Set(list.map((game) => game.id));
  for (const [id, card] of bigPictureCards) {
    if (ids.has(id)) continue;
    card.remove();
    bigPictureCards.delete(id);
  }
  const cards = list.map((game) => {
    let card = bigPictureCards.get(game.id);
    if (!card) {
      card = button("", "bp-card", () => selectGame(card.dataset.id));
      card.dataset.id = game.id;
      const art = artwork(game.cover, runtime.data.initials(game.name), "card-art");
      const name = document.createElement("span");
      name.className = "card-name";
      card.append(art, name);
      bigPictureCards.set(game.id, card);
    }
    card.setAttribute("aria-pressed", String(game.id === selectedId));
    card.title = game.name;
    const oldArt = card.querySelector(".card-art");
    if (card.dataset.cover !== (game.cover || "")) {
      card.dataset.cover = game.cover || "";
      oldArt?.replaceWith(artwork(game.cover, runtime.data.initials(game.name), "card-art"));
    } else if (!oldArt) {
      card.insertBefore(artwork(game.cover, runtime.data.initials(game.name), "card-art"), card.firstChild);
    }
    card.querySelector(".card-name").textContent = game.name;
    return card;
  });
  if (cards.some((card, index) => bpGames.children[index] !== card)) {
    const focusedID = bpGames.contains(document.activeElement) ? document.activeElement.dataset.id : "";
    bpGames.replaceChildren(...cards);
    const target = focusedID && bpGames.querySelector(`[data-id="${CSS.escape(focusedID)}"]`)
      || bpGames.querySelector(`[data-id="${CSS.escape(selectedId)}"]`);
    target?.focus({ preventScroll: true });
  }
  renderHints();
}

function focusBpCard() {
  const card = bpGames.querySelector(`[data-id="${CSS.escape(selectedId)}"]`);
  card?.focus({ preventScroll: true });
  runtime.nav.reveal(card, "center");
}

function stepBp(direction) {
  const list = bpGamesList();
  const index = list.findIndex((game) => game.id === selectedId);
  const next = runtime.nav.stepGrid(index, list.length, runtime.nav.gridColumns(bpGames), direction);
  if (next < 0) return;
  if (list[next].id !== selectedId) selectGame(list[next].id);
  requestAnimationFrame(focusBpCard);
}

function handleBpAction(name) {
  if (settings.isOpen()) {
    settings.handleAction(name);
    return;
  }
  if (bpSearch.isOpen()) {
    bpSearch.handleAction(name);
    return;
  }
  if (name === "menu" || name === "options") {
    settings.open();
    return;
  }
  if (name === "cancel" || name === "back") {
    if (state.surface === "big-picture") action("exitBigPicture");
    return;
  }
  if (name === "view") {
    bpSearch.open();
    return;
  }
  if (name === "accept") {
    focusBpCard();
    return;
  }
  if (name === "left" || name === "right" || name === "up" || name === "down") stepBp(name);
}

runtime.input.createInput({
  isActive: () => state.surface === "big-picture",
  onAction: handleBpAction,
  onRepeat: handleBpAction,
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
byId("bp-search").addEventListener("click", () => bpSearch.open());
byId("bp-settings").addEventListener("click", () => settings.open());

let searchTimer = 0;
searchNode.addEventListener("input", () => {
  query = searchNode.value;
  window.clearTimeout(searchTimer);
  searchTimer = window.setTimeout(loadGames, 120);
});
searchNode.addEventListener("keydown", (event) => {
  if (event.key === "Escape") {
    searchNode.value = "";
    query = "";
    loadGames();
    searchNode.blur();
  }
});

// Big Picture reads the controller and the keyboard through the runtime, so
// this handler only serves the library view.
document.addEventListener("keydown", (event) => {
  const target = event.target;
  if (target instanceof HTMLElement && (target.tagName === "INPUT" || target.tagName === "TEXTAREA" || target.isContentEditable)) return;
  if (state.surface === "big-picture") return;
  if (event.key === "/") {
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

// The host is the source of truth. The runtime filters messages by channel,
// version, and frame; a response for a previous selection is discarded by the
// gameId/requestId check inside applyGameData.
theme = runtime.bridge.connect({
  // Big Picture provides its own Settings and Exit actions in the drawer.
  ownsBigPictureControls: true,
  onState: applyState,
  onGamesUpdated: mergeGames,
  onLibraryChanged: loadGames,
  onActionResult(result) {
    if (result.action !== "favorite" || result.ok) return;
    notice(result.error || "Could not update favorite status.");
  },
  onPreferences() {
    runtime.glyphs.setScheme(controllerScheme());
    renderHints();
  },
});

// The host waits for this message before revealing the frame. All listeners are
// attached above, so no first state message can be lost.
theme.ready();
