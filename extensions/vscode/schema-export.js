"use strict";

const path = require("node:path");
const { spawn } = require("node:child_process");
const vscode = require("vscode");

const maxOutputBytes = 128 << 20;
const exportTimeoutMs = 120_000;
const shellIntegrationTimeoutMs = 15_000;
const killGraceMs = 1_500;
const diagnosticLimit = 16 * 1024;

function exportFailure(code, diagnostic, signal) {
  const text = diagnostic.toString("utf8").replace(/\x1b\[[0-9;]*m/gu, "");
  // Provider output can include configuration values. Report recognizable
  // diagnostic titles without copying project source or terminal output.
  const causes = [
    [/command not found.*terraform|terraform.*(?:command not found|not found)/iu, "The shell could not find Terraform."],
    [/required plugins are not installed|missing or corrupted provider plugins/iu, "Required provider plugins are missing or do not match the dependency lockfile."],
    [/module not installed/iu, "A required Terraform module is not installed."],
    [/backend initialization required/iu, "The project backend requires initialization."],
    [/inconsistent dependency lock file/iu, "The dependency lockfile is inconsistent with the configuration."],
    [/failed to load plugin schemas|failed to obtain provider schema/iu, "Terraform could not load an installed provider’s schema."],
    [/no valid credential sources|expiredtoken|failed to refresh cached credentials/iu, "Terraform reported a credential error."],
  ];
  const reason = causes.find(([pattern]) => pattern.test(text))?.[1];
  const status = signal ? "signal " + signal : Number.isInteger(code) ? "exit code " + code : "exit status unavailable";
  return new Error("Terraform provider schema export failed (" + status + "). " +
    (reason || "Run the command in the project terminal to see Terraform’s full diagnostic."));
}

function isSSHRemote(uri) {
  return uri.scheme === "vscode-remote" && uri.authority.startsWith("ssh-remote+") &&
    uri.authority.length > "ssh-remote+".length;
}

function isInside(folder, root) {
  if (folder.scheme !== root.scheme || folder.authority !== root.authority) return false;
  const caseInsensitive = folder.scheme === "file" && process.platform === "win32";
  const base = caseInsensitive ? folder.path.toLowerCase() : folder.path;
  const candidate = caseInsensitive ? root.path.toLowerCase() : root.path;
  const normalizedBase = path.posix.normalize(base);
  const normalizedCandidate = path.posix.normalize(candidate);
  return normalizedCandidate === normalizedBase ||
    normalizedCandidate.startsWith(normalizedBase.endsWith("/") ? normalizedBase : normalizedBase + "/");
}

function validateRoot(rootUri, token) {
  if (token?.isCancellationRequested) throw new Error("Terraform schema export was cancelled.");
  if (!rootUri || typeof rootUri.scheme !== "string" || typeof rootUri.path !== "string" ||
      rootUri.query || rootUri.fragment ||
      !rootUri.path.startsWith("/") || rootUri.path.split("/").some(part => part === "." || part === "..")) {
    throw new Error("Terraform schema export requires a workspace directory.");
  }
  if (!vscode.workspace.isTrusted) {
    throw new Error("Terraform schema export requires a trusted workspace.");
  }
  const folder = vscode.workspace.getWorkspaceFolder(rootUri);
  if (!folder || !isInside(folder.uri, rootUri)) {
    throw new Error("Terraform schema export requires a directory inside the trusted workspace.");
  }
  if (rootUri.scheme === "file" && !rootUri.authority && path.isAbsolute(rootUri.fsPath)) return "local";
  if (isSSHRemote(rootUri)) return "ssh";
  throw new Error("Terraform schema export supports local files and VS Code Remote SSH workspaces.");
}

function operationFor(token) {
  const controller = new AbortController();
  const timeout = setTimeout(() => controller.abort(new Error("Terraform schema export timed out.")), exportTimeoutMs);
  const cancellation = token?.onCancellationRequested(() =>
    controller.abort(new Error("Terraform schema export was cancelled.")));
  if (token?.isCancellationRequested) {
    controller.abort(new Error("Terraform schema export was cancelled."));
  }
  return {
    signal: controller.signal,
    dispose() {
      clearTimeout(timeout);
      cancellation?.dispose();
    },
  };
}

function abortReason(signal) {
  return signal.reason instanceof Error ? signal.reason : new Error("Terraform schema export was cancelled.");
}

function raceAbort(promise, signal) {
  if (signal.aborted) return Promise.reject(abortReason(signal));
  return new Promise((resolve, reject) => {
    const abort = () => reject(abortReason(signal));
    signal.addEventListener("abort", abort, { once: true });
    Promise.resolve(promise).then(
      value => {
        signal.removeEventListener("abort", abort);
        resolve(value);
      },
      error => {
        signal.removeEventListener("abort", abort);
        reject(error);
      },
    );
  });
}

function stopChild(child) {
  if (child.exitCode !== null || child.signalCode !== null) return;
  try {
    child.kill("SIGINT");
  } catch {
    return;
  }
}

function runLocal(rootUri, signal) {
  return new Promise((resolve, reject) => {
    if (signal.aborted) return reject(abortReason(signal));

    let child;
    let failure;
    let byteLength = 0;
    const chunks = [];
    const diagnostic = Buffer.alloc(diagnosticLimit);
    let diagnosticBytes = 0;
    let killTimer;
    let settleTimer;
    let settled = false;

    function finish(error, result) {
      if (settled) return;
      settled = true;
      clearTimeout(killTimer);
      clearTimeout(settleTimer);
      signal.removeEventListener("abort", onAbort);
      if (error) reject(error);
      else resolve(result);
    }

    function fail(error) {
      if (failure || settled) return;
      failure = error;
      stopChild(child);
      killTimer = setTimeout(() => {
        if (child.exitCode === null && child.signalCode === null) {
          try { child.kill("SIGKILL"); } catch {}
        }
        settleTimer = setTimeout(() => finish(failure), killGraceMs);
      }, killGraceMs);
    }

    function onAbort() {
      fail(abortReason(signal));
    }

    signal.addEventListener("abort", onAbort, { once: true });
    try {
      child = spawn("terraform", ["providers", "schema", "-json"], {
        cwd: rootUri.fsPath,
        shell: false,
        stdio: ["ignore", "pipe", "pipe"],
        windowsHide: true,
      });
    } catch {
      finish(new Error("Terraform provider schema export could not start."));
      return;
    }

    child.stdout.on("data", chunk => {
      if (failure || settled) return;
      byteLength += chunk.byteLength;
      if (byteLength > maxOutputBytes) {
        fail(new Error("Terraform provider schema exceeds the 128 MiB export limit."));
        return;
      }
      chunks.push(chunk);
    });
    child.stderr.on("data", chunk => {
      diagnosticBytes += chunk.copy(diagnostic, diagnosticBytes, 0, diagnosticLimit - diagnosticBytes);
    });
    child.on("error", error => finish(failure || new Error(error.code === "ENOENT"
      ? "Could not start Terraform. Check the project directory and the extension host’s PATH."
      : "Terraform provider schema export could not start (" + (error.code || "unknown error") + ").")));
    child.on("close", (code, signalName) => {
      if (failure) return finish(failure);
      if (code !== 0) return finish(exportFailure(code, diagnostic.subarray(0, diagnosticBytes), signalName));
      try {
        finish(undefined, extractJSON(Buffer.concat(chunks, byteLength)));
      } catch (error) {
        finish(error);
      }
    });
  });
}

function supportsRemoteExport() {
  const version = /^(\d+)\.(\d+)/u.exec(vscode.version || "");
  if (!version) return false;
  const major = Number(version[1]);
  const minor = Number(version[2]);
  return major > 1 || (major === 1 && minor >= 98);
}

function waitForShellIntegration(terminal, rootUri, signal) {
  const initial = terminal.shellIntegration;
  if (initial?.cwd) {
    if (!sameRemoteDirectory(initial.cwd, rootUri)) {
      return Promise.reject(new Error("The Terraform schema terminal did not start in the requested workspace directory."));
    }
    return Promise.resolve(initial);
  }
  if (signal.aborted) return Promise.reject(abortReason(signal));
  return new Promise((resolve, reject) => {
    let done = false;
    const finish = (error, integration) => {
      if (done) return;
      done = true;
      clearTimeout(timer);
      changeSubscription.dispose();
      closeSubscription.dispose();
      signal.removeEventListener("abort", onAbort);
      if (error) reject(error);
      else resolve(integration);
    };
    const check = integration => {
      if (!integration?.cwd) return;
      if (!sameRemoteDirectory(integration.cwd, rootUri)) {
        finish(new Error("The Terraform schema terminal did not start in the requested workspace directory."));
      } else {
        finish(undefined, integration);
      }
    };
    const onAbort = () => finish(abortReason(signal));
    const changeSubscription = vscode.window.onDidChangeTerminalShellIntegration(event => {
      if (event.terminal === terminal) check(event.shellIntegration);
    });
    const closeSubscription = vscode.window.onDidCloseTerminal(closed => {
      if (closed === terminal) finish(new Error("Terraform schema terminal closed before shell integration was ready."));
    });
    const timer = setTimeout(() => finish(
      new Error("VS Code terminal shell integration did not become ready."),
    ), shellIntegrationTimeoutMs);
    signal.addEventListener("abort", onAbort, { once: true });
    check(terminal.shellIntegration);
  });
}

async function readTerminalOutput(execution) {
  const chunks = [];
  let byteLength = 0;
  for await (const chunk of execution.read()) {
    if (typeof chunk !== "string") throw new Error("VS Code returned invalid terminal output.");
    const data = Buffer.from(chunk, "utf8");
    byteLength += data.byteLength;
    if (byteLength > maxOutputBytes) {
      throw new Error("Terraform provider schema exceeds the 128 MiB export limit.");
    }
    chunks.push(data);
  }
  return Buffer.concat(chunks, byteLength);
}

function sameRemoteDirectory(actual, expected) {
  if (!actual || typeof actual.path !== "string" || actual.query || actual.fragment ||
      normalizedURIPath(actual.path) !== normalizedURIPath(expected.path)) return false;
  if (actual.scheme === expected.scheme) return actual.authority === expected.authority;
  // VS Code 1.93 reports terminal cwd as a file URI, including for remote shells.
  return actual.scheme === "file" && expected.scheme === "vscode-remote" && !actual.authority;
}

function normalizedURIPath(value) {
  const normalized = path.posix.normalize(value);
  return normalized.length > 1 ? normalized.replace(/\/+$/u, "") : normalized;
}

async function runRemote(rootUri, signal) {
  if (!supportsRemoteExport() || typeof vscode.window.onDidChangeTerminalShellIntegration !== "function" ||
      typeof vscode.window.onDidEndTerminalShellExecution !== "function") {
    throw new Error("Remote Terraform schema export requires VS Code 1.98 or newer.");
  }

  let terminal;
  let endSubscription;
  try {
    terminal = vscode.window.createTerminal({
      name: "Prettiest Terraform schema",
      cwd: rootUri,
      hideFromUser: true,
      isTransient: true,
    });
    const integration = await raceAbort(waitForShellIntegration(terminal, rootUri, signal), signal);
    if (typeof integration.executeCommand !== "function") {
      throw new Error("VS Code terminal shell execution is unavailable.");
    }
    if (signal.aborted) throw abortReason(signal);

    let execution;
    const commandEnd = new Promise(resolve => {
      endSubscription = vscode.window.onDidEndTerminalShellExecution(event => {
        if (event.terminal !== terminal || !execution || event.execution !== execution) return;
        resolve(event.exitCode);
      });
    });
    execution = integration.executeCommand("terraform", ["providers", "schema", "-json"]);
    if (!execution || typeof execution.read !== "function") {
      throw new Error("VS Code terminal output streaming is unavailable.");
    }

    // VS Code exposes raw PTY data rather than terminal scrollback; read immediately so the
    // stream receives every command chunk, then bound it before framing the JSON document.
    const output = readTerminalOutput(execution);
    const [exitCode, raw] = await raceAbort(Promise.all([commandEnd, output]), signal);
    if (exitCode !== 0) throw exportFailure(exitCode, raw.subarray(0, diagnosticLimit));
    if (!sameRemoteDirectory(execution.cwd, rootUri)) {
      throw new Error("Terraform schema execution did not report the requested workspace directory.");
    }
    return extractJSON(raw);
  } catch (error) {
    if (signal.aborted) throw abortReason(signal);
    throw error;
  } finally {
    endSubscription?.dispose();
    try { terminal?.dispose(); } catch {}
  }
}

function withoutTerminalSequences(buffer) {
  let firstEscape = buffer.indexOf(0x1b);
  if (firstEscape < 0) return buffer;
  const parts = [];
  let copiedThrough = 0;
  let index = firstEscape;
  while (index < buffer.length) {
    if (buffer[index] !== 0x1b) {
      index++;
      continue;
    }
    if (index > copiedThrough) parts.push(buffer.subarray(copiedThrough, index));
    const kind = buffer[index + 1];
    if (kind === 0x5b) {
      index += 2;
      while (index < buffer.length && !(buffer[index] >= 0x40 && buffer[index] <= 0x7e)) index++;
      if (index >= buffer.length) throw new Error("Terraform terminal output contained an incomplete control sequence.");
      index++;
    } else if (kind === 0x5d || kind === 0x50 || kind === 0x58 || kind === 0x5e || kind === 0x5f) {
      index += 2;
      let ended = false;
      while (index < buffer.length) {
        if (buffer[index] === 0x07) {
          index++;
          ended = true;
          break;
        }
        if (buffer[index] === 0x1b && buffer[index + 1] === 0x5c) {
          index += 2;
          ended = true;
          break;
        }
        index++;
      }
      if (!ended) throw new Error("Terraform terminal output contained an incomplete control sequence.");
    } else {
      if (index + 1 >= buffer.length) throw new Error("Terraform terminal output contained an incomplete control sequence.");
      index += 2;
    }
    copiedThrough = index;
  }
  if (copiedThrough < buffer.length) parts.push(buffer.subarray(copiedThrough));
  return Buffer.concat(parts);
}

function extractJSON(raw) {
  const buffer = withoutTerminalSequences(raw);
  let start = 0;
  while (start < buffer.length && isJSONWhitespace(buffer[start])) start++;
  if (buffer[start] !== 0x7b) {
    throw new Error("Terraform provider schema export did not return one JSON object.");
  }
  let end = buffer.length;
  while (end > start && isJSONWhitespace(buffer[end - 1])) end--;
  if (buffer[end - 1] !== 0x7d) {
    throw new Error("Terraform provider schema export returned incomplete JSON.");
  }
  return buffer.subarray(start, end);
}

function isJSONWhitespace(byte) {
  return byte === 0x20 || byte === 0x09 || byte === 0x0a || byte === 0x0d;
}

async function exportSchema(rootUri, token) {
  const kind = validateRoot(rootUri, token);
  const operation = operationFor(token);
  try {
    if (operation.signal.aborted) throw abortReason(operation.signal);
    if (kind === "local") return await raceAbort(runLocal(rootUri, operation.signal), operation.signal);
    return await runRemote(rootUri, operation.signal);
  } catch (error) {
    const directory = rootUri.path.replace(/[\x00-\x1f\x7f]/gu, " ");
    throw new Error((kind === "ssh" ? "Remote SSH" : "Local") + " · " + directory +
      " · terraform providers schema -json\n" + error.message);
  } finally {
    operation.dispose();
  }
}

module.exports = { exportSchema };
