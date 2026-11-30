"use strict";

const { constants } = require("node:fs");
const fs = require("node:fs/promises");
const path = require("node:path");
const { createHash, randomUUID } = require("node:crypto");
const { TextDecoder } = require("node:util");
const vscode = require("vscode");
const { exportSchema } = require("./schema-export");
const { discoverSchemaRoots } = require("./schema-inventory");
const { createSchemaRetention } = require("./schema-retention");

const lockfile = ".terraform.lock.hcl";
const fingerprintKey = "prettiest_fingerprint";
const versionsKey = "prettiest_provider_versions";
const maxSchemaBytes = 128 << 20;
const maxLockBytes = 4 << 20;
const maxProviderEntries = 4096;
const maxProviderDepth = 12;
const maxObserved = 256;
const maxSelectedProviders = 32;
const inventoryLifetime = 10 * 60_000;
const retryDelay = 30_000;
const debounceDelay = 350;
const noVersions = Object.freeze({});

function digest(value) {
  return createHash("sha256").update(value).digest("hex");
}

function isSafeURI(uri) {
  if (uri.query || uri.fragment || !uri.path.startsWith("/") || uri.path.includes("\0")) return false;
  if (uri.scheme === "file" && process.platform === "win32" && uri.path.includes("\\")) return false;
  if (uri.scheme !== "file" || uri.authority) {
    if (uri.scheme !== "vscode-remote" || !uri.authority.startsWith("ssh-remote+") ||
        uri.authority.length === "ssh-remote+".length) return false;
  }
  return !uri.path.split("/").some(part => /^(?:\.\.?|\.env.*|\.aws|\.gcp|\.oci|\.config|\.ssh|secrets\.yaml)$/iu.test(part));
}

function contains(root, uri) {
  if (root.scheme !== uri.scheme || root.authority !== uri.authority) return false;
  const caseInsensitive = root.scheme === "file" && process.platform === "win32";
  const base = (caseInsensitive ? root.path.toLowerCase() : root.path).replace(/\/+$/u, "");
  const candidate = (caseInsensitive ? uri.path.toLowerCase() : uri.path).replace(/\/+$/u, "");
  return candidate === base || candidate.startsWith(base + "/");
}

function parent(uri) {
  let directory = path.posix.dirname(uri.path);
  if (uri.scheme === "file" && process.platform === "win32" && /^\/[a-z]:$/iu.test(directory)) directory += "/";
  return uri.with({ path: directory });
}

function missing(error) {
  return ["ENOENT", "ENOTDIR", "FileNotFound", "FileNotADirectory"].includes(error?.code);
}

async function optional(operation) {
  try {
    return await operation();
  } catch (error) {
    if (!missing(error)) throw error;
  }
}

async function stat(uri) {
  const { File, Directory, SymbolicLink, Unknown } = vscode.FileType;
  if (uri.scheme !== "file") return optional(() => vscode.workspace.fs.stat(uri));
  const entry = await optional(() => fs.lstat(uri.fsPath));
  if (!entry) return undefined;
  const isLink = entry.isSymbolicLink();
  let target = entry;
  if (isLink) {
    const actual = await optional(() => fs.realpath(uri.fsPath));
    target = actual && isSafeURI(vscode.Uri.file(actual)) ? await optional(() => fs.stat(actual)) : undefined;
  }
  const kind = target?.isDirectory() ? Directory : target?.isFile() ? File : Unknown;
  return {
    type: kind | (isLink ? SymbolicLink : 0), size: target?.size,
    ctime: target?.ctimeMs, mtime: target?.mtimeMs,
    identity: [entry.ino, entry.ctimeMs, target?.ino],
  };
}

async function markers(root) {
  const [lock, dotTerraform] = await Promise.all([
    stat(vscode.Uri.joinPath(root, lockfile)), stat(vscode.Uri.joinPath(root, ".terraform")),
  ]);
  const dataDirectory = !!(dotTerraform?.type & vscode.FileType.Directory);
  return { lock, dataDirectory, initialized: !!(lock?.type & vscode.FileType.File) || dataDirectory };
}

async function readLock(root, lock) {
  if (!lock) return undefined;
  if (lock.type !== vscode.FileType.File) throw new Error("The Terraform lockfile is not a regular file.");
  if (lock.size > maxLockBytes) throw new Error("The Terraform lockfile exceeds the schema refresh size limit.");
  const uri = vscode.Uri.joinPath(root, lockfile);
  const data = uri.scheme === "file" ? await readLocalFile(uri.fsPath, maxLockBytes) :
    await optional(() => vscode.workspace.fs.readFile(uri));
  if (!data || data.byteLength !== lock.size) throw new Error("The Terraform lockfile changed during the refresh.");
  return data;
}

