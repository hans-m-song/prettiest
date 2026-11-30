"use strict";

const vscode = require("vscode");
const { spawn } = require("node:child_process");
const { constants } = require("node:fs");
const fs = require("node:fs/promises");
const os = require("node:os");
const path = require("node:path");

const nativeProviders = new Map([
  ["json", "json-syntax"],
  ["python", "python-native"],
  ["terraform", "terraform-hcl"],
]);
const extensions = new Map([
  [".json", "json"], [".py", "python"], [".pyi", "python"], [".go", "go"],
  [".js", "javascript"], [".jsx", "javascript"], [".cjs", "javascript"], [".mjs", "javascript"],
  [".ts", "typescript"], [".tsx", "typescript"], [".cts", "typescript"], [".mts", "typescript"],
]);
const languageModes = new Map([
  ["json", "json"], ["python", "python"], ["terraform", "terraform"], ["terraform-vars", "terraform"],
  ["go", "go"], ["javascript", "javascript"], ["javascriptreact", "javascript"],
  ["typescript", "typescript"], ["typescriptreact", "typescript"],
]);

const maxSourceBytes = 64 * 1024 * 1024;
const maxOutputBytes = 16 * 1024 * 1024;
const maxDiagnostics = 4096;
const maxRetainedReports = 16;

function lintLanguage(document, file) {
  if (/\.(?:tf|tfvars)(?:\.json)?$/.test(file)) return "terraform";
  return extensions.get(path.extname(file).toLowerCase()) || languageModes.get(document.languageId);
}

function isRemoteSSH(uri) {
  return uri.scheme === "vscode-remote" && uri.authority.startsWith("ssh-remote+");
}

function terraformSuffix(file) {
  const name = file;
  return [".tfvars.json", ".tf.json", ".tfvars", ".tf"].find(suffix => name.endsWith(suffix));
}

async function getRemoteSnapshot(uri) {
  const stat = await getRemoteFileStat(uri);
  const source = await vscode.workspace.fs.readFile(uri);
  if (source.length !== stat.size) throw new Error("The saved file changed while it was being read. Run lint again.");
  const after = await getRemoteFileStat(uri);
  if (!sameRemoteSnapshot(stat, after)) throw new Error("The saved file changed while it was being read. Run lint again.");
  if (source.length > maxSourceBytes) throw new Error("The saved file exceeds the 64 MiB lint limit.");
  if (source.length >= 2 && ((source[0] === 0xfe && source[1] === 0xff)
      || (source[0] === 0xff && source[1] === 0xfe))) {
    throw new Error("Saved-file lint requires UTF-8 text.");
  }
  return { stat, source };
}

async function getRemoteFileStat(uri) {
  const stat = await vscode.workspace.fs.stat(uri);
  if ((stat.type & vscode.FileType.File) === 0) throw new Error("Select a saved regular file to lint.");
  if (stat.size > maxSourceBytes) throw new Error("The saved file exceeds the 64 MiB lint limit.");
  return stat;
}

function sameRemoteSnapshot(before, after) {
  return before.size === after.size && before.mtime === after.mtime;
}

async function createRemoteLintFile(source, suffix) {
  const directory = await fs.mkdtemp(path.join(os.tmpdir(), "prettiest-remote-lint-"));
  try {
    await fs.chmod(directory, 0o700);
    const file = path.join(directory, `source${suffix}`);
    await fs.writeFile(file, source, { flag: "wx", mode: 0o600 });
    return {
      file,
      cleanup: () => fs.rm(directory, { recursive: true, force: true }),
    };
  } catch (error) {
    await fs.rm(directory, { recursive: true, force: true });
    throw error;
  }
}

