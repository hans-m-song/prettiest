"use strict";

const path = require("node:path");
const { TextDecoder } = require("node:util");
const vscode = require("vscode");

const maxDirectories = 16_384;
const maxDepth = 48;
const maxEntriesPerDirectory = 8_192;
const maxManifestBytes = 4 << 20;
const maxManifests = 512;
const maxRecordsPerManifest = 8_192;
const maxTotalRecords = 65_536;
const maxPathLength = 4_096;
const remoteConcurrency = 8;

const skippedDirectories = new Set([
  ".git", ".hg", ".svn", ".bzr", "node_modules", ".next", ".cache", ".venv", "venv", ".tox",
]);
const protectedNames = new Set([".aws", ".gcp", ".oci", ".config", ".ssh", "secrets.yaml"]);

function isSSHRemote(uri) {
  return uri.scheme === "vscode-remote" && uri.authority.startsWith("ssh-remote+") &&
    uri.authority.length > "ssh-remote+".length;
}

function isSupportedFolder(folder) {
  if (!folder || folder.query || folder.fragment || !folder.path.startsWith("/") ||
      folder.path.includes("\0") || folder.path.includes("\\") ||
      folder.path.split("/").some(segment => segment === "." || segment === "..")) return false;
  if (folder.scheme === "file") return !folder.authority;
  return isSSHRemote(folder);
}

function isProtectedPath(uri) {
  return uri.path.split("/").some(segment => {
    const name = segment.toLowerCase();
    return name.startsWith(".env") || protectedNames.has(name);
  });
}

function normalizedPath(uri) {
  return path.posix.normalize(uri.path).replace(/\/+$/u, "") || "/";
}

function contains(root, candidate) {
  if (root.scheme !== candidate.scheme || root.authority !== candidate.authority) return false;
  const insensitive = root.scheme === "file" && process.platform === "win32";
  const base = insensitive ? normalizedPath(root).toLowerCase() : normalizedPath(root);
  const target = insensitive ? normalizedPath(candidate).toLowerCase() : normalizedPath(candidate);
  return target === base || target.startsWith(base === "/" ? base : base + "/");
}

function isSafeURI(uri, folder) {
  if (!uri || uri.query || uri.fragment || !uri.path.startsWith("/") ||
      uri.path.includes("\0") || uri.path.includes("\\") || uri.path.length > maxPathLength ||
      uri.path.split("/").some(segment => segment === "." || segment === "..")) return false;
  return contains(folder, uri) && !isProtectedPath(uri);
}

function isDirectory(type) {
  return (type & vscode.FileType.Directory) !== 0 && (type & vscode.FileType.SymbolicLink) === 0;
}

function isFile(type) {
  return (type & vscode.FileType.File) !== 0 && (type & vscode.FileType.SymbolicLink) === 0;
}

function entryMap(entries) {
  return new Map(entries.map(([name, type]) => [name, type]));
}

function compareStrings(left, right) {
  return left < right ? -1 : left > right ? 1 : 0;
}

function sortedURIs(values) {
  return Array.from(values).sort((left, right) => compareStrings(left.toString(), right.toString()));
}

function missing(error) {
  return ["ENOENT", "ENOTDIR", "FileNotFound", "FileNotADirectory"].includes(error?.code) ||
    ["FileNotFound", "FileNotADirectory"].includes(error?.name);
}

function localModuleSource(source) {
  return source.startsWith("./") || source.startsWith("../") || path.posix.isAbsolute(source);
}

async function readDirectory(uri, checkActive, incomplete) {
  checkActive();
  try {
    const entries = await vscode.workspace.fs.readDirectory(uri);
    checkActive();
    return entries;
  } catch (error) {
    checkActive();
    if (!missing(error)) incomplete("directory-read");
    return undefined;
  }
}

async function readManifest(uri, checkActive, incomplete) {
  checkActive();
  let info;
  try {
    info = await vscode.workspace.fs.stat(uri);
  } catch (error) {
    checkActive();
    if (!missing(error)) incomplete("manifest-stat");
    return undefined;
  }
  checkActive();
  if (!isFile(info.type)) return undefined;
  if (info.size > maxManifestBytes) {
    incomplete("manifest-size");
    return undefined;
  }

  let bytes;
  try {
    bytes = await vscode.workspace.fs.readFile(uri);
  } catch (error) {
    checkActive();
    if (!missing(error)) incomplete("manifest-read");
    return undefined;
  }
  checkActive();
  if (bytes.byteLength > maxManifestBytes) {
    incomplete("manifest-size");
    return undefined;
  }
  try {
    const document = JSON.parse(new TextDecoder("utf-8", { fatal: true }).decode(bytes));
    if (!Array.isArray(document?.Modules)) {
      incomplete("manifest-invalid");
      return undefined;
    }
    return document.Modules;
  } catch {
    incomplete("manifest-invalid");
    return undefined;
  }
}

