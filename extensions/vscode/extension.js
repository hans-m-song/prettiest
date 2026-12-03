"use strict";

const vscode = require("vscode");
const { CompletionRequest, FileChangeType, LanguageClient, State, TransportKind } = require("vscode-languageclient/node");
const { createSSHMirror } = require("./ssh-mirror");
const { registerLint } = require("./lint");

const { createSchemaCache } = require("./schema-cache");

let schemaCache;
let client;
let mirror;

function isSSHRemote(uri) {
  return uri.scheme === "vscode-remote" && uri.authority.startsWith("ssh-remote+") &&
    uri.authority.length > "ssh-remote+".length;
}

function isSSHRemoteTerraformSource(uri) {
  return isSSHRemote(uri) && uri.path.endsWith(".tf");
}

function languageSelector(languages, remoteEnabled) {
  return languages.flatMap(language => {
    const selectors = ["file", "untitled"].map(scheme => ({ language, scheme }));
    if (remoteEnabled && language === "terraform") {
      selectors.push({ language, scheme: "vscode-remote", pattern: "**/*.tf" });
    } else if (remoteEnabled && language === "terraform-vars") {
      selectors.push({ language, scheme: "vscode-remote", pattern: "**/*.tfvars" });
    }
    return selectors;
  });
}

function uriToProtocol(uri) {
  return mirror ? mirror.toProtocol(uri) : uri.toString();
}

function uriFromProtocol(uri) {
  return mirror ? mirror.fromProtocol(uri) : vscode.Uri.parse(uri);
}