async function getFileSnapshot(file) {
  // A path switched to a pipe must never block the extension host.
  const handle = await fs.open(file, constants.O_RDONLY | constants.O_NONBLOCK);
  try {
    const stat = await handle.stat({ bigint: true });
    if (!stat.isFile()) throw new Error("Select a saved regular file to lint.");
    if (stat.size > BigInt(maxSourceBytes)) throw new Error("The saved file exceeds the 64 MiB lint limit.");
    const prefix = Buffer.alloc(3);
    const { bytesRead } = await handle.read(prefix, 0, prefix.length, 0);
    if (bytesRead >= 2 && (prefix.readUInt16BE() === 0xfeff || prefix.readUInt16BE() === 0xfffe)) {
      throw new Error("Saved-file lint requires UTF-8 text.");
    }
    const bomBytes = bytesRead === 3 && prefix.equals(Buffer.from([0xef, 0xbb, 0xbf])) ? 3 : 0;
    return { stat, bomBytes, realFile: await fs.realpath(file) };
  } finally {
    await handle.close();
  }
}

function sameSnapshot(before, after) {
  return before.dev === after.dev && before.ino === after.ino && before.size === after.size
    && before.mtimeNs === after.mtimeNs && before.ctimeNs === after.ctimeNs;
}

function runLint(binary, args, signal) {
  return new Promise((resolve, reject) => {
    const child = spawn(binary, args, { stdio: ["ignore", "pipe", "ignore"], shell: false });
    const chunks = [];
    let byteLength = 0;
    let failure;
    let killTimer;
    function stop(message) {
      if (failure) return;
      failure = new Error(message);
      // SIGINT lets the CLI cancel and clean up its own companion processes.
      child.kill("SIGINT");
      killTimer = setTimeout(() => {
        if (child.exitCode === null && child.signalCode === null) child.kill("SIGKILL");
      }, 5000);
    }
    const cancel = () => stop("Lint was cancelled.");
    // The CLI allows providers two minutes to finish and reports partial results.
    const timeout = setTimeout(() => stop("The bundled lint command timed out."), 125000);
    signal.addEventListener("abort", cancel, { once: true });
    child.stdout.on("data", chunk => {
      if (failure) return;
      byteLength += chunk.length;
      if (byteLength > maxOutputBytes) {
        stop("Lint output exceeded the 16 MiB limit.");
        return;
      }
      chunks.push(chunk);
    });
    child.on("error", error => { failure ||= error; });
    child.on("close", (code, signalName) => {
      clearTimeout(timeout);
      clearTimeout(killTimer);
      signal.removeEventListener("abort", cancel);
      if (failure) return reject(failure);
      if (code !== 0 && code !== 1 && code !== 2) {
        return reject(new Error(`The bundled lint command stopped (${signalName || code}).`));
      }
      resolve({ code, stdout: Buffer.concat(chunks, byteLength).toString("utf8") });
    });
  });
}

function readReport(stdout, file, language) {
  let results;
  try {
    results = JSON.parse(stdout);
  } catch {
    throw new Error("The bundled lint command returned invalid JSON.");
  }
  const report = Array.isArray(results) && results.length === 1 && results[0];
  if (!report || report.scope !== "file" || report.target !== file || report.language !== language
      || !Array.isArray(report.findings) || !Array.isArray(report.providerFailures)
      || !Array.isArray(report.providers)) {
    throw new Error("The bundled lint command returned an unexpected saved-file report.");
  }
  return report;
}

function findingPosition(document, line, column, unit, offsets, roundUp = false) {
  if (!Number.isSafeInteger(line) || line < 1 || line > document.lineCount) return undefined;
  const character = Number.isSafeInteger(column) && column > 0 ? column - 1 : 0;
  if (unit === "byte" && character > 0) {
    const point = { line: line - 1, character, roundUp };
    const points = offsets.get(point.line) || [];
    points.push(point);
    offsets.set(point.line, points);
    return point;
  }
  return document.validatePosition(new vscode.Position(line - 1, character));
}