async function moduleTarget(folder, root, record, checkActive, incomplete, validationCache) {
  if (typeof record.Dir !== "string" || record.Dir.length === 0 || record.Dir.length > maxPathLength ||
      typeof record.Source !== "string" || record.Source.length > maxPathLength || !localModuleSource(record.Source)) {
    return undefined;
  }
  const targetPath = path.posix.resolve(root.path, record.Dir);
  const target = root.with({ path: targetPath });
  if (!isSafeURI(target, folder) || vscode.workspace.getWorkspaceFolder(target)?.uri.toString() !== folder.toString()) return undefined;

  const key = target.toString();
  if (validationCache.has(key)) return validationCache.get(key);
  const task = (async () => {
    const relative = path.posix.relative(normalizedPath(folder), normalizedPath(target));
    let current = folder;
    const parts = relative === "." ? [] : relative.split("/").filter(Boolean);
    for (const part of parts) {
      checkActive();
      current = vscode.Uri.joinPath(current, part);
      let info;
      try {
        info = await vscode.workspace.fs.stat(current);
      } catch (error) {
        checkActive();
        if (!missing(error)) incomplete("module-target-stat");
        return undefined;
      }
      checkActive();
      if ((info.type & vscode.FileType.SymbolicLink) !== 0 || !isDirectory(info.type)) return undefined;
    }
    return target;
  })();
  validationCache.set(key, task);
  task.catch(() => {
    if (validationCache.get(key) === task) validationCache.delete(key);
  });
  return task;
}

