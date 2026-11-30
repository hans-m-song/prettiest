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

class MirrorError extends Error {}

const lockfileName = ".terraform.lock.hcl";
const maxLockfileBytes = 8 << 20;
const maxLockfiles = 256;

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
  let work = Promise.resolve();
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

  function report(error) {
    const reason = error instanceof MirrorError ? error.message : "A file system operation failed.";
    outputChannel.appendLine(`[Prettiest SSH] ${reason}`);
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
    } catch (error) {
      if (tree.active && !closed) report(error);
      await clearTree(tree);
      await notify();
      throw error;
    }
  }

  async function synchronize(tree, folder) {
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
    throw new MirrorError("Remote Terraform files kept changing during indexing.");
  }

  function workspaceRoots(uri) {
    return (vscode.workspace.workspaceFolders || []).map(folder => folder.uri)
      .filter(folder => isSSH(folder) && folder.authority === uri.authority && within(folder.path, uri.path))
      .sort((a, b) => a.path.length - b.path.length);
  }

  async function ready(uri) {
    if (!isSSH(uri) || !vscode.workspace.isTrusted || !(isTerraform(uri.path) || uri.path.endsWith(".tfvars"))) return;
    await enqueue(async () => {
      if (closed || !vscode.workspace.isTrusted) return;
      const roots = workspaceRoots(uri);
      if (!roots.length) return; // Outside a workspace, only LSP open buffers are used.
      const folder = roots.at(-1);
      if (!pathParts(uri.path)?.every(name => !excludedName(name))) {
        throw new MirrorError("The remote Terraform file is in an excluded or unsupported location.");
      }
      const prepared = roots.map(root => trees.get(root.toString())).find(tree => tree?.scannedAt);
      const root = prepared?.root || folder;
      if (!toProtocol(folder).startsWith("file:") || !toProtocol(uri).startsWith("file:")) {
        throw new MirrorError("A remote Terraform path cannot be represented locally.");
      }
      const key = root.toString();
      let tree = trees.get(key);
      if (!tree) {
        // Nested workspace folders share their paths with an already prepared
        // parent. When expanding to a parent, release any narrower snapshots.
        for (const other of trees.values()) {
          if (other.root.authority === root.authority &&
              (within(other.root.path, root.path) || within(root.path, other.root.path))) {
            forget(other);
            await clearTree(other);
          }
        }
        tree = { key, root, active: true, files: new Map(), pending: new Set(), scannedAt: 0, validatedRoots: new Set() };
        trees.set(key, tree);
      }
      await synchronize(tree, folder);
    });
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
    for (const subscription of subscriptions) subscription.dispose();
    for (const tree of trees.values()) tree.watcher?.dispose();
    cleanup = enqueue(() => fs.rm(base, { recursive: true, force: true })).catch(report);
    return cleanup;
  }

  const mirror = { baseURI: vscode.Uri.file(base).toString(), toProtocol, fromProtocol, ready, dispose };
  context.subscriptions.push(mirror);
  return mirror;
}

module.exports = { createSSHMirror };