function convertBytePositions(document, offsets, bomBytes) {
  for (const [line, points] of offsets) {
    const text = document.lineAt(line).text;
    let character = 0;
    let byte = line === 0 ? bomBytes : 0;
    // Sorted requests keep each line prefix to a single scan, even when a
    // provider reports many findings on one unusually long line.
    for (const point of points.sort((a, b) => a.character - b.character)) {
      let adjustment = 0;
      while (character < text.length && byte < point.character) {
        const codePoint = text.codePointAt(character);
        const width = codePoint < 0x80 ? 1 : codePoint < 0x800 ? 2 : codePoint < 0x10000 ? 3 : 4;
        const codeUnits = width === 4 ? 2 : 1;
        if (byte + width > point.character) {
          if (point.roundUp) adjustment = codeUnits;
          break;
        }
        byte += width;
        character += codeUnits;
      }
      point.character = character + adjustment;
    }
  }
}

function mapFindings(findings, document, file, snapshot, outputChannel) {
  const points = new Map();
  const mapped = [];
  let unplaced = 0;
  for (const finding of findings.slice(0, maxDiagnostics)) {
    if (!finding || typeof finding.message !== "string" || typeof finding.provider !== "string") continue;
    const reportedFile = typeof finding.path === "string" && finding.path
      ? path.resolve(path.dirname(file), finding.path)
      : undefined;
    const unit = finding.columnUnit;
    const sameFile = reportedFile === file || reportedFile === snapshot.realFile;
    const start = sameFile && (unit === "byte" || unit === "utf16")
      ? findingPosition(document, finding.line, finding.column, unit, points)
      : undefined;
    if (!start) {
      if (++unplaced <= 20) outputChannel.appendLine(`  ${finding.provider}: ${finding.message}`);
      continue;
    }
    const end = findingPosition(document, finding.endLine, finding.endColumn, unit, points, true);
    mapped.push({ finding, start, end });
  }
  convertBytePositions(document, points, snapshot.bomBytes);

  return mapped.map(({ finding, start, end }) => {
    const from = new vscode.Position(start.line, start.character);
    const to = end && new vscode.Position(end.line, end.character);
    const range = new vscode.Range(from, to && !to.isBefore(from) ? to : from);
    const severity = finding.severity === "warning" ? vscode.DiagnosticSeverity.Warning
      : finding.severity === "information" ? vscode.DiagnosticSeverity.Information
        : finding.severity === "hint" ? vscode.DiagnosticSeverity.Hint : vscode.DiagnosticSeverity.Error;
    const diagnostic = new vscode.Diagnostic(range, finding.message, severity);
    diagnostic.source = `Prettiest Lint (${finding.provider})`;
    if (typeof finding.rule === "string" && finding.rule) diagnostic.code = finding.rule;
    let liveKey;
    if (finding.provider === "json-syntax" || finding.provider === "python-native") {
      liveKey = diagnosticKey(diagnostic);
    } else if (finding.provider === "terraform-hcl" && finding.rule === "hcl/syntax") {
      // The in-memory HCL parser labels prior locations "source.tf".
      const message = diagnostic.message.replaceAll(file + ":", "source.tf:")
        .replaceAll(snapshot.realFile + ":", "source.tf:");
      liveKey = diagnosticKey(diagnostic, "terraform-syntax", message);
    }
    if (isRemoteSSH(document.uri)) {
      diagnostic.message = diagnostic.message.replaceAll(snapshot.realFile + ":", document.uri.path + ":")
        .replaceAll(file + ":", document.uri.path + ":");
    }
    return { diagnostic, liveKey };
  });
}

function diagnosticKey(diagnostic, code = diagnostic.code, message = diagnostic.message) {
  const { start, end } = diagnostic.range;
  return JSON.stringify([
    code, message, start.line, start.character, end.line, end.character,
  ]);
}

