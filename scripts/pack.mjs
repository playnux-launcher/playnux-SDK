#!/usr/bin/env node
// Validate a template, build dist/<id>-<version>.zip, and print the SHA-256 for
// the PR in Playnux-Catalog. If the folder has a go.mod, compile the .so before
// zipping; manifest-only and theme templates skip that step.

import { createHash } from "node:crypto";
import { execFileSync } from "node:child_process";
import { copyFileSync, existsSync, mkdirSync, readFileSync, rmSync, statSync } from "node:fs";
import * as path from "node:path";

const API_VERSION = 1;
const ID = /^[a-z0-9][a-z0-9._-]{1,63}$/;
const SEMVER = /^(0|[1-9][0-9]*)\.(0|[1-9][0-9]*)\.(0|[1-9][0-9]*)(?:-[0-9A-Za-z.-]+)?(?:\+[0-9A-Za-z.-]+)?$/;
const CAPABILITIES = new Set([
  "library", "launch", "install", "uninstall", "local_library", "emulators",
  "info", "artwork", "compatibility", "anti_cheat", "web_login", "filesystem",
]);
const SETTING_TYPES = new Set(["text", "textarea", "password", "number", "range", "boolean", "select", "path"]);
const ENTITIES = new Set(["game", "library", "plugin"]);
const VALUE_TYPES = new Set(["text", "long_text", "number", "score", "boolean", "date", "url", "list", "json"]);

function fail(message) {
  console.error(`✗ ${message}`);
  process.exit(1);
}

function validateManifest(dir) {
  const pluginFile = path.join(dir, "plugin.json");
  const themeFile = path.join(dir, "theme.json");
  const isTheme = existsSync(themeFile);
  const file = isTheme ? themeFile : pluginFile;
  if (!existsSync(file)) fail(`${dir}: plugin.json or theme.json not found`);

  let manifest;
  try {
    manifest = JSON.parse(readFileSync(file, "utf8"));
  } catch (error) {
    fail(`${file}: invalid JSON (${error.message})`);
  }

  if (typeof manifest.id !== "string" || !ID.test(manifest.id)) fail(`${file}: invalid id`);
  if (typeof manifest.name !== "string" || !manifest.name.trim()) fail(`${file}: name is required`);
  if (typeof manifest.version !== "string" || !SEMVER.test(manifest.version)) fail(`${file}: version must be exact SemVer`);
  if (!isTheme && manifest.apiVersion !== API_VERSION) fail(`${file}: apiVersion must be ${API_VERSION}`);

  const category = isTheme ? "theme" : manifest.kind === "store" ? "store" :
    manifest.kind === "metadata" ? "metadata" :
    manifest.kind === "compatibility" || manifest.kind === "utility" ? "misc" : "";
  if (!category) fail(`${file}: invalid kind (store, metadata, compatibility, or utility)`);

  if (isTheme) {
    if (!existsSync(path.join(dir, manifest.entry || "theme.css"))) fail(`${dir}: entry CSS not found`);
  } else {
    const capabilities = manifest.capabilities ?? [];
    if (!Array.isArray(capabilities)) fail(`${file}: capabilities must be a list`);
    for (const capability of capabilities) {
      if (!CAPABILITIES.has(capability)) fail(`${file}: unknown capability ${capability}`);
    }
    const settings = manifest.settings ?? [];
    if (!Array.isArray(settings)) fail(`${file}: settings must be a list`);
    const seen = new Set();
    for (const field of settings) {
      if (!field || typeof field.key !== "string" || seen.has(field.key)) fail(`${file}: invalid/duplicate setting`);
      seen.add(field.key);
      if (!SETTING_TYPES.has(field.type)) fail(`${file}: unknown setting type ${field.type}`);
      if (field.type === "select" && !Array.isArray(field.options)) fail(`${file}: ${field.key} requires options`);
      if (field.type === "range" && field.min >= field.max) fail(`${file}: ${field.key} requires min < max`);
    }
    const slots = new Set((manifest.slots ?? []).map((slot) => slot.id));
    for (const field of manifest.fields ?? []) {
      if (!ENTITIES.has(field.entity)) fail(`${file}: invalid entity ${field.entity}`);
      if (!VALUE_TYPES.has(field.type)) fail(`${file}: invalid value type ${field.type}`);
      if (field.slot && !slots.has(field.slot)) fail(`${file}: field ${field.key} points to undeclared slot ${field.slot}`);
    }
  }
  return { manifest, category, file: path.basename(file), isTheme };
}

function main() {
  const args = process.argv.slice(2);
  const checkOnly = args.includes("--check-only");
  const dir = path.resolve(args.find((arg) => !arg.startsWith("--")) || ".");
  if (!statSync(dir).isDirectory()) fail(`${dir}: not a folder`);

  const { manifest, category, file, isTheme } = validateManifest(dir);
  if (checkOnly) {
    console.log(`✓ ${manifest.id} ${manifest.version} (${category})`);
    return;
  }

  const dist = path.resolve("dist");
  mkdirSync(dist, { recursive: true });
  const name = `${manifest.id}-${manifest.version}.zip`;
  const output = path.join(dist, name);

  // A Go plugin becomes a .so loaded by Playnux. The package contains only the
  // manifest and plugin.so; the source code stays in the author's repository.
  if (!isTheme && existsSync(path.join(dir, "go.mod"))) {
    const stage = path.join(dist, `.stage-${manifest.id}-${manifest.version}`);
    rmSync(stage, { recursive: true, force: true });
    mkdirSync(stage, { recursive: true });
    console.log(`Compiling ${manifest.id}...`);
    execFileSync("go", ["build", "-buildmode=plugin", "-o", path.join(stage, "plugin.so"), "."], { cwd: dir, stdio: "inherit" });
    copyFileSync(path.join(dir, file), path.join(stage, file));
    if (existsSync(path.join(dir, "README.md"))) {
      copyFileSync(path.join(dir, "README.md"), path.join(stage, "README.md"));
    }
    execFileSync("zip", ["-qr", output, "."], { cwd: stage, stdio: "inherit" });
    rmSync(stage, { recursive: true, force: true });
  } else {
    execFileSync("zip", ["-qr", output, ".", "-x", "dist/*", "-x", ".git/*", "-x", "node_modules/*"], { cwd: dir, stdio: "inherit" });
  }
  const digest = createHash("sha256").update(readFileSync(output)).digest("hex");

  console.log("");
  console.log(`Package: ${path.relative(process.cwd(), output)}`);
  console.log(`Version: ${manifest.version}`);
  console.log(`SHA-256: ${digest}`);
  console.log("");
  console.log("Draft entry for registry.json (replace the URL with your Release):");
  console.log(JSON.stringify({
    id: manifest.id,
    name: manifest.name,
    category,
    version: manifest.version,
    downloadUrl: `https://github.com/YOUR-USER/YOUR-REPO/releases/download/v${manifest.version}/${name}`,
    sha256: digest,
    repository: "YOUR-USER/YOUR-REPO",
    description: manifest.description || "",
  }, null, 2));
  console.log("");
  console.log(`Packaged manifest: ${file}`);
}

main();