async function fingerprint(root, marker, lockData, checkActive) {
  const hash = createHash("sha256");
  hash.update(JSON.stringify([marker.initialized, marker.dataDirectory, marker.lock?.type]));
  if (lockData) hash.update(lockData);

  if (!marker.dataDirectory) return hash.digest("hex");
  const providers = vscode.Uri.joinPath(root, ".terraform", "providers");
  const queue = [{ uri: providers, relative: "", depth: 0 }];
  for (let index = 0; index < queue.length;) {
    checkActive();
    const batch = queue.slice(index, index + 8);
    index += batch.length;
    const results = await Promise.all(batch.map(entry => stat(entry.uri)));
    for (const [offset, entry] of batch.entries()) {
      const info = results[offset];
      hash.update(JSON.stringify([entry.relative, info?.type, info?.size, info?.ctime, info?.mtime, info?.identity]));
      if (!(info?.type & vscode.FileType.Directory)) continue;
      const children = await optional(() => vscode.workspace.fs.readDirectory(entry.uri));
      if (!children) throw new Error("The Terraform provider directory changed during the refresh.");
      const names = children.map(([name]) => name).filter(name =>
        name && !name.startsWith(".") && !/[\/\\\0]/u.test(name) && name.toLowerCase() !== "secrets.yaml").sort();
      if (queue.length + names.length > maxProviderEntries || (names.length && entry.depth >= maxProviderDepth)) {
        throw new Error("Installed providers exceed the Terraform schema refresh scan limits.");
      }
      for (const name of names) {
        queue.push({ uri: vscode.Uri.joinPath(entry.uri, name), relative: `${entry.relative}/${name}`, depth: entry.depth + 1 });
      }
    }
  }
  return hash.digest("hex");
}

function parseSchema(buffer) {
  if (!Buffer.isBuffer(buffer) || buffer.byteLength > maxSchemaBytes) {
    throw new Error("Terraform provider schema exceeds the cache size limit.");
  }
  let schema;
  try {
    schema = JSON.parse(new TextDecoder("utf-8", { fatal: true, ignoreBOM: true }).decode(buffer));
  } catch {
    throw new Error("Terraform returned an invalid provider schema JSON document.");
  }
  if (!schema || typeof schema.format_version !== "string" || !/^1\.\d+$/.test(schema.format_version) ||
      (schema.provider_schemas !== undefined &&
       (!schema.provider_schemas || typeof schema.provider_schemas !== "object" || Array.isArray(schema.provider_schemas)))) {
    throw new Error("Terraform returned an unsupported provider schema format.");
  }
  return {
    fingerprint: schema[fingerprintKey], versions: schema[versionsKey],
    providers: schema.provider_schemas === undefined ? undefined : Object.keys(schema.provider_schemas),
  };
}

function versionMap(value) {
  return !!value && typeof value === "object" && !Array.isArray(value) &&
    Object.values(value).every(version => typeof version === "string" && version.length > 0);
}

async function readLocalFile(file, limit, tail = limit) {
  // lstat also rejects links on platforms without O_NOFOLLOW.
  const entry = await optional(() => fs.lstat(file));
  if (!entry?.isFile() || entry.size > limit) return undefined;
  const flags = constants.O_RDONLY | (constants.O_NOFOLLOW || 0) | (constants.O_NONBLOCK || 0);
  const fd = await optional(() => fs.open(file, flags));
  if (!fd) return undefined;
  try {
    const current = await fd.stat();
    if (!current.isFile() || current.size > limit) return undefined;
    const start = Math.max(0, current.size - tail);
    const data = Buffer.allocUnsafe(current.size - start + 1);
    let offset = 0;
    while (offset < data.length) {
      const { bytesRead } = await fd.read(data, offset, data.length - offset, start + offset);
      if (!bytesRead) break;
      offset += bytesRead;
    }
    return offset === current.size - start ? data.subarray(0, offset) : undefined;
  } finally {
    await fd.close();
  }
}

async function readMetadata(file) {
  const prefix = `,"${fingerprintKey}":`;
  let data = await readLocalFile(file, maxSchemaBytes, 32 << 10);
  let start = data?.lastIndexOf(prefix) ?? -1;
  if (start < 0 && data?.length === (32 << 10)) {
    data = await readLocalFile(file, maxSchemaBytes, maxLockBytes + 256);
    start = data?.lastIndexOf(prefix) ?? -1;
  }
  if (start < 0) return;
  let metadata;
  try {
    metadata = JSON.parse(`{${data.subarray(start + 1).toString("utf8")}`);
  } catch {
    throw new Error("The Terraform schema cache contains invalid metadata.");
  }
  if (typeof metadata[fingerprintKey] !== "string" || !/^[0-9a-f]{64}$/u.test(metadata[fingerprintKey])) return;
  return { fingerprint: metadata[fingerprintKey], versions: versionMap(metadata[versionsKey]) ? metadata[versionsKey] : undefined };
}

async function cacheIdentity(directory, file) {
  const base = await optional(() => fs.lstat(directory));
  if (!base?.isDirectory()) return undefined;
  const entry = await optional(() => fs.lstat(file));
  return entry?.isFile() && entry.size <= maxSchemaBytes
    ? `${entry.ino}:${entry.ctimeMs}:${entry.mtimeMs}:${entry.size}` : undefined;
}

async function cacheNames(directory) {
  if (!(await optional(() => fs.lstat(directory)))?.isDirectory()) return new Set();
  const entries = await optional(() => fs.readdir(directory, { withFileTypes: true }));
  return new Set((entries ?? []).filter(entry => entry.isFile() && /^[0-9a-f]{64}\.json$/u.test(entry.name))
    .map(entry => entry.name));
}

