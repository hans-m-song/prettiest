"use strict";

const fs = require("node:fs/promises");
const path = require("node:path");
const { execFile } = require("node:child_process");
const { randomUUID } = require("node:crypto");
const { setTimeout: delay } = require("node:timers/promises");
const { promisify } = require("node:util");

const day = 24 * 60 * 60 * 1000;
const maxAge = 30 * day;
const maxBytes = 512 * 1024 * 1024;
const lockTimeout = 2_000;
const uuid = "[0-9a-f]{8}-[0-9a-f]{4}-4[0-9a-f]{3}-[89ab][0-9a-f]{3}-[0-9a-f]{12}";
const owner = `([1-9][0-9]{0,9})-${uuid}`;
const schemaName = /^[0-9a-f]{64}\.json$/u;
const temporaryName = new RegExp(`^${uuid}\\.tmp$`, "u");
const pinName = new RegExp(`^${owner}\\.pin$`, "u");
const stagedLockName = new RegExp(`^${owner}\\.lock$`, "u");
const stagedUseName = new RegExp(`^${uuid}\\.used$`, "u");
const abandonedLocks = new Set();
const lockBusy = "PRETTIEST_SCHEMA_CACHE_BUSY";
const runFile = promisify(execFile);

function managed(name) {
  return schemaName.test(name) || temporaryName.test(name);
}

async function optional(operation) {
  try {
    return await operation();
  } catch (error) {
    if (error?.code !== "ENOENT") throw error;
  }
}

function lstat(file) {
  return optional(() => fs.lstat(file));
}

async function directoryExists(directory) {
  const entry = await lstat(directory);
  if (!entry) return false;
  if (!entry.isDirectory()) throw new Error("Terraform schema retention requires an ordinary cache directory.");
  return true;
}

async function ensureDirectory(directory, recursive = false) {
  if (await directoryExists(directory)) return;
  try {
    await fs.mkdir(directory, { recursive, mode: 0o700 });
  } catch (error) {
    if (error?.code !== "EEXIST") throw error;
  }
  if (!(await directoryExists(directory))) throw new Error("Terraform schema retention storage is unavailable.");
}

async function readDirectory(directory) {
  return await optional(() => fs.readdir(directory, { withFileTypes: true })) || [];
}

async function removeEmpty(directory) {
  try {
    await fs.rmdir(directory);
  } catch (error) {
    if (!["ENOENT", "ENOTEMPTY", "EEXIST"].includes(error?.code)) throw error;
  }
}

async function removeFile(file) {
  if ((await lstat(file))?.isFile()) await optional(() => fs.unlink(file));
}

async function createMarker(file, lastUse) {
  const handle = await fs.open(file, "wx", 0o600);
  try {
    if (lastUse !== undefined) await handle.utimes(lastUse / 1000, lastUse / 1000);
  } finally {
    await handle.close();
  }
}

function deadOwner(match) {
  const pid = Number(match[1]);
  if (pid > 0x7fffffff) return false;
  try {
    process.kill(pid, 0);
    return false;
  } catch (error) {
    // A paused process or an uncertain PID must still protect its files.
    return error?.code === "ESRCH";
  }
}

async function findProcessStart(pid) {
  try {
    const { stdout } = await runFile("/bin/ps", ["-p", String(pid), "-o", "lstart="], {
      env: { LC_ALL: "C", TZ: "UTC0" }, timeout: 500, maxBuffer: 256,
    });
    return Date.parse(`${stdout.trim()} GMT`);
  } catch {
    return NaN;
  }
}

async function reusedPID(holder, info, starts, minimumAge) {
  const birth = info?.birthtimeMs;
  if (process.platform !== "darwin" || !birth || Date.now() - birth < minimumAge) return false;
  const pid = Number(holder[1]);
  if (pid > 0x7fffffff) return false;
  if (!starts.has(pid)) starts.set(pid, findProcessStart(pid));
  const start = await starts.get(pid);
  // ps reports whole seconds. Require a clear gap and keep uncertain owners.
  return start > birth + 1_000 && start <= Date.now();
}

async function reapLock(directory, starts, isStaging = false) {
  if (!(await directoryExists(directory))) return;
  for (const entry of await readDirectory(directory)) {
    const holder = pinName.exec(entry.name);
    if (!entry.isFile() || !holder) continue;
    const file = path.join(directory, entry.name);
    const info = await lstat(file);
    if (abandonedLocks.has(entry.name) || deadOwner(holder) || await reusedPID(holder, info, starts, isStaging ? day : lockTimeout)) {
      await removeFile(file);
      abandonedLocks.delete(entry.name);
    } else {
      return;
    }
  }
  await removeEmpty(directory);
}

