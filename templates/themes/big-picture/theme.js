// Minimal Big Picture.
//
// This is the smallest navigation a theme needs, and every moving part comes
// from the shared runtime:
//
//   bridge    the ready handshake and the public state
//   input     pad + keyboard merged into one action stream
//   nav       the grid walk and the scroll/focus helpers
//   glyphs    the footer hint row for the current controller
//   keyboard  the on-screen keyboard
//   search    open/filter/submit/close, with the query cleared on close
//
// The theme only decides which game is selected and what an action does.
// There is no framework, no build step, and no host DOM access.
const { bridge, data, glyphs, input, nav, search, keyboard } = window.PlaynuxTheme;
const byId = (id) => document.getElementById(id);

const gridNode = byId("grid");
const hintsNode = byId("hints");
const emptyNode = byId("empty");

let state = { surface: "big-picture", textScale: 1, busy: false };
let games = [];
let loaded = false;
let selectedId = "";
const cards = new Map();

const keys = keyboard.createKeyboard({
  root: byId("keyboard"),
  input: byId("field"),
  onChange: () => render(),
  onSubmit: () => bpSearch.submit(),
});

const bpSearch = search.createSearch({
  overlay: byId("overlay"),
  input: byId("field"),
  keyboard: keys,
  games: () => games,
  sort: "name",
  // Enter hands the pad to these cards: the results stay under the query.
  results: () => byId("grid"),
  onChange: () => render(),
  returnFocus: () => byId("search"),
});

/** results is the list on screen: the whole library, or the search matches. */
function results() {
  return bpSearch.results();
}

function selectedGame() {
  return games.find((game) => game.id === selectedId) ?? null;
}

function select(id) {
  if (!id || id === selectedId) return;
  selectedId = id;
  render();
  focusSelected();
}

function focusSelected() {
  const card = gridNode.querySelector(`[data-id="${CSS.escape(selectedId)}"]`);
  card?.focus({ preventScroll: true });
  nav.reveal(card, "center");
}

function card(game) {
  let node = cards.get(game.id);
  if (!node) {
    node = document.createElement("button");
    node.type = "button";
    node.className = "card";
    node.dataset.id = game.id;
    const art = document.createElement("span");
    art.className = "art";
    const name = document.createElement("span");
    name.className = "name";
    node.append(art, name);
    node.addEventListener("click", () => select(node.dataset.id));
    node.addEventListener("dblclick", () => primaryAction());
    cards.set(game.id, node);
  }
  node.title = game.name;
  const isSelected = game.id === selectedId;
  node.classList.toggle("selected", isSelected);
  node.setAttribute("aria-pressed", String(isSelected));

  // Artwork URLs come from the host: setArtwork sanitises them before they
  // reach a CSS url().
  const art = node.querySelector(".art");
  if (art.dataset.source !== game.cover) {
    art.dataset.source = game.cover || "";
    art.textContent = "";
    data.setArtwork(art, game.cover);
    if (!game.cover) art.textContent = data.initials(game.name);
  } else if (!game.cover && art.textContent !== data.initials(game.name)) art.textContent = data.initials(game.name);
  node.querySelector(".name").textContent = game.name;
  return node;
}

function render() {
  const list = results();
  if (!list.some((game) => game.id === selectedId)) selectedId = list[0]?.id ?? "";
  emptyNode.hidden = list.length !== 0;
  emptyNode.textContent = games.length === 0
    ? "The library is empty."
    : "No game matches this search.";
  const ids = new Set(list.map((game) => game.id));
  for (const [id, node] of cards) {
    if (ids.has(id)) continue;
    node.remove();
    cards.delete(id);
  }
  const nodes = list.map(card);
  if (nodes.some((node, index) => gridNode.children[index] !== node)) {
    const focusedID = gridNode.contains(document.activeElement) ? document.activeElement.dataset.id : "";
    gridNode.replaceChildren(...nodes);
    const target = focusedID && gridNode.querySelector(`[data-id="${CSS.escape(focusedID)}"]`)
      || gridNode.querySelector(`[data-id="${CSS.escape(selectedId)}"]`);
    target?.focus({ preventScroll: true });
  }
  glyphs.render(hintsNode, [
    { button: "accept", label: "Play" },
    { button: "back", label: "Back" },
    { button: "view", label: "Search" },
    { button: "options", label: "Settings" },
  ]);
}

// `capabilities` is a hint; the host validates the real action again. The
// launch is only sent when the game's capabilities allow it.
function primaryAction() {
  const game = selectedGame();
  if (!game || state.busy) return;
  const action = data.primaryActionOf(game);
  if (action) theme.action(action, game.id);
}

function step(direction) {
  const list = results();
  if (!list.length) return;
  const index = Math.max(0, list.findIndex((game) => game.id === selectedId));
  const next = nav.stepGrid(index, list.length, nav.gridColumns(gridNode), direction);
  if (next < 0) return;
  select(list[next].id);
}

function handleAction(name) {
  // The search overlay owns its keys while it is open.
  if (bpSearch.handleAction(name)) return;
  if (name === "view") {
    bpSearch.open();
    return;
  }
  if (name === "accept") {
    primaryAction();
    return;
  }
  if (name === "back" || name === "cancel") {
    theme.action("exitBigPicture");
    return;
  }
  if (name === "options" || name === "menu") {
    theme.action("settings");
    return;
  }
  if (name === "left" || name === "right" || name === "up" || name === "down") step(name);
}

input.createInput({
  onAction: handleAction,
  onRepeat: handleAction,
});

byId("search").addEventListener("click", () => bpSearch.open());
byId("settings").addEventListener("click", () => theme.action("settings"));

// The bridge validates the channel, the version, and the frame before it
// publishes anything. The host is the source of truth for the library.
function loadGames() {
  void theme.getGames({ sort: { field: "name", order: "asc" } })
    .then((page) => {
      games = page.items;
      loaded = true;
      if (!games.some((game) => game.id === selectedId)) selectedId = games[0]?.id ?? "";
      render();
    })
    .catch(() => render());
}

function mergeGames(updated) {
  if (updated.some((game) => game.hidden)) {
    loadGames();
    return;
  }
  const byID = new Map(updated.map((game) => [game.id, game]));
  if (updated.some((game) => {
    const previous = games.find((item) => item.id === game.id);
    return !previous || previous.name !== game.name;
  })) {
    loadGames();
    return;
  }
  games = games.map((game) => byID.get(game.id) ?? game);
  render();
}

const theme = bridge.connect({
  onState(next) {
    state = next;
    if (!loaded) loadGames();
    else render();
  },
  onGamesUpdated: mergeGames,
  onLibraryChanged: loadGames,
});

// The host waits for this message before revealing the frame, so every
// listener above is already attached.
theme.ready();