async function writeCache(directory, file, buffers, checkActive, retention) {
  await fs.mkdir(directory, { recursive: true, mode: 0o700 });
  if (!(await fs.lstat(directory)).isDirectory()) throw new Error("Terraform schema storage is unavailable.");
  const temporary = path.join(directory, `${randomUUID()}.tmp`);
  await retention.acquire(temporary);
  try {
    const fd = await fs.open(temporary, "wx", 0o600);
    try {
      try {
        for (const buffer of buffers) await fd.writeFile(buffer);
      } finally {
        await fd.close();
      }
      await retention.replace(temporary, file, checkActive);
    } finally {
      await fs.rm(temporary, { force: true });
    }
  } finally {
    await retention.release(temporary);
  }
}

function createSchemaCache(context, output, onCache, lockVersions) {
  const directory = path.resolve(context.globalStorageUri.fsPath, "terraform-schemas-v1");
  const states = new Map();
  const releasing = new Map();
  const observed = new Map();
  const sourceOwners = new Map();
  const selections = new Map();
  const inventories = new Map();
  const notifications = new Map();
  const dirty = new Set();
  const scheduled = new Set();
  const jobs = [];
  const running = new Set();
  let disposed = false;
  let starting = true;
  let draining;
  let timer;
  let cleanup;
  const reported = new Map();
  const retention = createSchemaRetention(directory, report);

  function prune() {
    if (!starting && !disposed) void retention.prune().catch(report);
  }

  function report(error) {
    if (disposed || !vscode.workspace.isTrusted) return;
    const message = error?.message || "Schema refresh failed.";
    const now = Date.now();
    if (now - (reported.get(message) || 0) < retryDelay) return;
    reported.set(message, now);
    if (reported.size > 32) reported.delete(reported.keys().next().value);
    output.appendLine(`[Prettiest Terraform schema] ${message}`);
  }

  function pump() {
    while (!disposed && running.size < 2 && jobs.length) {
      const priority = jobs.findIndex(job => job.priority());
      const [{ action, resolve, reject }] = jobs.splice(Math.max(0, priority), 1);
      const task = Promise.resolve().then(action).then(resolve, reject);
      running.add(task);
      void task.then(() => { running.delete(task); pump(); });
    }
  }

  function enqueue(action, priority = () => true) {
    if (disposed) return Promise.reject(new Error("Terraform schema cache is closed."));
    return new Promise((resolve, reject) => { jobs.push({ action, priority, resolve, reject }); pump(); });
  }

  function workspace(uri) {
    if (disposed || !vscode.workspace.isTrusted || !uri || !isSafeURI(uri)) return undefined;
    const folder = vscode.workspace.getWorkspaceFolder(uri);
    return folder && contains(folder.uri, uri) ? folder.uri : undefined;
  }

  function sourceDirectory(uri) {
    if (uri && /\.tf(?:vars)?(?:\.json)?$/u.test(uri.path) && workspace(uri)) return parent(uri);
  }

  function checkActive(uri, folder) {
    if (workspace(uri)?.toString() !== folder.toString()) throw new Error("The trusted Terraform workspace changed during the refresh.");
  }

  async function checkRoot(root, folder) {
    checkActive(root, folder);
    if (root.scheme === "file") {
      const [actualRoot, actualFolder] = await Promise.all([
        optional(() => fs.realpath(root.fsPath)), optional(() => fs.realpath(folder.fsPath)),
      ]);
      if (!actualRoot || !actualFolder) return false;
      if (isSafeURI(vscode.Uri.file(actualRoot)) && contains(vscode.Uri.file(actualFolder), vscode.Uri.file(actualRoot))) return true;
    } else {
      for (let candidate = root; !contains(candidate, folder); candidate = parent(candidate)) {
        const info = await stat(candidate);
        if (!info) return false;
        if (info.type !== vscode.FileType.Directory) throw new Error("The Terraform module path contains a symbolic link.");
      }
      return true;
    }
    throw new Error("The Terraform module resolves outside the trusted workspace.");
  }

  function sameFolder(uri, folder) {
    return workspace(uri)?.toString() === folder.toString();
  }

  function observedIn(folder) {
    return [...observed.values()].some(source => sameFolder(source, folder));
  }

  async function initializedAt(source, folder) {
    return (await checkRoot(source, folder)) && (await markers(source)).initialized;
  }

  function inventoryFor(folder) {
    const key = folder.toString();
    const current = inventories.get(key);
    if (current && (current.pending || (!current.invalidated && current.until >= Date.now()))) return current.task;
    const entry = { pending: true, roots: current?.roots };
    entry.task = enqueue(() => discoverSchemaRoots(folder, () => checkActive(folder, folder))).then(async inventory => {
      if (inventories.get(key) !== entry || !observedIn(folder)) return undefined;
      entry.until = Date.now() + inventoryLifetime;
      entry.inventory = inventory;
      entry.roots = new Set(inventory.roots.filter(root => sameFolder(root, folder)).map(root => root.toString()));
      if (inventory.incomplete) {
        const reasons = inventory.incompleteReasons?.join(", ");
        report(new Error(`Terraform schema discovery could not check every root in the workspace${reasons ? ` (${reasons})` : ""}.`));
      }
      await rescanPool(folder, entry);
      return entry.invalidated ? { ...inventory, incomplete: true } : inventory;
    }).catch(error => {
      if (inventories.get(key) === entry) inventories.delete(key);
      throw error;
    }).finally(() => {
      entry.pending = false;
    });
    inventories.set(key, entry);
    return entry.task;
  }

  function invalidateInventory(folder) {
    const entry = inventories.get(folder.toString());
    if (entry) entry.invalidated = true;
  }

  async function rescanPool(folder, entry) {
    if (!entry?.inventory) return;
    const filenames = await cacheNames(directory);
    if (inventories.get(folder.toString()) === entry && observedIn(folder)) syncPool(folder, entry.inventory, filenames);
  }

  function stateFor(root, folder) {
    const key = root.toString();
    if (!states.has(key)) states.set(key, {
      root, folder, file: path.join(directory, `${digest(key)}.json`), predecessor: releasing.get(key),
      inPool: inventories.get(folder.toString())?.roots?.has(key), owners: new Set(), uses: new Set(),
      revision: 0, lockRevision: 0, retryAt: 0,
    });
    return states.get(key);
  }

  function forget(state) {
    const key = state.root.toString();
    states.delete(key);
    scheduled.delete(state);
    state.cancellation?.cancel();
    for (const selection of state.uses) removeSelection(selection);
    const unbind = notify(state.root).catch(report);
    const previous = releasing.get(key);
    const task = Promise.allSettled([previous, state.job, state.pin, unbind]).then(async () => {
      if (state.pinned) await retention.release(state.file);
    }).catch(report).finally(() => {
      if (releasing.get(key) === task) releasing.delete(key);
      if (!disposed) prune();
    });
    releasing.set(key, task);
  }

  function forgetUnused(state) {
    if (state.owners.size || state.uses.size) return;
    state.cancellation?.cancel();
    if (!state.inPool) forget(state);
    else if (state.pin) void refreshState(state).catch(report);
  }

  function syncPool(folder, inventory, filenames = new Set()) {
    const key = folder.toString();
    const retained = new Set();
    const candidates = new Set(inventory?.exportCandidates.map(root => root.toString()));
    for (const root of inventory?.roots ?? []) {
      if (!sameFolder(root, folder)) continue;
      const rootKey = root.toString();
      if (states.has(rootKey) || candidates.has(rootKey) || filenames.has(`${digest(rootKey)}.json`)) retained.add(stateFor(root, folder));
    }
    for (const state of states.values()) {
      if (state.folder.toString() !== key) continue;
      state.inPool = retained.has(state);
      state.exportCandidate = state.inPool && candidates.has(state.root.toString());
      forgetUnused(state);
      if (!state.inPool && state.uses.size) void refreshState(state).catch(report);
    }
    for (const state of retained) if (!state.owners.size) void refreshState(state).catch(report);
  }

  function dropUnusedInventory(folder) {
    if (!folder || observedIn(folder)) return;
    inventories.delete(folder.toString());
    syncPool(folder);
  }

  function ensurePin(state) {
    if (!state.pin) {
      state.pin = Promise.resolve(state.predecessor).then(async () => {
        if (disposed || states.get(state.root.toString()) !== state) throw new Error("The Terraform project was closed.");
        await retention.acquire(state.file);
        state.pinned = true;
      }).catch(error => {
        state.pin = undefined;
        throw error;
      });
    }
    return state.pin;
  }

  function assignSource(source, folder, direct, callers, incomplete = false) {
    const key = source.toString();
    const previous = sourceOwners.get(key);
    const exactRoots = direct ? [source] : !incomplete && callers.length === 1 ? callers : [];
    const owned = new Set(exactRoots.map(root => stateFor(root, folder)));
    const placeholder = [];
    for (const state of owned) {
      state.owners.add(key);
      if (state.binding == null) {
        state.binding = "";
        state.wanted = null;
        placeholder.push(state.root);
      }
    }
    sourceOwners.set(key, { folder, direct, callers: incomplete ? [] : callers, owned });
    for (const state of previous?.owned ?? []) {
      if (owned.has(state)) continue;
      state.owners.delete(key);
      forgetUnused(state);
    }
    for (const root of placeholder) void notify(root).catch(report);
    void notify(source).catch(report);
    return owned;
  }

  function dropSource(source) {
    const key = source.toString();
    const owner = sourceOwners.get(key);
    sourceOwners.delete(key);
    observed.delete(key);
    dirty.delete(key);
    for (const selection of selections.get(key)?.values() ?? []) {
      removeSelection(selection);
      forgetUnused(selection.state);
    }
    for (const state of owner?.owned ?? []) {
      state.owners.delete(key);
      forgetUnused(state);
    }
    void notify(source).catch(report);
    dropUnusedInventory(owner?.folder ?? workspace(source));
  }

  function removeSelection(selection) {
    const { source, provider, state } = selection;
    const selected = selections.get(source);
    if (selected?.get(provider) === selection) selected.delete(provider);
    if (!selected?.size) selections.delete(source);
    state.uses.delete(selection);
  }

  function use(uri, root, provider, version, needsExport) {
    const source = sourceDirectory(uri);
    const key = source?.toString();
    const state = root && states.get(root.toString());
    if (!key || !observed.has(key) || !state || !sameFolder(source, state.folder) || !sameFolder(root, state.folder) ||
        typeof provider !== "string" || typeof version !== "string" || !version || state.wanted?.[provider] !== version ||
        (needsExport && !state.canExport)) return;
    const previous = selections.get(key)?.get(provider);
    if (previous?.state === state && previous.version === version) {
      if (needsExport && Date.now() >= previous.retryAt) {
        previous.pending = true;
        previous.retryAt = Date.now() + retryDelay;
        void refreshState(state).catch(report);
      } else if (!needsExport) {
        previous.pending = false;
      }
      return;
    }
    if (previous) {
      removeSelection(previous);
      if (previous.state !== state) forgetUnused(previous.state);
    }
    if (!selections.has(key)) selections.set(key, new Map());
    const selected = selections.get(key);
    const selection = { source: key, provider, state, version, pending: needsExport, retryAt: needsExport ? Date.now() + retryDelay : 0 };
    selected.set(provider, selection);
    state.uses.add(selection);
    if (selected.size > maxSelectedProviders) {
      const oldest = selected.values().next().value;
      removeSelection(oldest);
      forgetUnused(oldest.state);
    }
    if (needsExport || !state.pinned) void refreshState(state).catch(report);
  }

  function notify(uri, replay = false) {
    const key = uri.toString();
    const source = sourceOwners.get(key);
    const state = states.get(key);
    const callers = source && !source.direct ? source.callers : undefined;
    const file = callers ? undefined : state?.binding ?? null;
    const wanted = file != null ? state.wanted : undefined;
    const exported = file ? state.exported : undefined;
    const canExport = file != null && !!state.canExport;
    const previous = notifications.get(key);
    if (!previous && file === null) return Promise.resolve();
    if (!replay && previous?.file === file && previous?.wanted === wanted && previous?.exported === exported && previous?.canExport === canExport &&
        previous?.identity === state?.identity && previous?.callers?.length === callers?.length &&
        previous?.callers?.every((root, index) => root.toString() === callers[index].toString()) !== false) {
      return previous.promise;
    }
    const notice = { uri, file, wanted, exported, callers, canExport, identity: state?.identity };
    notifications.set(key, notice);
    notice.promise = Promise.resolve(previous?.promise).catch(() => {}).then(() => {
      if (disposed || notifications.get(key) !== notice || (file !== null && !workspace(uri))) return;
      return onCache(uri, file, callers, wanted, exported, canExport);
    }).catch(error => {
      if (notifications.get(key) === notice) notifications.delete(key);
      throw error;
    }).finally(() => {
      if (file === null && notifications.get(key) === notice) notifications.delete(key);
    });
    return notice.promise;
  }

  function publish(state, file) {
    if (states.get(state.root.toString()) !== state) return Promise.resolve();
    state.binding = file;
    return notify(state.root);
  }

  async function wantedVersions(state, lockData) {
    if (!lockData) return noVersions;
    const identity = digest(lockData);
    if (state.lockIdentity === identity) return state.lockVersions;
    let source;
    try {
      source = new TextDecoder("utf-8", { fatal: true }).decode(lockData);
    } catch {
      throw new Error("The Terraform lockfile is not valid UTF-8.");
    }
    const versions = await lockVersions(source);
    if (!versionMap(versions)) throw new Error("The Terraform lockfile’s provider versions could not be read.");
    state.lockIdentity = identity;
    state.lockVersions = versions;
    return versions;
  }

  async function loadMetadata(state, identity) {
    if (state.identity === identity) return;
    state.identity = undefined;
    state.fingerprint = undefined;
    state.exported = undefined;
    if (!identity) return;
    try {
      const metadata = await readMetadata(state.file);
      if (await cacheIdentity(directory, state.file) !== identity) {
        throw new Error("The Terraform schema cache changed while it was being read.");
      }
      state.fingerprint = metadata?.fingerprint;
      state.exported = metadata?.versions;
      state.identity = identity;
    } catch (error) {
      report(error);
    }
  }

  async function updateLock(state, marker, generation) {
    try {
      const data = await readLock(state.root, marker.lock);
      const wanted = await wantedVersions(state, data);
      if (state.lockRevision !== generation) throw new Error("The Terraform lockfile changed during the refresh.");
      state.wanted = wanted;
      for (const selection of state.uses) {
        if (wanted[selection.provider] !== selection.version) removeSelection(selection);
      }
      return data;
    } catch (error) {
      state.wanted = null;
      await publish(state, "");
      throw error;
    }
  }

  async function releaseUnusedPin(state, force) {
    if (state.owners.size || state.uses.size || force || !state.pinned) return;
    await retention.release(state.file);
    state.pinned = false;
    state.pin = undefined;
  }

  async function unbind(state) {
    state.canExport = false;
    for (const selection of state.uses) removeSelection(selection);
    await publish(state, null);
    await releaseUnusedPin(state, false);
  }

  async function runExport(state, fingerprint) {
    const cancellation = new vscode.CancellationTokenSource();
    state.cancellation = cancellation;
    try {
      const data = await exportSchema(state.root, cancellation.token);
      const schema = parseSchema(data);
      if (schema.fingerprint !== undefined || schema.versions !== undefined) {
        throw new Error("Terraform returned a reserved provider schema field.");
      }
      return { data, providers: schema.providers };
    } catch (error) {
      if (!cancellation.token.isCancellationRequested) state.attempt = { fingerprint, retryAt: Date.now() + retryDelay };
      throw error;
    } finally {
      state.cancellation = undefined;
      cancellation.dispose();
    }
  }

  async function exportAvailable(state, marker, auto) {
    const wanted = Object.entries(state.wanted ?? noVersions);
    if (!auto || !marker.dataDirectory || Date.now() < state.retryAt || !wanted.length || wanted.length > maxProviderEntries) return false;
    const providers = vscode.Uri.joinPath(state.root, ".terraform", "providers");
    for (let index = 0; index < wanted.length; index += 8) {
      checkActive(state.root, state.folder);
      const available = await Promise.all(wanted.slice(index, index + 8).map(async ([provider, version]) => {
        const parts = provider.split("/");
        if (parts.length !== 3 || parts.some(part => !/^[a-z0-9][a-z0-9._-]*$/u.test(part)) ||
            !/^\d[0-9A-Za-z.+-]*$/u.test(version)) return false;
        const packageDir = vscode.Uri.joinPath(providers, ...parts, version);
        if (!isSafeURI(packageDir) || !((await stat(packageDir))?.type & vscode.FileType.Directory)) return false;
        const platforms = await optional(() => vscode.workspace.fs.readDirectory(packageDir));
        const executable = `terraform-provider-${parts[2]}`;
        for (const [name, type] of platforms?.slice(0, 32) ?? []) {
          if (!(type & vscode.FileType.Directory) || !/^[a-z0-9]+_[a-z0-9]+$/u.test(name)) continue;
          const platform = vscode.Uri.joinPath(packageDir, name);
          if (!((await stat(platform))?.type & vscode.FileType.Directory)) continue;
          const files = await optional(() => vscode.workspace.fs.readDirectory(platform));
          if (files?.some(([filename, kind]) => !!(kind & vscode.FileType.File) &&
              (filename === executable || filename.startsWith(`${executable}_`) || filename.startsWith(`${executable}.`)))) return true;
        }
        return false;
      }));
      if (available.some(value => !value)) return false;
    }
    return true;
  }

  async function reconcile(state, force) {
    const { root, folder, file } = state;
    const check = () => {
      checkActive(root, folder);
      if (states.get(root.toString()) !== state) throw new Error("The Terraform schema refresh was superseded.");
    };
    check();
    const initialIdentity = await cacheIdentity(directory, file);
    await releaseUnusedPin(state, force);
    if (!initialIdentity && !state.owners.size && !state.uses.size && !state.exportCandidate && !force) {
      await loadMetadata(state, undefined);
      await unbind(state);
      return;
    }
    let rootExists;
    try {
      rootExists = await checkRoot(root, folder);
    } catch (error) {
      await unbind(state);
      throw error;
    }
    if (!rootExists) {
      await unbind(state);
      if (force) throw new Error("The Terraform module directory is missing.");
      return;
    }

    let revision = state.revision;
    const lockRevision = state.lockRevision;
    let marker = await markers(root);
    if (!marker.initialized) {
      state.attempt = undefined;
      await unbind(state);
      if (force) throw new Error("The Terraform project is no longer initialized.");
      return;
    }
    check();
    let lockData = await updateLock(state, marker, lockRevision);
    await releaseUnusedPin(state, force);
    if (initialIdentity && (state.owners.size || state.uses.size || force)) await ensurePin(state);
    await loadMetadata(state, initialIdentity);
    check();
    const auto = vscode.workspace.getConfiguration("prettiest.terraform", root).get("autoRefreshProviderSchemas", true);
    state.canExport = await exportAvailable(state, marker, auto);
    await publish(state, state.fingerprint ? file : "");

    const pending = [...state.uses].filter(selection => selection.pending);
    for (const selection of pending) selection.pending = false;
    if (!force && (!auto || (!state.owners.size && !(pending.length && state.canExport)))) return;
    const requested = () => force || state.owners.size || pending.some(selection => state.uses.has(selection));
    await ensurePin(state);
    let before = await fingerprint(root, marker, lockData, check);
    if (!force && !pending.length && state.exported && state.fingerprint === before) return;
    if (!force && state.attempt?.fingerprint === before && Date.now() < state.attempt.retryAt) return;
    for (let attempt = 0; attempt < 2; attempt++) {
      check();
      if (!requested()) return;
      const { data, providers } = await runExport(state, before);
      check();
      if (!(await checkRoot(root, folder))) {
        await unbind(state);
        if (force) throw new Error("The Terraform module directory was removed during the refresh.");
        return;
      }
      const afterRevision = state.revision;
      const afterLockRevision = state.lockRevision;
      marker = await markers(root);
      lockData = await updateLock(state, marker, afterLockRevision);
      await publish(state, state.fingerprint ? file : "");
      if (!requested()) return;
      const after = await fingerprint(root, marker, lockData, check);
      if (after === before && state.revision === revision) {
        // Append the witness from the stable lock snapshot without re-encoding
        // the provider document. The lockfile itself stays in the workspace.
        const document = data.subarray(0, data.lastIndexOf(0x7d));
        const exported = Object.fromEntries((providers ?? []).filter(provider => Object.hasOwn(state.wanted, provider))
          .map(provider => [provider, state.wanted[provider]]));
        const metadata = Buffer.from(`,${providers ? "" : '"provider_schemas":{},'}"${fingerprintKey}":"${after}","${versionsKey}":${JSON.stringify(exported)}}`);
        if (document.length + metadata.length > maxSchemaBytes || metadata.length > maxLockBytes + 256) {
          throw new Error("Terraform provider schema exceeds the cache size limit.");
        }
        await writeCache(directory, file, [document, metadata], () => {
          check();
          if (!requested()) throw new Error("The Terraform schema refresh is no longer needed.");
          if (state.revision !== revision) throw new Error("Installed Terraform providers changed while saving the schema. A refresh will recheck them.");
        }, retention);
        prune();
        await loadMetadata(state, await cacheIdentity(directory, file));
        check();
        if (!state.fingerprint) throw new Error("The Terraform schema cache disappeared during the refresh.");
        state.attempt = undefined;
        state.retryAt = Object.keys(state.wanted ?? noVersions).some(provider => !state.exported?.[provider]) ? Date.now() + retryDelay : 0;
        state.canExport = await exportAvailable(state, marker, auto);
        await publish(state, file);
        await releaseUnusedPin(state, force);
        return;
      }
      if (!marker.initialized) {
        await unbind(state);
        if (force) throw new Error("The Terraform project was uninitialized during the schema export.");
        return;
      }
      before = after;
      revision = afterRevision;
    }
    throw new Error("Installed Terraform providers changed during the schema export. Refresh the schema again when installation finishes.");
  }

  function refreshState(state, force = false) {
    if (state.pending) {
      state.pending.force ||= force;
      return state.pending.promise;
    }
    const request = { force };
    const previous = state.job?.catch(() => {});
    state.pending = request;
    request.promise = Promise.resolve(previous).then(() => enqueue(async () => {
      state.pending = undefined;
      if (states.get(state.root.toString()) !== state) {
        if (request.force) throw new Error("The Terraform project was closed.");
        return;
      }
      try {
        await reconcile(state, request.force);
      } catch (error) {
        if (states.get(state.root.toString()) === state && (state.canExport || state.attempt)) {
          state.canExport = false;
          state.retryAt = Date.now() + retryDelay;
          if (state.binding != null) await publish(state, state.binding);
        }
        throw error;
      } finally {
        await releaseUnusedPin(state, false);
      }
    }, () => request.force || state.owners.size > 0 || state.uses.size > 0));
    state.job = request.promise;
    return request.promise;
  }

  function callersFor(source, folder, inventory) {
    return (inventory?.callers.get(source.toString()) ?? []).filter(root =>
      root.toString() !== source.toString() && sameFolder(root, folder));
  }

  async function reconcileSource(key) {
    const source = observed.get(key);
    const folder = workspace(source);
    if (!folder) return;
    const active = () => observed.has(key) && sameFolder(source, folder);
    const watch = states => { for (const state of states) void refreshState(state).catch(report); };
    try {
      const initialized = await enqueue(() => initializedAt(source, folder));
      if (!active()) return;
      if (initialized) watch(assignSource(source, folder, true, []));
      const inventory = await inventoryFor(folder);
      if (!active() || initialized || !inventory) return;
      const callers = callersFor(source, folder, inventory);
      watch(assignSource(source, folder, false, callers, inventory.incomplete));
    } catch (error) {
      report(error);
    }
  }

  function drain() {
    if (disposed || draining) return draining;
    const sources = [...dirty];
    dirty.clear();
    const roots = [...scheduled];
    scheduled.clear();
    for (const state of roots) void refreshState(state).catch(report);
    draining = Promise.all(sources.map(reconcileSource)).finally(() => {
      draining = undefined;
      if (!disposed && (dirty.size || scheduled.size)) arm();
    });
    return draining;
  }

  function arm() {
    clearTimeout(timer);
    timer = setTimeout(drain, debounceDelay);
  }

  function observe(uri) {
    const source = sourceDirectory(uri);
    if (!source) return;
    const key = source.toString();
    observed.delete(key);
    observed.set(key, source);
    if (observed.size > maxObserved) dropSource(observed.values().next().value);
    const folder = workspace(source);
    for (const state of states.values()) {
      if (!state.canExport && state.retryAt && state.retryAt <= Date.now() && sameFolder(state.root, folder)) scheduled.add(state);
    }
    dirty.add(key);
    arm();
  }

  function changed(uri) {
    const folder = workspace(uri);
    if (!folder) return;
    const providerPart = "/.terraform/providers";
    const index = uri.path.lastIndexOf(providerPart);
    const providerChange = index >= 0 && /^(?:\/|$)/u.test(uri.path.slice(index + providerPart.length));
    const manifestChange = uri.path.endsWith("/.terraform/modules/modules.json");
    let root;
    if (providerChange || manifestChange) {
      const boundary = providerChange ? index : uri.path.lastIndexOf("/.terraform/modules/modules.json");
      const rootPath = uri.path.slice(0, boundary) || "/";
      root = uri.with({ path: uri.scheme === "file" && /^\/[a-z]:$/iu.test(rootPath) ? rootPath + "/" : rootPath });
    } else {
      root = parent(uri);
    }
    const state = states.get(root.toString());
    if (state) {
      state.revision++;
      state.retryAt = 0;
      if (uri.path.endsWith("/" + lockfile)) {
        state.lockRevision++;
        state.wanted = null;
        if (state.binding != null) void notify(root).catch(report);
      }
      scheduled.add(state);
    }
    if (!providerChange) {
      invalidateInventory(folder);
      for (const [key, source] of observed) if (sameFolder(source, folder)) dirty.add(key);
    }
    if (dirty.size || scheduled.size) arm();
  }

  const subscriptions = [
    vscode.workspace.onDidChangeConfiguration(event => {
      for (const state of states.values()) {
        if (!event.affectsConfiguration("prettiest.terraform.autoRefreshProviderSchemas", state.root)) continue;
        state.retryAt = 0;
        scheduled.add(state);
      }
      if (scheduled.size) arm();
    }),
    vscode.workspace.onDidCloseTextDocument(document => {
      const source = sourceDirectory(document.uri);
      const key = source?.toString();
      if (!key || vscode.workspace.textDocuments.some(other => other !== document && !other.isClosed &&
          sourceDirectory(other.uri)?.toString() === key)) return;
      dropSource(source);
    }),
    vscode.window.onDidChangeWindowState(({ focused }) => {
      if (!focused || !vscode.workspace.isTrusted) return;
      const folders = new Map();
      for (const { document } of vscode.window.visibleTextEditors) {
        const source = sourceDirectory(document.uri);
        if (source && observed.has(source.toString())) {
          const folder = workspace(source);
          folders.set(folder.toString(), folder);
          observe(document.uri);
        }
      }
      for (const [key, folder] of folders) {
        const entry = inventories.get(key);
        if (entry && !entry.pending && !entry.invalidated && entry.until >= Date.now()) void rescanPool(folder, entry).catch(report);
      }
    }),
    vscode.workspace.onDidChangeWorkspaceFolders(() => {
      inventories.clear();
      for (const [key, source] of [...observed]) {
        const folder = workspace(source);
        const prior = sourceOwners.get(key);
        if (!folder || (prior && prior.folder.toString() !== folder.toString())) dropSource(source);
        if (folder) {
          observed.set(key, source);
          dirty.add(key);
        }
      }
      for (const state of states.values()) {
        if (!sameFolder(state.root, state.folder)) forget(state);
      }
      if (dirty.size) arm();
    }),
  ];
  for (const pattern of ["**/.terraform.lock.hcl", "**/.terraform", "**/.terraform/providers", "**/.terraform/providers/**", "**/.terraform/modules/modules.json"]) {
    const watcher = vscode.workspace.createFileSystemWatcher(pattern);
    subscriptions.push(watcher, watcher.onDidCreate(changed), watcher.onDidChange(changed), watcher.onDidDelete(changed));
  }

  return {
    directory,
    observe,
    use,
    async start() {
      clearTimeout(timer);
      try {
        await drain();
      } finally {
        starting = false;
        prune();
      }
    },
    async refresh(uri) {
      const source = sourceDirectory(uri);
      const folder = workspace(source);
      if (!folder) throw new Error("Open a Terraform file in a trusted local or Remote SSH workspace to refresh its provider schema.");
      const stillOpen = () => vscode.workspace.textDocuments.some(doc => !doc.isClosed && doc.uri.toString() === uri.toString());
      observe(uri);
      try {
        const initialized = await enqueue(() => initializedAt(source, folder));
        invalidateInventory(folder);
        let inventory;
        try {
          inventory = await inventoryFor(folder);
          if (!inventory || inventories.get(folder.toString())?.invalidated) inventory = await inventoryFor(folder);
          if (!inventory && !initialized) throw new Error("The Terraform workspace changed during schema refresh.");
        } catch (error) {
          if (!initialized) throw error;
          report(error);
        }
        checkActive(source, folder);
        if (!stillOpen()) throw new Error("The Terraform document was closed during schema refresh.");
        const callers = initialized ? [] : callersFor(source, folder, inventory);
        const owned = assignSource(source, folder, initialized, callers, inventory?.incomplete);
        const selected = new Set(Array.from(selections.get(source.toString())?.values() ?? [], selection => selection.state));
        const targets = [...(owned.size ? owned : selected)];
        if (!targets.length) return false;
        const results = await Promise.allSettled(targets.map(state => refreshState(state, true)));
        const failures = results.filter(result => result.status === "rejected");
        if (failures.length === 1 && targets.length === 1) throw failures[0].reason;
        if (failures.length) throw new Error(`${failures.length} of ${targets.length} Terraform schema exports failed. ${failures[0].reason?.message ?? ""}`.trim());
        return true;
      } finally {
        if (stillOpen()) observe(uri);
      }
    },
    async replay() {
      await Promise.all([...notifications.values()].map(({ uri }) => notify(uri, true)));
    },
    dispose() {
      if (cleanup) return cleanup;
      disposed = true;
      clearTimeout(timer);
      for (const state of states.values()) state.cancellation?.cancel();
      for (const { reject } of jobs.splice(0)) reject(new Error("Terraform schema cache is closed."));
      for (const subscription of subscriptions) subscription.dispose();
      cleanup = Promise.allSettled([draining, ...running, ...releasing.values(), ...Array.from(states.values()).flatMap(state => [state.pin, state.job])])
        .then(() => retention.dispose());
      return cleanup;
    },
  };
}

module.exports = { createSchemaCache };
