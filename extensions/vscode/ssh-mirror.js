"use strict";

const fs = require("node:fs/promises");
const os = require("node:os");
const path = require("node:path");
const { createHash } = require("node:crypto");
const vscode = require("vscode");

// Keep the remote disk scan within the Terraform navigator's workspace limits.
const maxFileBytes = 4 << 20;
const maxWorkspaceBytes = 64 << 20;
const maxWorkspaceFiles = 4096;
const maxWorkspaceItems = 65536;
const maxWorkspaceDepth = 64;
const readBatchSize = 4;

class MirrorError extends Error {
  constructor(message, code = "MIRROR_ERROR") {
    super(message);
    this.code = code;
  }
}

const lockfileName = ".terraform.lock.hcl";
const maxLockfileBytes = 8 << 20;
const maxLockfiles = 256;
const safeRemoteErrorCodes = new Set([
  "CANCELLED", "ECONNREFUSED", "ECONNRESET", "EACCES", "EHOSTUNREACH", "EIO", "ELOOP",
  "EMFILE", "ENAMETOOLONG", "ENETUNREACH", "ENFILE", "ENOENT", "ENOSPC", "ENOTCONN",
  "ENOTDIR", "EPERM", "EROFS", "ETIMEDOUT", "FILEEXISTS", "FILEISADIRECTORY",
  "FILENOTADIRECTORY", "FILENOTFOUND", "NOPERMISSIONS", "UNAVAILABLE", "UNKNOWN",
]);

function isSSH(uri) {
  return uri.scheme === "vscode-remote" && uri.authority.startsWith("ssh-remote+") &&
    uri.authority.length > "ssh-remote+".length;
}