async function discoverSchemaRoots(folder, checkActive) {
  checkActive();
  if (!vscode.workspace.isTrusted) throw new Error("Terraform schema discovery requires a trusted workspace.");
  if (!isSupportedFolder(folder) || isProtectedPath(folder)) {
    throw new Error("Terraform schema discovery requires a local or Remote SSH workspace directory.");
  }
  const selected = vscode.workspace.getWorkspaceFolder(folder);
  if (!selected || selected.uri.toString() !== folder.toString()) {
    throw new Error("Terraform schema discovery requires an active trusted workspace folder.");
  }

  const incompleteReasons = new Set();
  const incomplete = reason => incompleteReasons.add(reason);
  const folderInfo = await vscode.workspace.fs.stat(folder);
  checkActive();
  if ((folderInfo.type & vscode.FileType.SymbolicLink) !== 0 || !isDirectory(folderInfo.type)) {
    throw new Error("Terraform schema discovery will not follow a workspace-folder symbolic link.");
  }

  const rootRecords = new Map();
  const callers = new Map();
  const validationCache = new Map();
  let visited = 0;
  let manifests = 0;
  let totalRecords = 0;
  let scanningManifests = true;
  let queue = [{ uri: folder, depth: 0 }];

  while (queue.length && visited < maxDirectories) {
    checkActive();
    const batch = queue.splice(0, remoteConcurrency);
    const listings = await Promise.all(batch.map(entry => readDirectory(entry.uri, checkActive, incomplete)));
    const next = [];

    for (const [batchIndex, entry] of batch.entries()) {
      checkActive();
      visited++;
      const entries = listings[batchIndex];
      if (!entries) continue;
      const candidates = entries.slice(0, maxEntriesPerDirectory)
        .sort((left, right) => compareStrings(left[0], right[0]));
      if (entries.length > maxEntriesPerDirectory) incomplete("directory-entry-limit");
      const byName = entryMap(entries);
      const terraformType = byName.get(".terraform");
      const lockType = byName.get(".terraform.lock.hcl");
      const hasTerraform = terraformType !== undefined && isDirectory(terraformType);
      const hasLock = lockType !== undefined && isFile(lockType);
      let hasProviderDirectory = false;
      let hasManifest = false;
      let records;

      if (hasTerraform) {
        const terraform = vscode.Uri.joinPath(entry.uri, ".terraform");
        const stateEntries = await readDirectory(terraform, checkActive, incomplete);
        if (stateEntries) {
          const state = entryMap(stateEntries);
          hasProviderDirectory = isDirectory(state.get("providers") ?? 0);
          const modulesType = state.get("modules");
          if (modulesType !== undefined && isDirectory(modulesType)) {
            const modules = vscode.Uri.joinPath(terraform, "modules");
            const moduleEntries = await readDirectory(modules, checkActive, incomplete);
            const manifestType = moduleEntries && entryMap(moduleEntries).get("modules.json");
            if (manifestType !== undefined && isFile(manifestType) && scanningManifests) {
              if (manifests >= maxManifests) {
                scanningManifests = false;
                incomplete("manifest-count-limit");
              } else {
                manifests++;
                const manifest = vscode.Uri.joinPath(modules, "modules.json");
                records = await readManifest(manifest, checkActive, incomplete);
                hasManifest = Array.isArray(records);
              }
            }
          }
        }
      }

      if (hasTerraform || hasLock) {
        rootRecords.set(entry.uri.toString(), {
          uri: entry.uri,
          terraform: hasTerraform,
          lock: hasLock,
          providers: hasProviderDirectory,
          manifest: hasManifest,
        });
      }

      if (hasManifest) {
        if (records.length > maxRecordsPerManifest || totalRecords + records.length > maxTotalRecords) {
          scanningManifests = false;
          incomplete("manifest-record-limit");
        } else {
          totalRecords += records.length;
          const pending = records.filter(record => record && typeof record.Key === "string" && record.Key !== "");
          for (let offset = 0; offset < pending.length; offset += remoteConcurrency) {
            const resolved = await Promise.all(pending.slice(offset, offset + remoteConcurrency).map(async record => ({
              record,
              target: await moduleTarget(folder, entry.uri, record, checkActive, incomplete, validationCache),
            })));
            for (const { record, target } of resolved) {
              if (!target) continue;
              const key = target.toString();
              if (!callers.has(key)) callers.set(key, new Map());
              callers.get(key).set(entry.uri.toString(), entry.uri);
            }
          }
        }
      }

      let queuedAtDepth = 0;
      for (const [name, type] of candidates.slice(0, maxEntriesPerDirectory)) {
        if (!name || name === "." || name === ".." || /[\/\\\0]/u.test(name)) continue;
        if (!isDirectory(type) || name === ".terraform" || skippedDirectories.has(name.toLowerCase()) ||
            name.toLowerCase().startsWith(".env") || protectedNames.has(name.toLowerCase())) continue;
        if (entry.depth >= maxDepth) {
          incomplete("directory-depth-limit");
          break;
        }
        if (visited + queue.length + next.length >= maxDirectories) {
          incomplete("directory-count-limit");
          break;
        }
        const child = vscode.Uri.joinPath(entry.uri, name);
        if (vscode.workspace.getWorkspaceFolder(child)?.uri.toString() !== folder.toString()) continue;
        next.push({ uri: child, depth: entry.depth + 1 });
        queuedAtDepth++;
      }
      if (queuedAtDepth && entries.length > maxEntriesPerDirectory) incomplete("directory-entry-limit");
    }
    queue.push(...next);
  }
  if (queue.length) incomplete("directory-count-limit");

  checkActive();
  const records = Array.from(rootRecords.values()).sort((left, right) =>
    compareStrings(left.uri.toString(), right.uri.toString()));
  const roots = records.map(record => record.uri);
  const exportCandidates = records.filter(record => record.terraform).map(record => record.uri);
  const providerRoots = records.filter(record => record.providers).map(record => record.uri);
  const lockOnlyRoots = records.filter(record => record.lock && !record.terraform).map(record => record.uri);
  const installCandidates = records.filter(record => record.manifest).map(record => record.uri);
  const callerResult = new Map();
  for (const [source, values] of callers) callerResult.set(source, sortedURIs(values.values()));

  return {
    roots,
    callers: callerResult,
    exportCandidates,
    providerRoots,
    lockOnlyRoots,
    installCandidates,
    incomplete: incompleteReasons.size > 0,
    incompleteReasons: Array.from(incompleteReasons).sort(compareStrings),
  };
}

module.exports = { discoverSchemaRoots };