function sameFile(first, second) {
  return first.dev === second.dev && first.ino === second.ino && first.size === second.size &&
    first.mtimeMs === second.mtimeMs && first.ctimeMs === second.ctimeMs;
}

function createSchemaRetention(directory, reportError) {
  const metadata = path.join(directory, "retention-v1");
  const lock = path.join(metadata, "lock");
  const windowPin = `${process.pid}-${randomUUID()}.pin`;
  const pinned = new Set();
  let operations = Promise.resolve();
  let pruning;
  let rescan = false;
  let closing;

  function nameFor(file) {
    const name = path.basename(file);
    if (file !== path.join(directory, name) || !managed(name)) throw new Error("Invalid Terraform schema cache path.");
    return name;
  }

  async function withLock(action) {
    await ensureDirectory(directory, true);
    await ensureDirectory(metadata);

    const id = `${process.pid}-${randomUUID()}`;
    const stage = path.join(metadata, `${id}.lock`);
    const holder = `${id}.pin`;
    await fs.mkdir(stage, { mode: 0o700 });
    let held = false;
    try {
      await createMarker(path.join(stage, holder));
      const deadline = performance.now() + lockTimeout;
      const starts = new Map();
      for (;;) {
        try {
          // A nonempty directory publishes the owner's identity atomically. A reaper
          // can unlink its exact marker, but rmdir cannot remove a successor's lock.
          await fs.rename(stage, lock);
          held = true;
          break;
        } catch (error) {
          if (!["EEXIST", "ENOTEMPTY", "EPERM", "EACCES", "EBUSY"].includes(error?.code)) throw error;
          await reapLock(lock, starts);
          if (performance.now() >= deadline) {
            const busy = new Error("Terraform schema retention is busy.");
            busy.code = lockBusy;
            throw busy;
          }
          await delay(20);
        }
      }
      return await action();
    } finally {
      const location = held ? lock : stage;
      try {
        await removeFile(path.join(location, holder));
      } catch (error) {
        if (held) abandonedLocks.add(holder);
        reportError(error);
      }
      try {
        await removeEmpty(location);
      } catch (error) {
        reportError(error);
      }
    }
  }

  function serialize(action, retryBusy = false) {
    const task = operations.then(async () => {
      try {
        return await withLock(action);
      } catch (error) {
        if (!retryBusy || error?.code !== lockBusy) throw error;
        return withLock(action);
      }
    });
    operations = task.catch(() => {});
    return task;
  }

  async function recordUse(folder, lastUse) {
    const staged = path.join(folder, `${randomUUID()}.used`);
    const used = path.join(folder, "last-used");
    const previous = await lstat(used);
    if (previous && !previous.isFile()) throw new Error("Terraform schema retention found an invalid last-use marker.");
    try {
      await createMarker(staged, lastUse);
      await fs.rename(staged, used);
    } finally {
      await removeFile(staged);
    }
  }

  async function releasePin(name) {
    if (!pinned.has(name)) return;
    const folder = path.join(metadata, name);
    if (await directoryExists(folder)) {
      if (schemaName.test(name) && (await lstat(path.join(directory, name)))?.isFile()) await recordUse(folder);
      await removeFile(path.join(folder, windowPin));
      await removeEmpty(folder);
    }
    pinned.delete(name);
  }

  async function readUse(name, starts) {
    const folder = path.join(metadata, name);
    const info = await lstat(folder);
    const use = { active: !!info && !info.isDirectory(), lastUse: 0, expired: [], lastAbandonedUse: 0 };
    if (!info?.isDirectory()) return use;
    for (const entry of await readDirectory(folder)) {
      const holder = pinName.exec(entry.name);
      if (holder) {
        const marker = entry.isFile() && await lstat(path.join(folder, entry.name));
        if (marker?.isFile() && (deadOwner(holder) || await reusedPID(holder, marker, starts, day))) {
          use.expired.push(entry.name);
          use.lastAbandonedUse = Math.max(use.lastAbandonedUse, marker.mtimeMs);
        } else {
          use.active = true;
        }
      } else if (entry.isFile() && stagedUseName.test(entry.name)) {
        use.expired.push(entry.name);
      }
    }
    const entry = await lstat(path.join(folder, "last-used"));
    if (entry?.isFile()) use.lastUse = entry.mtimeMs;
    return use;
  }

  async function cleanUse(name, exists, starts) {
    const use = await readUse(name, starts);
    const folder = path.join(metadata, name);
    if (use.active && !use.expired.length) return use;
    const used = path.join(folder, "last-used");
    // For a crashed window, the pin's creation is the last recorded use.
    if (exists && schemaName.test(name) && use.lastAbandonedUse > use.lastUse) {
      await recordUse(folder, use.lastAbandonedUse);
      use.lastUse = use.lastAbandonedUse;
    }
    for (const marker of use.expired) await removeFile(path.join(folder, marker));
    if (!use.active && !exists) {
      await removeFile(used);
      await removeEmpty(folder);
    }
    return use;
  }

  async function scan() {
    let version = await lstat(directory);
    if (!version?.isDirectory()) return false;
    const now = Date.now();
    const entries = new Map();
    const starts = new Map();
    for (const entry of await readDirectory(directory)) {
      if (!entry.isFile() || !managed(entry.name)) continue;
      const info = await lstat(path.join(directory, entry.name));
      if (info?.isFile()) entries.set(entry.name, { name: entry.name, info, lastUse: info.mtimeMs, active: false });
    }

    if (await directoryExists(metadata)) {
      for (const entry of await readDirectory(metadata)) {
        if (!entry.isDirectory()) continue;
        const staged = stagedLockName.exec(entry.name);
        if (staged) {
          const stage = path.join(metadata, entry.name);
          if (deadOwner(staged) || await reusedPID(staged, await lstat(stage), starts, day)) await reapLock(stage, starts, true);
        } else if (managed(entry.name)) {
          const key = entry.name;
          const record = entries.get(key);
          let use = await readUse(key, starts);
          if (use.expired.length || (!use.active && !record)) {
            use = await serialize(async () => {
              const current = await lstat(path.join(directory, key));
              return cleanUse(key, current?.isFile(), starts);
            });
          }
          if (record) {
            record.active = use.active;
            record.lastUse = Math.max(record.lastUse, use.lastUse);
          }
        }
      }
    }

    const oldest = Array.from(entries.values()).sort((a, b) => a.lastUse - b.lastUse || a.name.localeCompare(b.name));
    let bytes = oldest.reduce((size, entry) => size + (schemaName.test(entry.name) ? entry.info.size : 0), 0);
    let changed = false;
    for (const record of oldest) {
      if (record.active) continue;
      const schema = schemaName.test(record.name);
      const expired = now - record.lastUse > (schema ? maxAge : day);
      if (!expired && (!schema || changed || bytes <= maxBytes)) continue;
      const remaining = await serialize(async () => {
        const file = path.join(directory, record.name);
        const currentVersion = await lstat(directory);
        // Writes publish with rename. Avoid size-based eviction from a stale
        // inventory if another window has added, removed, or replaced a file.
        changed ||= !currentVersion || !sameFile(version, currentVersion);
        const current = await lstat(file);
        if (!current?.isFile()) return 0;
        if (!sameFile(record.info, current)) return current.size;
        if (!expired && changed) return current.size;
        const use = await cleanUse(record.name, true, starts);
        if (use.active || use.lastUse > record.lastUse) return current.size;
        try {
          await optional(() => fs.unlink(file));
        } catch (error) {
          reportError(error);
          return current.size;
        }
        version = await lstat(directory) || version;
        await cleanUse(record.name, false, starts);
        return 0;
      });
      if (schema) bytes += remaining - record.info.size;
    }
    return changed && bytes > maxBytes;
  }

  function prune() {
    if (pruning) {
      rescan = true;
      return pruning;
    }
    pruning = (async () => {
      try {
        do {
          rescan = false;
          try {
            if (await scan() && !rescan) await scan();
          } catch (error) {
            reportError(error);
          }
        } while (rescan);
      } finally {
        pruning = undefined;
      }
    })();
    return pruning;
  }

  return {
    async acquire(file) {
      if (closing) throw new Error("Terraform schema retention is closed.");
      const name = nameFor(file);
      await serialize(async () => {
        if (pinned.has(name)) return;
        const folder = path.join(metadata, name);
        await ensureDirectory(folder);
        await createMarker(path.join(folder, windowPin));
        pinned.add(name);
      });
    },
    async release(file) {
      const name = nameFor(file);
      await serialize(() => releasePin(name), true);
    },
    async replace(temporary, file, checkActive) {
      const from = nameFor(temporary);
      const to = nameFor(file);
      if (!temporaryName.test(from) || !schemaName.test(to)) throw new Error("Invalid Terraform schema replacement paths.");
      await serialize(async () => {
        if (!pinned.has(from) || !pinned.has(to) || !(await lstat(temporary))?.isFile()) {
          throw new Error("Terraform schema replacement requires active cache files.");
        }
        checkActive();
        await fs.rename(temporary, file);
      });
    },
    prune,
    dispose() {
      if (!closing) {
        closing = (async () => {
          await operations;
          for (const name of pinned) {
            try {
              await serialize(() => releasePin(name), true);
            } catch (error) {
              reportError(error);
            }
          }
          await prune();
        })();
      }
      return closing;
    },
  };
}

module.exports = { createSchemaRetention };