function safeName(name) {
  return name !== "" && name !== "." && name !== ".." && !/[\/\\\0]/u.test(name) &&
    Buffer.from(name).toString() === name &&
    (process.platform !== "win32" ||
      (!/[<>:"|?*\x01-\x1f]|[. ]$/u.test(name) && !/^(con|prn|aux|nul|com[1-9¹²³]|lpt[1-9¹²³])(?:\.|$)/iu.test(name)));
}

function excludedName(name) {
  return name.startsWith(".") || ["node_modules", "secrets.yaml"].includes(name.toLowerCase());
}

function pathParts(remotePath) {
  if (!remotePath.startsWith("/")) return undefined;
  if (remotePath === "/") return [];
  const parts = remotePath.slice(1).split("/");
  return parts.every(safeName) ? parts : undefined;
}

function within(root, file) {
  return root === "/" || file === root || file.startsWith(root + "/");
}

function isTerraform(file) {
  return path.posix.extname(file) === ".tf";
}

function isTerraformDocument(uri) {
  return isSSH(uri) && (isTerraform(uri.path) || uri.path.endsWith(".tfvars"));
}

function isValidTerraformPath(uri) {
  const parts = pathParts(uri.path);
  return isTerraformDocument(uri) && !uri.query && !uri.fragment &&
    !!parts && parts.every(part => !excludedName(part));
}

function isMirrorInput(file) {
  return isTerraform(file) || path.posix.basename(file) === lockfileName;
}

function limitError() {
  return new MirrorError("Remote Terraform workspace exceeds the navigation limits.");
}

async function createSSHMirror(context, outputChannel, onFilesChanged) {
  const base = await fs.mkdtemp(path.join(await fs.realpath(os.tmpdir()), "prettiest-ssh-"));
  const authorities = new Map();
  const namespaces = new Map();
  const trees = new Map();
  const invalidations = new Set();
  const readinessTasks = new Map();
  const completionTasks = new Map();
  const completionFailures = new Map();
  let work = Promise.resolve();
  let scanSequence = 0;
  let closed = false;
  let cleanup;

  function localPath(uri) {
    const parts = pathParts(uri.path); // Uri.path is already decoded.
    if (!isSSH(uri) || !parts || uri.query || uri.fragment) return undefined;
    let namespace = authorities.get(uri.authority);
    if (!namespace) {
      namespace = `host-${authorities.size + 1}`;
      authorities.set(uri.authority, namespace);
      namespaces.set(namespace, uri.authority);
    }
    return path.join(base, namespace, ...parts);
  }

  function toProtocol(uri) {
    const target = localPath(uri);
    const protocol = target && vscode.Uri.file(target).toString();
    return protocol && Buffer.byteLength(protocol) <= 8192 ? protocol : uri.toString();
  }

  function fromProtocol(protocol) {
    const uri = vscode.Uri.parse(protocol);
    if (uri.scheme !== "file" || uri.authority || uri.query || uri.fragment ||
        !uri.fsPath.startsWith(base + path.sep)) return uri;
    const [namespace, ...parts] = uri.fsPath.slice(base.length + 1).split(path.sep);
    const authority = namespaces.get(namespace);
    if (!authority || !parts.every(safeName)) return uri;
    return vscode.Uri.from({ scheme: "vscode-remote", authority, path: "/" + parts.join("/") });
  }

  function safeErrorCode(error) {
    if (error instanceof MirrorError) return error.code;
    const code = error?.code;
    if (typeof code !== "string" || !/^[A-Za-z][A-Za-z0-9_]{0,31}$/u.test(code)) return "REMOTE_FS_ERROR";
    const normalized = code.toUpperCase();
    return safeRemoteErrorCodes.has(normalized) ? normalized : "REMOTE_FS_ERROR";
  }

  function safeErrorMessage(error) {
    return error instanceof MirrorError ? error.message : "A remote file system operation failed.";
  }

  function report(error) {
    outputChannel.appendLine(
      `[Prettiest SSH] mirror failure code=${safeErrorCode(error)} message=${safeErrorMessage(error)}`,
    );
  }

  function treeCounts(tree) {
    let terraformFiles = 0;
    let terraformBytes = 0;
    let lockfiles = 0;
    let lockBytes = 0;
    for (const [remotePath, entry] of tree.files) {
      if (path.posix.basename(remotePath) === lockfileName) {
        lockfiles++;
        lockBytes += entry.info.size;
      } else {
        terraformFiles++;
        terraformBytes += entry.info.size;
      }
    }
    return { terraformFiles, terraformBytes, lockfiles, lockBytes };
  }

  function beginScan(tree) {
    const scan = { id: ++scanSequence, startedAt: Date.now() };
    const kind = tree.scannedAt ? "refresh" : "full";
    outputChannel.appendLine(`[Prettiest SSH] scan begin id=${scan.id} kind=${kind}`);
    return scan;
  }

  function finishScan(tree, scan) {
    const counts = treeCounts(tree);
    outputChannel.appendLine(
      `[Prettiest SSH] scan end id=${scan.id} elapsedMs=${Date.now() - scan.startedAt} ` +
      `terraformFiles=${counts.terraformFiles} terraformBytes=${counts.terraformBytes} ` +
      `lockfiles=${counts.lockfiles} lockBytes=${counts.lockBytes}`,
    );
  }

  function failScan(tree, scan, error) {
    const counts = treeCounts(tree);
    outputChannel.appendLine(
      `[Prettiest SSH] scan failure id=${scan.id} elapsedMs=${Date.now() - scan.startedAt} ` +
      `code=${safeErrorCode(error)} terraformFiles=${counts.terraformFiles} ` +
      `terraformBytes=${counts.terraformBytes} lockfiles=${counts.lockfiles} lockBytes=${counts.lockBytes} ` +
      `message=${safeErrorMessage(error)}`,
    );
  }

  function enqueue(action) {
    const next = work.then(action);
    work = next.catch(() => {});
    return next;
  }

  async function notify() {
    if (closed || !invalidations.size) return;
    await onFilesChanged([...invalidations]);
    invalidations.clear();
  }

  function remoteUri(tree, remotePath) {
    return tree.root.with({ path: remotePath });
  }

  function checkActive(tree) {
    if (closed || !tree.active || !vscode.workspace.isTrusted ||
        !vscode.workspace.workspaceFolders?.some(({ uri }) => uri.toString() === tree.key)) {
      throw new MirrorError("Remote Terraform workspace changed during indexing.");
    }
  }

  async function remote(tree, operation, remotePath) {
    checkActive(tree);
    try {
      return await vscode.workspace.fs[operation](remoteUri(tree, remotePath));
    } catch (error) {
      if (error.code === "FileNotFound" || error.code === "FileNotADirectory") return undefined;
      throw error;
    }
  }

  // The remote provider reports SymbolicLink as a bit in the type. Checking
  // each ancestor prevents an ordinary stat/read of a path beneath a symlink.
  async function checkAncestors(tree, remotePath, checked = new Set()) {
    let ancestor = "/";
    for (const part of pathParts(path.posix.dirname(remotePath))) {
      ancestor = path.posix.join(ancestor, part);
      if (checked.has(ancestor)) continue;
      const info = await remote(tree, "stat", ancestor);
      if (info?.type !== vscode.FileType.Directory) return false;
      checked.add(ancestor);
    }
    return true;
  }

  async function parallel(items, action) {
    // Drain the batch on error before restarting or deleting the snapshot.
    const outcomes = await Promise.allSettled(items.map(action));
    return outcomes.map(outcome => {
      if (outcome.status === "rejected") throw outcome.reason;
      return outcome.value;
    });
  }

  function sameMetadata(a, b) {
    return b?.type === vscode.FileType.File && a.size === b.size && a.mtime === b.mtime && a.ctime === b.ctime;
  }

  async function readInput(tree, operation, file) {
    try {
      return await remote(tree, operation, file);
    } catch (error) {
      if (path.posix.basename(file) !== lockfileName) throw error;
      checkActive(tree);
      return undefined;
    }
  }

  async function readBatch(tree, candidates, snapshot, force, infos) {
    infos ||= await parallel(candidates, file => readInput(tree, "stat", file));
    const transfers = [];
    for (const [index, file] of candidates.entries()) {
      const info = infos[index];
      if (info?.type !== vscode.FileType.File) continue;
      if (!Number.isSafeInteger(info.size) || info.size < 0) throw limitError();
      if (path.posix.basename(file) === lockfileName) {
        // Version-specific links are optional. Preserve the existing .tf budget.
        if (info.size > maxFileBytes || snapshot.lockBytes + info.size > maxLockfileBytes ||
            snapshot.lockCount >= maxLockfiles) continue;
        snapshot.lockBytes += info.size;
        snapshot.lockCount++;
      } else {
        if (info.size > maxFileBytes || snapshot.bytes + info.size > maxWorkspaceBytes ||
            snapshot.count >= maxWorkspaceFiles) throw limitError();
        snapshot.bytes += info.size;
        snapshot.count++;
      }
      const previous = tree.files.get(file);
      if (!force && previous && sameMetadata(previous.info, info)) {
        snapshot.files.set(file, previous);
      } else {
        transfers.push({ file, info });
      }
    }
    await parallel(transfers, async ({ file, info }) => {
      const content = await readInput(tree, "readFile", file);
      const current = await readInput(tree, "stat", file);
      if (content?.byteLength !== info.size || !sameMetadata(info, current)) {
        if (path.posix.basename(file) === lockfileName) return;
        throw new MirrorError("A remote Terraform file changed during indexing.");
      }
      const hash = createHash("sha256").update(content).digest("hex");
      snapshot.files.set(file, { content, info, hash });
    });
  }

  async function readBranch(tree, remotePath, depth, snapshot, force) {
    const info = await readInput(tree, "stat", remotePath);
    if (info?.type !== vscode.FileType.Directory) {
      if (remotePath === tree.root.path) {
        throw new MirrorError("A remote Terraform workspace folder is missing or is a symbolic link.");
      }
      if (info?.type === vscode.FileType.File && isMirrorInput(remotePath)) {
        if (depth > maxWorkspaceDepth + 1) throw limitError();
        await readBatch(tree, [remotePath], snapshot, force, [info]);
      }
      return;
    }
    if (path.posix.basename(remotePath) === lockfileName) return;
    if (depth > maxWorkspaceDepth) throw limitError();
    const entries = await remote(tree, "readDirectory", remotePath);
    if (!entries) throw new MirrorError("A remote Terraform directory changed during indexing.");
    snapshot.items += entries.length;
    if (snapshot.items > maxWorkspaceItems) throw limitError();
    const candidates = [];
    const directories = [];
    for (const [name, type] of entries) {
      if (type === vscode.FileType.Directory) {
        if (excludedName(name)) continue;
      } else if (type !== vscode.FileType.File || !isMirrorInput(name) || (name !== lockfileName && excludedName(name))) {
        continue;
      }
      if (!safeName(name)) throw new MirrorError("A remote Terraform path cannot be represented locally.");
      const child = path.posix.join(remotePath, name);
      if (type === vscode.FileType.Directory) directories.push(child);
      else candidates.push(child);
    }
    for (let i = 0; i < candidates.length; i += readBatchSize) {
      await readBatch(tree, candidates.slice(i, i + readBatchSize), snapshot, force);
    }
    for (const directory of directories) {
      await readBranch(tree, directory, depth + 1, snapshot, force);
    }
    if ((await remote(tree, "stat", remotePath))?.type !== vscode.FileType.Directory) {
      throw new MirrorError("A remote Terraform directory changed during indexing.");
    }
  }

  async function ensureDirectory(directory, checked) {
    if (checked.has(directory)) return;
    const parent = path.dirname(directory);
    const name = path.basename(directory);
    await ensureDirectory(parent, checked);
    let verifySpelling = /[^\x00-\x7f]/u.test(name);
    try {
      await fs.mkdir(directory, { mode: 0o700 });
    } catch (error) {
      if (error.code !== "EEXIST") throw error;
      verifySpelling = true;
    }
    if (verifySpelling) {
      const entries = await fs.readdir(parent, { withFileTypes: true });
      if (!entries.some(entry => entry.name === name && entry.isDirectory())) {
        throw new MirrorError("Remote Terraform directories collide on the local file system.");
      }
    }
    checked.add(directory);
  }

  async function removeFile(tree, remotePath) {
    const uri = remoteUri(tree, remotePath);
    const target = localPath(uri);
    await fs.rm(target, { force: true });
    tree.files.delete(remotePath);
    invalidations.add(toProtocol(uri));
    for (let directory = path.dirname(target); directory !== tree.localRoot; directory = path.dirname(directory)) {
      try {
        await fs.rmdir(directory);
      } catch (error) {
        if (error.code === "ENOTEMPTY" || error.code === "EEXIST") break;
        if (error.code !== "ENOENT") throw error;
      }
    }
  }

  async function applySnapshot(tree, replaced, entries) {
    // Remove old spellings first so case-only renames can be mirrored.
    for (const remotePath of replaced) {
      if (!entries.has(remotePath)) await removeFile(tree, remotePath);
    }
    const checked = new Set([base, tree.localRoot]);
    const verifySpelling = new Map();
    for (const [remotePath, { content, info, hash }] of entries) {
      checkActive(tree);
      const previous = tree.files.get(remotePath);
      if (previous?.hash === hash) {
        tree.files.set(remotePath, { info, hash });
        continue;
      }
      const uri = remoteUri(tree, remotePath);
      const target = localPath(uri);
      const directory = path.dirname(target);
      await ensureDirectory(directory, checked);
      if (previous) {
        const staged = path.join(base, "update.tmp");
        try {
          await fs.writeFile(staged, content, { flag: "wx", mode: 0o600 });
          await fs.rename(staged, target);
        } finally {
          await fs.rm(staged, { force: true });
        }
      } else {
        try {
          await fs.writeFile(target, content, { flag: "wx", mode: 0o600 });
        } catch (error) {
          if (error.code !== "EEXIST") throw error;
          throw new MirrorError("Remote Terraform files collide on the local file system.");
        }
        if (/[^\x00-\x7f]/u.test(path.basename(target))) {
          const names = verifySpelling.get(directory) || [];
          names.push(path.basename(target));
          verifySpelling.set(directory, names);
        }
      }
      tree.files.set(remotePath, { info, hash });
      invalidations.add(toProtocol(uri));
    }
    for (const [directory, names] of verifySpelling) {
      const actual = new Set(await fs.readdir(directory));
      if (names.some(name => !actual.has(name))) {
        throw new MirrorError("A remote Terraform file name cannot be represented locally.");
      }
    }
  }

  async function refresh(tree, branches, force) {
    const snapshot = { files: new Map(), bytes: 0, count: 0, lockBytes: 0, lockCount: 0, items: 0 };
    const replaced = [];
    for (const [remotePath, entry] of tree.files) {
      if (branches.some(branch => within(branch, remotePath))) {
        replaced.push(remotePath);
      } else if (path.posix.basename(remotePath) === lockfileName) {
        snapshot.lockBytes += entry.info.size;
        snapshot.lockCount++;
      } else {
        snapshot.bytes += entry.info.size;
        snapshot.count++;
      }
    }
    const rootDepth = pathParts(tree.root.path).length;
    const checked = new Set();
    for (const branch of branches) {
      const depth = pathParts(branch).length - rootDepth;
      if (await checkAncestors(tree, branch, checked)) {
        await readBranch(tree, branch, depth, snapshot, force);
      } else {
        if (branch === tree.root.path) {
          throw new MirrorError("A remote Terraform workspace folder is missing or has a symbolic-link ancestor.");
        }
        // A missed directory event can leave other files in this branch stale.
        tree.recheck = true;
      }
    }
    const replacedPaths = new Set(replaced);
    const directories = new Set([tree.root.path]);
    for (const file of [...snapshot.files.keys(), ...tree.files.keys()]) {
      if (replacedPaths.has(file) && !snapshot.files.has(file)) continue;
      for (let directory = path.posix.dirname(file); !directories.has(directory); directory = path.posix.dirname(directory)) {
        directories.add(directory);
        if (directories.size - 1 + snapshot.count > maxWorkspaceItems) throw limitError();
      }
    }
    checkActive(tree);
    if (!tree.localRoot) {
      const target = localPath(tree.root);
      await ensureDirectory(target, new Set([base]));
      tree.localRoot = target;
    }
    await applySnapshot(tree, replaced, snapshot.files);
  }

  async function clearTree(tree) {
    tree.scannedAt = 0;
    tree.validatedRoots.clear();
    if (!tree.localRoot) return;
    await fs.rm(tree.localRoot, { recursive: true, force: true });
    tree.localRoot = undefined;
    for (const remotePath of tree.files.keys()) invalidations.add(toProtocol(remoteUri(tree, remotePath)));
    tree.files.clear();
  }

  function queuePath(tree, uri, changed) {
    const parts = pathParts(uri.path);
    if (!tree.active || !vscode.workspace.isTrusted || !isSSH(uri) || uri.authority !== tree.root.authority ||
        !parts || parts.some((part, index) => excludedName(part) && (part !== lockfileName || index < parts.length - 1)) || !within(tree.root.path, uri.path) ||
        (changed && !isMirrorInput(uri.path))) return;
    tree.pending.add(uri.path);
    if (!changed) tree.validatedRoots.clear();
    if (tree.pending.size > maxWorkspaceFiles) {
      tree.pending.clear();
      tree.recheck = true;
      tree.overflow = true;
    }
    if (tree.queued) return;
    tree.queued = true;
    enqueue(async () => {
      tree.queued = false;
      if (tree.active && !closed && vscode.workspace.isTrusted) await synchronize(tree);
    }).catch(() => {});
  }

  function watch(tree) {
    const watcher = vscode.workspace.createFileSystemWatcher(new vscode.RelativePattern(tree.root, "**"));
    tree.watcher = watcher;
    watcher.onDidCreate(uri => queuePath(tree, uri, false));
    watcher.onDidChange(uri => queuePath(tree, uri, true));
    watcher.onDidDelete(uri => queuePath(tree, uri, false));
  }

  async function updateTree(tree) {
    const scanning = !tree.scannedAt || tree.recheck || tree.pending.size > 0;
    const scan = scanning ? beginScan(tree) : undefined;
    tree.scanning = scanning;
    try {
      if (!tree.watcher) watch(tree);
      for (let pass = 0; !tree.scannedAt || tree.recheck || tree.pending.size; pass++) {
        if (pass === 8) throw new MirrorError("Remote Terraform files kept changing during indexing.");
        if (!tree.scannedAt || tree.recheck) {
          tree.recheck = false;
          const force = tree.pending.size > 0 || tree.overflow;
          tree.pending.clear();
          tree.overflow = false;
          tree.validatedRoots.clear();
          await refresh(tree, [tree.root.path], force);
          tree.scannedAt = Date.now();
          continue;
        }
        const pending = tree.pending;
        tree.pending = new Set();
        // A directory event covers pending paths beneath it.
        const branches = [...pending].filter(remotePath => {
          for (let parent = remotePath; parent !== tree.root.path;) {
            parent = path.posix.dirname(parent);
            if (pending.has(parent)) return false;
          }
          return true;
        });
        await refresh(tree, branches, true);
      }
      checkActive(tree);
      if (scan) finishScan(tree, scan);
    } catch (error) {
      if (scan) failScan(tree, scan, error);
      else if (tree.active && !closed) report(error);
      await clearTree(tree);
      await notify();
      throw error;
    } finally {
      tree.scanning = false;
    }
  }

  async function synchronize(tree, folder) {
    tree.synchronizing = true;
    try {
      for (let pass = 0; pass < 8; pass++) {
        await updateTree(tree);
        await notify();
        if (folder && !tree.validatedRoots.has(folder.path)) {
          try {
            if (folder.path !== tree.root.path && (!await checkAncestors(tree, folder.path) ||
                (await remote(tree, "stat", folder.path))?.type !== vscode.FileType.Directory)) {
              throw new MirrorError("A remote Terraform workspace folder is missing or is a symbolic link.");
            }
            await ensureDirectory(localPath(folder), new Set([base, tree.localRoot]));
            if (!tree.pending.size && !tree.recheck) tree.validatedRoots.add(folder.path);
          } catch (error) {
            report(error);
            throw error;
          }
        }
        checkActive(tree);
        if (!tree.pending.size && !tree.recheck) return;
      }
      throw new MirrorError("Remote Terraform files kept changing during indexing.", "WORKSPACE_CHURN");
    } finally {
      tree.synchronizing = false;
    }
  }

  function workspaceRoots(uri) {
    return (vscode.workspace.workspaceFolders || []).map(folder => folder.uri)
      .filter(folder => isSSH(folder) && folder.authority === uri.authority && within(folder.path, uri.path))
      .sort((a, b) => a.path.length - b.path.length);
  }

  function chooseRoot(roots, folder) {
    const candidates = roots.map(root => trees.get(root.toString()));
    const active = candidates.find(tree => tree?.active &&
      (tree.synchronizing || tree.scanning || tree.queued));
    if (active) return active.root;
    const prepared = candidates.find(tree => tree?.active && tree.scannedAt);
    if (prepared) return prepared.root;
    const queued = [...readinessTasks.values()].find(task => task.root.authority === folder.authority &&
      within(task.root.path, folder.path));
    return queued?.root || folder;
  }

  function readinessFor(folder) {
    return [...readinessTasks.values()].find(task => task.root.authority === folder.authority &&
      within(task.root.path, folder.path));
  }

  function forgetObsoleteCompletionState() {
    const roots = new Set((vscode.workspace.workspaceFolders || []).map(({ uri }) => uri.toString()));
    for (const state of [readinessTasks, completionTasks, completionFailures]) {
      for (const key of state.keys()) {
        if (!roots.has(key)) state.delete(key);
      }
    }
  }

  function recordCompletionFailure(folderKey) {
    const previous = completionFailures.get(folderKey);
    const failures = Math.min((previous?.failures || 0) + 1, 8);
    const retryMs = Math.min(30_000 * (2 ** (failures - 1)), 5 * 60_000);
    completionFailures.set(folderKey, { failures, retryAt: Date.now() + retryMs });
  }

  function scheduleCompletionReady(uri, folderKey) {
    if (completionTasks.has(folderKey) || readinessTasks.has(folderKey)) return;
    const retry = completionFailures.get(folderKey);
    if (retry && retry.retryAt > Date.now()) return;
    const task = Promise.resolve().then(() => ready(uri)).catch(() => {}).finally(() => {
      if (completionTasks.get(folderKey) === task) completionTasks.delete(folderKey);
    });
    completionTasks.set(folderKey, task);
  }

  function completionMode(uri) {
    if (!isValidTerraformPath(uri)) return "blocked";
    if (!vscode.workspace.isTrusted) return "ready";
    const roots = workspaceRoots(uri);
    if (!roots.length) return "ready"; // Outside a workspace, only LSP open buffers are used.
    const folder = roots.at(-1);
    if (!toProtocol(folder).startsWith("file:") || !toProtocol(uri).startsWith("file:")) return "blocked";

    const folderKey = folder.toString();
    const root = chooseRoot(roots, folder);
    const tree = trees.get(root.toString());
    const pending = readinessFor(folder);
    const current = tree?.active && tree.scannedAt && !tree.recheck && !tree.pending.size &&
      !tree.queued && !tree.scanning && !tree.synchronizing && tree.validatedRoots.has(folder.path);
    if (current && !pending) return "ready";

    const inFlight = pending || (tree && (tree.queued || tree.scanning || tree.synchronizing));
    if (!inFlight) scheduleCompletionReady(uri, folderKey);
    return "buffer";
  }

  async function ready(uri) {
    if (closed) return;
    if (!isTerraformDocument(uri)) return;
    if (!isValidTerraformPath(uri)) {
      throw new MirrorError("The remote Terraform file is in an excluded or unsupported location.", "INVALID_PATH");
    }
    if (!vscode.workspace.isTrusted) return;
    const roots = workspaceRoots(uri);
    if (!roots.length) return; // Outside a workspace, only LSP open buffers are used.
    const folder = roots.at(-1);
    const folderKey = folder.toString();
    const existing = readinessTasks.get(folderKey);
    if (existing) return existing.promise;
    const covering = readinessFor(folder);
    if (covering) {
      return covering.promise.then(() => ready(uri), error => {
        recordCompletionFailure(folderKey);
        throw error;
      });
    }
    const root = chooseRoot(roots, folder);
    if (!toProtocol(folder).startsWith("file:") || !toProtocol(uri).startsWith("file:")) {
      throw new MirrorError("A remote Terraform path cannot be represented locally.", "PATH_UNREPRESENTABLE");
    }
    const task = { folder, root, promise: undefined };
    const promise = enqueue(async () => {
      if (closed || !vscode.workspace.isTrusted) return;
      const activeRoots = workspaceRoots(uri);
      if (!activeRoots.length) return;
      const activeFolder = activeRoots.at(-1);
      const activeRoot = chooseRoot(activeRoots, activeFolder);
      const key = activeRoot.toString();
      let tree = trees.get(key);
      if (!tree) {
        // Nested workspace folders share their paths with an already prepared
        // parent. When expanding to a parent, release any narrower snapshots.
        for (const other of trees.values()) {
          if (other.root.authority === activeRoot.authority &&
              (within(other.root.path, activeRoot.path) || within(activeRoot.path, other.root.path))) {
            forget(other);
            await clearTree(other);
          }
        }
        tree = { key, root: activeRoot, active: true, files: new Map(), pending: new Set(), scannedAt: 0, validatedRoots: new Set() };
        trees.set(key, tree);
      }
      await synchronize(tree, activeFolder);
    }).catch(error => {
      recordCompletionFailure(folderKey);
      const message = error instanceof MirrorError ? error.message : "Remote Terraform mirror synchronization failed.";
      throw new MirrorError(message, safeErrorCode(error));
    }).then(result => {
      completionFailures.delete(folderKey);
      return result;
    }).finally(() => {
      if (readinessTasks.get(folderKey) === task) readinessTasks.delete(folderKey);
    });
    task.promise = promise;
    readinessTasks.set(folderKey, task);
    return promise;
  }

  function forget(tree) {
    tree.active = false;
    tree.watcher?.dispose();
    trees.delete(tree.key);
  }

  function queue(uri, changed) {
    for (const tree of trees.values()) queuePath(tree, uri, changed);
  }

  const subscriptions = [
    vscode.workspace.onDidChangeWorkspaceFolders(() => {
      forgetObsoleteCompletionState();
      for (const [key, tree] of trees) {
        if (workspaceRoots(tree.root).some(folder => folder.toString() === key)) continue;
        forget(tree);
        enqueue(async () => {
          await clearTree(tree);
          await notify();
        }).catch(report);
      }
    }),
    vscode.workspace.onDidSaveTextDocument(document => queue(document.uri, true)),
    vscode.workspace.onDidCreateFiles(({ files }) => files.forEach(uri => queue(uri, false))),
    vscode.workspace.onDidDeleteFiles(({ files }) => files.forEach(uri => queue(uri, false))),
    vscode.workspace.onDidRenameFiles(({ files }) => {
      for (const { oldUri, newUri } of files) {
        queue(oldUri, false);
        queue(newUri, false);
      }
    }),
    vscode.window.onDidChangeWindowState(({ focused }) => {
      if (!focused) return;
      // A live extension host may survive a remote reconnect. Give a focused
      // window a chance to reconcile missed events without polling on hover.
      for (const tree of trees.values()) {
        if (Date.now() - tree.scannedAt > 60_000) tree.recheck = true;
      }
    }),
  ];

  function dispose() {
    if (cleanup) return cleanup;
    closed = true;
    readinessTasks.clear();
    completionTasks.clear();
    completionFailures.clear();
    for (const subscription of subscriptions) subscription.dispose();
    for (const tree of trees.values()) tree.watcher?.dispose();
    cleanup = enqueue(() => fs.rm(base, { recursive: true, force: true })).catch(report);
    return cleanup;
  }

  const mirror = { baseURI: vscode.Uri.file(base).toString(), toProtocol, fromProtocol, ready, completionMode, dispose };
  context.subscriptions.push(mirror);
  return mirror;
}

module.exports = { createSSHMirror };
