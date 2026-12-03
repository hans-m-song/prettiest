"use strict";

// VS Code loads this module via --extensionTestsPath in an isolated profile.
const assert = require("node:assert/strict");
const vscode = require("vscode");

async function editorResults(command, ...args) {
  const deadline = Date.now() + 20_000;
  do {
    const results = await vscode.commands.executeCommand(command, ...args);
    if (results?.length) return results;
    // The client registers its providers after the LSP initialization response.
    await new Promise(resolve => setTimeout(resolve, 100));
  } while (Date.now() < deadline);
  throw new Error("Timed out waiting for " + command);
}

exports.run = async function run() {
  const extension = vscode.extensions.getExtension("prettiest-local.prettiest");
  assert.ok(extension, "Prettiest must be installed in the test profile");
  await extension.activate();

  const go = await vscode.workspace.openTextDocument({
    language: "go",
    content: "package demo\nconst chosen = 41\nvar value = chosen\nvar next = chosen + 1\n",
  });
  await vscode.window.showTextDocument(go);
  const outline = await editorResults("vscode.executeDocumentSymbolProvider", go.uri);
  assert.ok(outline.some(symbol => symbol.name === "chosen"));

  const use = new vscode.Position(2, 16);
  const definitions = await editorResults("vscode.executeDefinitionProvider", go.uri, use);
  assert.ok(definitions.some(location =>
    (location.targetUri || location.uri).toString() === go.uri.toString() &&
    (location.targetSelectionRange || location.range).start.line === 1));
  const references = await editorResults("vscode.executeReferenceProvider", go.uri, use);
  const lines = references.filter(location => location.uri.toString() === go.uri.toString())
    .map(location => location.range.start.line);
  assert.ok(lines.includes(2) && lines.includes(3), "both uses should appear");

  const json = await vscode.workspace.openTextDocument({
    language: "json",
    content: '{"outer":{"child":1}}',
  });
  await vscode.window.showTextDocument(json);
  const properties = await editorResults("vscode.executeDocumentSymbolProvider", json.uri);
  assert.ok(properties.some(symbol =>
    symbol.name === "outer" && symbol.children?.some(child => child.name === "child")));
};