async function activate(context) {
  const buffer = context.extension.packageJSON.prettiestBufferLanguages || {};
  const bufferCompletionLanguages = buffer.lspCompletion || [];
  const bufferHoverLanguages = buffer.lspHover || [];
  const bufferNavigationLanguages = buffer.lspDefinition || [];
  const outputChannel = vscode.window.createOutputChannel("Prettiest");
  const log = message => outputChannel.appendLine(`[${new Date().toISOString()}] ${message}`);
  let completionSequence = 0;
  log(`Starting Prettiest ${context.extension.packageJSON.version} (${vscode.env.remoteName === "ssh-remote" ? "SSH" : "local"})`);
  context.subscriptions.push(
    outputChannel,
    vscode.commands.registerCommand("prettiest.showOutput", () => outputChannel.show(true)),
  );
  registerLint(context, outputChannel);

  const watcher = vscode.workspace.createFileSystemWatcher("**/*.tf");
  context.subscriptions.push(watcher);

  // Packaging selects languages from the bundled server's capability inventory.
  const languages = context.extension.packageJSON.activationEvents
    .filter(event => event.startsWith("onLanguage:"))
    .map(event => event.slice("onLanguage:".length));

  if (vscode.env.remoteName === "ssh-remote") {
    try {
      mirror = await createSSHMirror(context, outputChannel, async protocolURIstrings => {
        if (!client || client.state === State.Stopped) return;
        await client.sendNotification("workspace/didChangeWatchedFiles", {
          changes: protocolURIstrings.map(uri => ({ uri, type: FileChangeType.Changed })),
        });
      });
    } catch (error) {
      outputChannel.appendLine(`Remote Terraform mirror is unavailable: ${error.message || error}`);
    }
  }

  const remoteNavigationSelector = [{ language: "terraform", scheme: "file" }];
  const remoteFeatureSelector = mirror
    ? [...remoteNavigationSelector, { language: "terraform", scheme: "vscode-remote", pattern: "**/*.tf" }]
    : remoteNavigationSelector;

  schemaCache = createSchemaCache(context, outputChannel, async (root, filename, callers, wanted, exported, canExport) => {
    if (client?.state !== State.Running) return;
    await client.sendNotification("prettiest/terraformSchemaCache", {
      rootUri: uriToProtocol(root),
      cacheUri: filename ? vscode.Uri.file(filename).toString() : "",
      removed: filename === null,
      callers: callers?.map(uriToProtocol),
      wanted,
      exported,
      canExport,
    });
  }, lockfile => client.sendRequest("prettiest/terraformLockVersions", { lockfile }));
  outputChannel.appendLine("Terraform provider schema cache: " + schemaCache.directory);
  function observe(document) {
    if (document?.languageId === "terraform" || document?.languageId === "terraform-vars") {
      if (client?.state === State.Running && mirror && isSSHRemote(document.uri)) mirror.completionMode(document.uri);
      if (document.uri.scheme === "file" || (mirror && isSSHRemote(document.uri))) schemaCache.observe(document.uri);
    }
  }

  client = new LanguageClient(
    "prettiest",
    "Prettiest",
    {
      command: context.asAbsolutePath("bin/prettiest"),
      args: ["lsp"],
      transport: TransportKind.stdio,
      options: { cwd: context.extensionPath },
    },
    {
      documentSelector: languageSelector(languages, !!mirror),
      synchronize: { fileEvents: watcher },
      initializationOptions: () => ({
        terraformWorkspaceFiles: vscode.workspace.isTrusted,
        terraformWatchedFiles: true,
        terraformSchemaDirectory: vscode.Uri.file(schemaCache.directory).toString(),
        terraformRemoteMirrorBase: mirror?.baseURI,
      }),
      uriConverters: {
        code2Protocol: uri => uriToProtocol(uri),
        protocol2Code: uri => uriFromProtocol(uri),
      },
      middleware: {
        workspace: {
          async didChangeWatchedFile(event, next) {
            // URI converters map mirror paths back to their remote source so
            // this watcher cannot invalidate files before the mirror syncs them.
            if (uriFromProtocol(event.uri).scheme !== "file") return;
            return next(event);
          },
        },
        async provideCompletionItem(document, position, context, token, next) {
          if (token.isCancellationRequested) return null;
          const remote = isSSHRemote(document.uri);
          const mode = remote ? mirror?.completionMode(document.uri) : "ready";
          if (!mode || mode === "blocked") return null;
          if (!remote && !bufferCompletionLanguages.includes(document.languageId) && document.uri.scheme !== "file") return null;
          const label = `completion #${++completionSequence} ${document.languageId} ${remote ? "ssh" : document.uri.scheme} ${mode}`;
          const tracing = vscode.workspace.getConfiguration("prettiest").get("trace.server", "off") !== "off";
          const start = Date.now();
          let slow = false;
          if (tracing) log(`${label} requested`);
          const timer = setTimeout(() => {
            slow = true;
            log(`WARN ${label} still waiting for the language server after ${Date.now() - start} ms`);
          }, 1000);
          try {
            let result;
            if (mode === "buffer") {
              const params = client.code2ProtocolConverter.asCompletionParams(document, position, context);
              params.prettiestBufferOnly = true;
              const response = await client.sendRequest(CompletionRequest.type, params, token);
              if (!token.isCancellationRequested && response) {
                const list = Array.isArray(response) ? { items: response } : response;
                result = await client.protocol2CodeConverter.asCompletionResult({ ...list, isIncomplete: true }, undefined, token);
              }
            } else {
              result = await next(document, position, context, token);
            }
            if (tracing || slow) log(`${label} ${token.isCancellationRequested ? "cancelled" : "returned " + (result?.items?.length ?? result?.length ?? 0) + " items"} in ${Date.now() - start} ms`);
            return token.isCancellationRequested ? null : result;
          } catch (error) {
            if (!token.isCancellationRequested) log(`WARN ${label} failed after ${Date.now() - start} ms (code ${typeof error?.code === "number" ? error.code : "unknown"})`);
            if (mode !== "buffer") throw error;
            return client.handleFailedRequest(CompletionRequest.type, token, error, null);
          } finally {
            clearTimeout(timer);
          }
        },
        async provideHover(document, position, token, next) {
          if (bufferHoverLanguages.includes(document.languageId)) return token?.isCancellationRequested ? null : next(document, position, token);
          if (!(await ensureNavigationReady(document.uri, token))) return null;
          return next(document, position, token);
        },
        async provideDefinition(document, position, token, next) {
          if (bufferNavigationLanguages.includes(document.languageId)) {
            return token?.isCancellationRequested ? null : next(document, position, token);
          }
          if (!(await ensureNavigationReady(document.uri, token))) return null;
          return next(document, position, token);
        },
        async provideReferences(document, position, options, token, next) {
          if (bufferNavigationLanguages.includes(document.languageId)) {
            return token?.isCancellationRequested ? null : next(document, position, options, token);
          }
          if (!(await ensureNavigationReady(document.uri, token))) return null;
          return next(document, position, options, token);
        },
        async provideCodeLenses(document, token, next) {
          if (bufferNavigationLanguages.includes(document.languageId)) return token?.isCancellationRequested ? null : next(document, token);
          if (!(await ensureNavigationReady(document.uri, token))) return null;
          return next(document, token);
        },
      },
      outputChannel,
      traceOutputChannel: outputChannel,
    },
  );

  async function ensureNavigationReady(uri, token, includeVars = false) {
    if (token?.isCancellationRequested) return false;
    if (uri.scheme !== "vscode-remote") return uri.scheme === "file";
    if (!mirror || !(isSSHRemoteTerraformSource(uri) || (includeVars && isSSHRemote(uri) && uri.path.endsWith(".tfvars")))) return false;
    try {
      await mirror.ready(uri);
      return !token?.isCancellationRequested && client.state !== State.Stopped;
    } catch (error) {
      outputChannel.appendLine(`Remote Terraform navigation is unavailable: ${error.message || error}`);
      return false;
    }
  }

  // Scope static providers to the languages supported by each server method.
  client.registerFeature({
    fillClientCapabilities() {},
    initialize(capabilities) {
      const terraform = remoteFeatureSelector;
      const completions = [...terraform, ...languageSelector(bufferCompletionLanguages, false)];
      const definitionsAndReferences = [...terraform, ...languageSelector(bufferNavigationLanguages, false)];
      const providers = [
        ["formatting", capabilities.documentFormattingProvider, languageSelector(context.extension.packageJSON.prettiestFormattingLanguages || languages, !!mirror)],
        ["rangeFormatting", capabilities.documentRangeFormattingProvider,
          languageSelector(context.extension.packageJSON.prettiestRangeLanguages || ["json"], !!mirror)],
        ["completion", capabilities.completionProvider,
          [...completions, { language: "terraform-vars", scheme: "file" },
            ...(mirror ? [{ language: "terraform-vars", scheme: "vscode-remote", pattern: "**/*.tfvars" }] : [])]],
        ["documentSymbol", capabilities.documentSymbolProvider, languageSelector(context.extension.packageJSON.prettiestOutlineLanguages || ["terraform", "go", "json"], !!mirror)],
        ["hover", capabilities.hoverProvider, [...terraform, ...languageSelector(bufferHoverLanguages, false)]],
        ["semanticTokens", capabilities.semanticTokensProvider, [...terraform, ...languageSelector(buffer.lspSemanticTokens || [], false)]],
        ["definition", capabilities.definitionProvider, definitionsAndReferences],
        ["references", capabilities.referencesProvider, definitionsAndReferences],
        ["codeLens", capabilities.codeLensProvider, definitionsAndReferences],
      ];
      for (const [method, supported, documentSelector] of providers) {
        if (!supported) continue;
        const feature = client.getFeature("textDocument/" + method);
        feature.clear();
        feature.register({ id: "prettiest-" + method, registerOptions: { ...(typeof supported === "object" ? supported : {}), documentSelector } });
      }
    },
    clear() {},
    getState() { return { kind: "static" }; },
  });

  context.subscriptions.push(
    client.onNotification("prettiest/terraformSchemaUse", ({ documentUri, rootUri, provider, version, needsExport }) => {
      if (typeof documentUri !== "string" || typeof rootUri !== "string" || !vscode.workspace.isTrusted) return;
      return Promise.resolve(schemaCache.use(uriFromProtocol(documentUri), uriFromProtocol(rootUri),
        provider, version, needsExport === true)).catch(error => outputChannel.appendLine(String(error)));
    }),
    vscode.workspace.onDidChangeConfiguration(event => {
      if (event.affectsConfiguration("prettiest.terraform.autoRefreshProviderSchemas")) {
        vscode.workspace.textDocuments.forEach(observe);
      }
    }),
    vscode.workspace.onDidOpenTextDocument(observe),
    vscode.workspace.onDidSaveTextDocument(observe),
    vscode.window.onDidChangeActiveTextEditor(editor => observe(editor?.document)),
    client.onDidChangeState(({ newState }) => {
      log(`Language client state: ${State[newState] ?? newState}`);
      if (newState === State.Running) {
        schemaCache.replay().catch(error => outputChannel.appendLine(String(error)));
        vscode.workspace.textDocuments.forEach(observe);
      }
    }),
    vscode.commands.registerCommand("prettiest.refreshProviderSchemas", async () => {
      const doc = vscode.window.activeTextEditor?.document;
      if (!doc || !["terraform", "terraform-vars"].includes(doc.languageId)) {
        return vscode.window.showInformationMessage("Open a Terraform file to refresh its provider schemas.");
      }
      if (isSSHRemote(doc.uri) && !mirror) {
        return vscode.window.showWarningMessage("The remote Terraform workspace is unavailable. See the Prettiest Output channel.");
      }
      try {
        const exported = await schemaCache.refresh(doc.uri);
        outputChannel.appendLine(exported ? "Terraform provider schemas refreshed." :
          "Terraform schema discovery refreshed. Provider schemas will be selected as needed.");
      } catch (error) {
        outputChannel.appendLine("[Terraform schema refresh] " + String(error.message || error));
        const action = await vscode.window.showWarningMessage("Terraform provider schema refresh failed. See Prettiest Output for details.", "Show Output");
        if (action === "Show Output") outputChannel.show(true);
      }
    }),
    vscode.workspace.onDidGrantWorkspaceTrust(() =>
      client.sendNotification("prettiest/terraformWorkspaceTrust", { trusted: true }).then(() => vscode.workspace.textDocuments.forEach(observe)).catch(error => {
        outputChannel.appendLine(`Could not update Terraform workspace trust: ${error.message || error}`);
      })),
    vscode.commands.registerCommand("prettiest.showTerraformReferences", showDocumentReferences),
    vscode.commands.registerCommand("prettiest.showDocumentReferences", showDocumentReferences),
  );

  async function showDocumentReferences(uri, position) {
      if (typeof uri !== "string" || !Number.isInteger(position?.line) ||
          !Number.isInteger(position?.character)) return;
      const source = uriFromProtocol(uri);
      if (source.scheme === "vscode-remote") {
        if (!mirror || !isSSHRemoteTerraformSource(source)) return;
        if (!(await ensureNavigationReady(source))) return;
      }
      const locations = await client.sendRequest("textDocument/references", {
        textDocument: { uri: uriToProtocol(source) },
        position,
        context: { includeDeclaration: false },
      });
      await vscode.commands.executeCommand("editor.action.showReferences",
        source, new vscode.Position(position.line, position.character),
        (locations || []).map(location => client.protocol2CodeConverter.asLocation(location)));
  }

  const starting = Date.now();
  const startupWarning = setTimeout(() => log("WARN Still waiting for language client initialization after 3 seconds"), 3000);
  try {
    await client.start();
    log(`Language client initialized in ${Date.now() - starting} ms`);
  } catch (error) {
    log(`ERROR Language client initialization failed after ${Date.now() - starting} ms`);
    throw error;
  } finally {
    clearTimeout(startupWarning);
  }
  vscode.workspace.textDocuments.forEach(observe);
  void schemaCache.start().catch(error => outputChannel.appendLine(String(error)));
}

async function deactivate() {
  if (schemaCache) await schemaCache.dispose();
  if (mirror) {
    await mirror.dispose();
    mirror = undefined;
  }
  if (client) {
    await client.dispose();
    client = undefined;
  }
}

module.exports = { activate, deactivate };
