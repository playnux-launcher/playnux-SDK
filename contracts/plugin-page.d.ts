/**
 * Typed browser bridge for Playnux plugin pages.
 *
 * The runtime is injected automatically into every served page. Add this file
 * to a TypeScript page project (for example via tsconfig `types`/`files` or a
 * triple-slash reference) to type `window.Playnux`.
 */
export interface PluginPageContext {
  pluginID: string;
  screenID: string;
  gameID: string;
  gameName: string;
}

export interface PluginGameData {
  name?: string;
  definition?: PluginDataField[];
  fields?: Record<string, unknown> | null;
  checkedAt?: string | null;
  expiresAt?: string | null;
}

export interface PluginDataField {
  key: string;
  label: string;
  entity: "game" | "library" | "plugin";
  type: string;
  slot?: string;
  priority?: number;
}

/** Full view returned by GetGameData; same structure as pluginapi.GameData. */
export interface GameData {
  game?: Record<string, unknown> | null;
  plugins?: Record<string, PluginGameData> | null;
}

/** Partial update passed to AddGameData; JSON null resets a field. */
export interface GameDataUpdate {
  fields?: Record<string, unknown> | null;
  expiresAt?: string | null;
  game?: Record<string, unknown> | null;
  plugins?: Record<string, PluginGameData> | null;
}

/** Saved launch configuration returned by GetGameLaunch (never starts a game). */
export interface GameLaunch {
  command: string;
  game?: Record<string, unknown> | null;
}

export interface GameLaunchUpdate {
  command?: string;
  game?: Record<string, unknown> | null;
}

export interface UIOption {
  id: string;
  title: string;
  thumbnail?: string;
  value?: unknown;
}

export interface PickOption {
  id?: string;
  title: string;
  subtitle?: string;
  thumbnail?: string;
  thumbnailUrl?: string;
  meta?: string;
  value?: unknown;
  [key: string]: unknown;
}

export interface ComponentOptions {
  className?: string;
  style?: string;
}

export interface ButtonOptions extends ComponentOptions {
  label: string;
  variant?: "primary" | "ghost" | "danger";
  type?: "button" | "submit" | "reset";
  title?: string;
  disabled?: boolean;
  onClick?: (event: MouseEvent) => void;
}

export interface FieldOptions extends ComponentOptions {
  label?: string;
  hint?: string;
  error?: string;
  forId?: string;
  control: HTMLElement;
}

export interface InputOptions extends ComponentOptions {
  type?: string;
  value?: string;
  placeholder?: string;
  name?: string;
  id?: string;
  disabled?: boolean;
  required?: boolean;
}

export interface SelectOptions extends ComponentOptions {
  options: Array<{ value: string; label: string }>;
  value?: string;
  name?: string;
  id?: string;
  disabled?: boolean;
}

export interface CheckboxOptions extends ComponentOptions {
  label: string;
  checked?: boolean;
  name?: string;
  id?: string;
  disabled?: boolean;
}

export interface CardOptions extends ComponentOptions {
  title?: string;
  subtitle?: string;
  body?: string | Node;
  image?: string;
  interactive?: boolean;
  selected?: boolean;
  onClick?: (event: MouseEvent) => void;
}

export interface ListOptions extends ComponentOptions {
  items: PickOption[];
  onSelect?: (item: PickOption, index: number) => void;
  selectedId?: string;
}

export interface PickOneOptions extends ComponentOptions {
  title?: string;
  options: PickOption[];
  cancelLabel?: string;
}

export interface PluginUiComponents {
  button(options: ButtonOptions): HTMLButtonElement;
  field(options: FieldOptions): HTMLElement;
  input(options?: InputOptions): HTMLInputElement;
  textarea(options?: InputOptions): HTMLTextAreaElement;
  select(options: SelectOptions): HTMLSelectElement;
  checkbox(options: CheckboxOptions): HTMLElement;
  card(options: CardOptions): HTMLElement;
  list(options: ListOptions): HTMLUListElement;
  pickOne<T extends PickOption>(options: PickOneOptions & { options: T[] }): Promise<T | null>;
}

export interface PluginSettings {
  configured: boolean;
  values?: Record<string, string>;
  saved?: Record<string, boolean>;
}

export interface PluginSettingsUpdate {
  values?: Record<string, string>;
  remove?: string[];
}

export interface PlaynuxPluginRuntime {
  context: PluginPageContext | null;
  language: string;
  translations: Record<string, string>;
  tokens: Record<string, string>;
  ui: PluginUiComponents;
  t(key: string, fallback?: string): string;
  run<T = unknown>(actionID: string, args?: unknown): Promise<T>;
  getGameData(gameID?: string): Promise<GameData>;
  addGameData(update: GameDataUpdate, gameID?: string): Promise<GameData>;
  getGameLaunch(gameID?: string): Promise<GameLaunch>;
  addGameLaunch(update: GameLaunchUpdate, gameID?: string): Promise<GameLaunch>;
  getPluginSettings(): Promise<PluginSettings>;
  addPluginSettings(update: PluginSettingsUpdate): Promise<void>;
  pickGameExecutable(): Promise<string>;
  pickDirectory(): Promise<string>;
  pickOne<T extends PickOption>(options: PickOneOptions & { options: T[] }): Promise<T | null>;
}

export type PlaynuxReadyEvent = CustomEvent<{
  context: PluginPageContext;
  language: string;
  translations: Record<string, string>;
  tokens: Record<string, string>;
}>;

export type PlaynuxContextEvent = CustomEvent<PluginPageContext | null>;

declare global {
  interface Window {
    Playnux: PlaynuxPluginRuntime;
  }
  interface WindowEventMap {
    "playnux-ready": PlaynuxReadyEvent;
    "playnux-context": PlaynuxContextEvent;
  }
}