function registerLint(context, outputChannel) {
  const binary = context.asAbsolutePath("bin/prettiest");
  const diagnostics = vscode.languages.createDiagnosticCollection("prettiest-lint");
  const reports = new Map();
  let currentRun;
  let processEnded;

  function invalidate(document) {
    const key = document.uri.toString();
    if (reports.delete(key)) diagnostics.delete(document.uri);
    if (currentRun?.document === document) currentRun.controller.abort();
  }

  function publish(uri) {
    const report = reports.get(uri.toString());
    if (!report) return;
    const live = new Set(vscode.languages.getDiagnostics(uri)
      .filter(existing => existing.source === "prettiest")
      .map(diagnostic => diagnosticKey(diagnostic)));
    const visible = report.findings
      .filter(({ liveKey }) => !live.has(liveKey))
      .map(({ diagnostic }) => diagnostic);
    // Our own collection also raises a diagnostic-change event.
    if (report.visible && report.visible.length === visible.length
        && visible.every((diagnostic, index) => diagnostic === report.visible[index])) return;
    report.visible = visible;
    diagnostics.set(uri, visible);
  }

  function warn(message) {
    void vscode.window.showWarningMessage(message, "Show Output").then(choice => {
      if (choice === "Show Output") outputChannel.show(true);
    });
  }

  const command = vscode.commands.registerCommand("prettiest.lintSavedFile", async () => {
    const document = vscode.window.activeTextEditor?.document;
    const remote = document && isRemoteSSH(document.uri);
    if (!document || document.isUntitled || (!remote && (document.uri.scheme !== "file" || document.uri.authority))) {
      void vscode.window.showWarningMessage("Prettiest lint needs a saved local or Remote SSH file.");
      return;
    }
    invalidate(document);
    if (document.isDirty) {
      void vscode.window.showWarningMessage("Save the file before running Prettiest lint.");
      return;
    }
    const inputPath = remote ? document.uri.path : path.resolve(document.uri.fsPath);
    const targetName = remote ? document.uri.toString() : inputPath;
    const fileName = remote ? path.posix.basename(document.uri.path) : path.basename(inputPath);
    const language = lintLanguage(document, inputPath);
    if (!language) {
      void vscode.window.showWarningMessage("Choose a JSON, Python, Terraform, Go, JavaScript or TypeScript file to lint.");
      return;
    }
    const suffix = remote ? terraformSuffix(inputPath) : undefined;
    if (remote && (language !== "terraform" || !suffix || path.posix.basename(inputPath).startsWith("."))) {
      void vscode.window.showWarningMessage("Remote SSH saved-file lint currently supports Terraform and Terraform variables.");
      return;
    }
    const provider = nativeProviders.get(language);
    const folder = vscode.workspace.getWorkspaceFolder(document.uri);
    if (!provider && (!vscode.workspace.isTrusted || folder?.uri.scheme !== "file")) {
      void vscode.window.showWarningMessage("Open the Go, JavaScript or TypeScript file in a trusted workspace to lint it.");
      return;
    }

    currentRun?.controller.abort();
    const run = { document, version: document.version, controller: new AbortController() };
    currentRun = run;
    const { signal } = run.controller;
    const isCurrent = () => currentRun === run && !signal.aborted
      && !document.isClosed && !document.isDirty && document.version === run.version;
    const name = fileName;
    let file = inputPath;
    let snapshot;
    let remoteStat;
    let cleanupTemporary = async () => {};
    try {
      await processEnded?.catch(() => {});
      if (!isCurrent()) return;
      if (remote) {
        const saved = await getRemoteSnapshot(document.uri);
        remoteStat = saved.stat;
        const temporary = await createRemoteLintFile(saved.source, suffix);
        file = temporary.file;
        cleanupTemporary = temporary.cleanup;
        snapshot = await getFileSnapshot(file);
      } else {
        snapshot = await getFileSnapshot(file);
      }
      const args = ["lint", "--json", "--language", language];
      if (!provider) {
        const workspace = await fs.realpath(folder.uri.fsPath);
        const relative = path.relative(workspace, snapshot.realFile);
        if (relative === ".." || relative.startsWith(`..${path.sep}`) || path.isAbsolute(relative)) {
          throw new Error("The saved file resolves outside the trusted workspace folder.");
        }
        args.push("--project-root", workspace);
      } else {
        args.push("--provider", provider);
      }
      if (!isCurrent()) return;
      if (!provider && (!vscode.workspace.isTrusted
          || vscode.workspace.getWorkspaceFolder(document.uri)?.uri.toString() !== folder.uri.toString())) {
        throw new Error("The workspace changed before lint could start.");
      }
      args.push("--", file);
      outputChannel.appendLine(`Prettiest lint started for ${targetName}`);
      processEnded = runLint(binary, args, signal);
      const { code, stdout } = await processEnded;
      if (!isCurrent()) return;
      if (remote) {
        const after = await getRemoteFileStat(document.uri);
        if (!sameRemoteSnapshot(remoteStat, after)) throw new Error("The saved file changed during lint. Run lint again.");
      } else {
        const after = await fs.stat(file, { bigint: true });
        if (!sameSnapshot(snapshot.stat, after)) throw new Error("The saved file changed during lint. Run lint again.");
      }
      if (!isCurrent()) return;

      const report = readReport(stdout, file, language);
      if (report.error) outputChannel.appendLine(`  ${report.error}`);
      for (const failure of report.providerFailures) {
        outputChannel.appendLine(`  ${failure.provider}: ${failure.message}`);
      }
      const findings = mapFindings(report.findings, document, file, snapshot, outputChannel);
      if (findings.length > 0) {
        if (reports.size >= maxRetainedReports) {
          const [oldestKey, oldest] = reports.entries().next().value;
          reports.delete(oldestKey);
          diagnostics.delete(oldest.uri);
        }
        reports.set(document.uri.toString(), { uri: document.uri, findings });
        publish(document.uri);
      }
      const unmapped = report.findings.length - findings.length;
      if (unmapped > 0) outputChannel.appendLine(`  ${unmapped} finding(s) could not be placed in Problems.`);
      const count = report.findings.length;
      const complete = code === (count > 0 ? 1 : 0) && !report.error && report.providerFailures.length === 0
        && report.providers.length > 0 && report.providers.every(result => result?.completed === true);
      outputChannel.appendLine(`Prettiest lint ${complete ? "finished" : "incomplete"} for ${targetName} with ${count} finding(s).`);
      if (!complete || unmapped > 0) {
        warn(`Prettiest lint ${complete ? "could not place all findings" : "was incomplete"} for ${name} (${count} finding(s)).`);
      } else {
        void vscode.window.showInformationMessage(`Prettiest lint found ${count === 0 ? "no findings" : `${count} finding(s)`} in ${name}.`);
      }
    } catch (error) {
      if (!isCurrent()) return;
      outputChannel.appendLine(`Prettiest lint failed for ${targetName}: ${error.message}`);
      warn(`Prettiest lint failed for ${name}.`);
    } finally {
      try {
        await cleanupTemporary();
      } catch (error) {
        outputChannel.appendLine(`Prettiest could not remove its temporary lint input: ${error.message}`);
        warn(`Prettiest could not clean up the temporary lint input for ${name}.`);
      }
      if (currentRun === run) {
        currentRun = undefined;
        processEnded = undefined;
      }
    }
  });

  context.subscriptions.push(
    diagnostics,
    command,
    vscode.workspace.onDidChangeTextDocument(({ document, contentChanges }) => {
      if (contentChanges.length > 0 || document.isDirty) invalidate(document);
    }),
    vscode.workspace.onDidCloseTextDocument(invalidate),
    vscode.languages.onDidChangeDiagnostics(({ uris }) => uris.forEach(publish)),
    { dispose: () => currentRun?.controller.abort() },
  );
}

module.exports = { registerLint };
