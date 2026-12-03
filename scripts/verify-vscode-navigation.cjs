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

  const samples = [
    ["python", "class Engine:\n    pass", "Engine"],
    ["markdown", "# Engine\n", "Engine"],
    ["html", "<main><span></span></main>", "main"],
    ["css", ".engine { color: red }", ".engine"],
    ["toml", "[engine]\nport=80", "engine"],
    ["yaml", "engine: true", "engine"],
    ["ansible", "engine: true", "engine"],
    ["swift", "struct Engine {}", "Engine"],
    ["typescript", "interface Engine {}", "Engine"],
    ["javascript", "class Engine {}", "Engine"],
    ["javascriptreact", "function Engine() {return <b/>}", "Engine"],
  ];
  for (const [language, content, name] of samples) {
    const document = await vscode.workspace.openTextDocument({ language, content });
    await vscode.window.showTextDocument(document);
    const symbols = await editorResults("vscode.executeDocumentSymbolProvider", document.uri);
    assert.ok(symbols.some(symbol => symbol.name.includes(name)), language + " outline");
  }

  const typed = await vscode.workspace.openTextDocument({language:"go", content:"package demo\n// Count tracks requests.\nconst Count = 7\ntype Box struct { Size int }\nfunc use(b Box) { _ = Count; _ = b.Size }\n"});
  await vscode.window.showTextDocument(typed);
  const usage = typed.lineAt(4).text;
  const hovers = await editorResults("vscode.executeHoverProvider", typed.uri, new vscode.Position(4, usage.indexOf("Count") + 1));
  assert.ok(hovers.some(hover => hover.contents.some(part => (part.value || part).replaceAll("&nbsp;", " ").includes("Count tracks requests."))));
  const choices = await vscode.commands.executeCommand("vscode.executeCompletionItemProvider", typed.uri, new vscode.Position(4, usage.indexOf(".Size") + 1));
  assert.ok(choices.items.some(item => (item.label.label || item.label) === "Size"));
  const tokens = await vscode.commands.executeCommand("vscode.provideDocumentSemanticTokens", typed.uri);
  assert.ok(tokens?.data?.length, "Go typed semantic tokens");

  const yaml = await vscode.workspace.openTextDocument({language: "yaml", content: "base: &engine 1\ncopy: *engine\nother: &unused 2\n"});
  await vscode.window.showTextDocument(yaml);
  const anchor = await editorResults("vscode.executeDefinitionProvider", yaml.uri, new vscode.Position(1, 8));
  assert.ok(anchor.some(item => (item.targetSelectionRange || item.range).start.line === 0));
  const uses = await editorResults("vscode.executeReferenceProvider", yaml.uri, new vscode.Position(0, 8));
  assert.ok(uses.some(item => item.range.start.line === 1));
  const lenses = await editorResults("vscode.executeCodeLensProvider", yaml.uri);
  assert.deepEqual(lenses.map(item => item.command?.title), ["1 reference"]);

  const navigationSamples = [
    ["swift", "func speed(_ n: Int) -> Int { n }\nlet measured = speed(2)", 1, 17, 0],
    ["toml", "[engine]\n[engine.parts]\ncount = 1", 1, 3, 0],
    ["javascript", "const engine = 2;\nlet speed = engine;", 1, 13, 0],
    ["javascriptreact", "function Engine() { return <b/>; }\nconst el = <Engine/>;", 1, 13, 0],
    ["typescript", "type Engine = number;\nconst size: Engine = 2;", 1, 14, 0],
    ["css", ":root { --engine: red; }\na { color: var(--engine); }", 1, 18, 0],
    ["json", '{"$defs":{"engine":{"type":"integer"}},\n"$ref":"#/$defs/engine"}', 1, 18, 0],
    ["python", "def engine():\n    'Engine docs.'\n    return 42\nresult = engine()", 3, 11, 0],
    ["html", "<h1 id='engine'>Hi</h1>\n<a href='#engine'>go</a>", 1, 11, 0],
    ["markdown", "# Engine\n[go](#engine)", 1, 7, 0],
  ];
  for (const [language, content, line, column, declarationLine] of navigationSamples) {
    const document = await vscode.workspace.openTextDocument({ language, content });
    await vscode.window.showTextDocument(document);
    const definitions = await editorResults("vscode.executeDefinitionProvider", document.uri, new vscode.Position(line, column));
    assert.ok(definitions.some(item => (item.targetUri || item.uri).toString() === document.uri.toString()
      && (item.targetSelectionRange || item.range).start.line === declarationLine), language + " definition");
    const counts = await editorResults("vscode.executeCodeLensProvider", document.uri);
    assert.ok(counts.some(lens => lens.command?.title === "1 reference in this file"), language + " reference count");
  }

  const markdown = await vscode.workspace.openTextDocument({ language: "markdown", content: "# Engine\n[link](#en)" });
  const fragments = await vscode.commands.executeCommand("vscode.executeCompletionItemProvider", markdown.uri, new vscode.Position(1, 10));
  assert.ok(fragments.items.some(item => (item.label.label || item.label) === "#engine"), "Markdown fragment completion");
  const yamlTokens = await vscode.commands.executeCommand("vscode.provideDocumentSemanticTokens", yaml.uri);
  assert.ok(yamlTokens?.data?.length, "YAML semantic highlighting");

  const toml = await vscode.workspace.openTextDocument({ language: "toml", content: "[server]\nport = 8080" });
  const tomlHover = await editorResults("vscode.executeHoverProvider", toml.uri, new vscode.Position(1, 2));
  const hoverText = hover => hover.contents.map(part => (part.value || part).replaceAll("&nbsp;", " ")).join(" ");
  assert.ok(tomlHover.some(hover => hoverText(hover).includes("server") && hoverText(hover).includes("integer")), "TOML path and type");

  const completionSamples = [
    ["swift", "func compute(_ amount: Int) -> Int { return amo }", 0, "func compute(_ amount: Int) -> Int { return amo".length, "amount"],
    ["html", '<h1 id="target"></h1>\n<a href="#tar', 1, '<a href="#tar'.length, "#target"],
    ["css", ":root { --primary: red; }\n.x { color: var(--pri", 1, ".x { color: var(--pri".length, "--primary"],
    ["typescript", "type Engine = number;\nconst size: Eng = 1;", 1, 15, "Engine"],
    ["javascript", "const engine = 2;\nconst value = eng;", 1, 17, "engine"],
    ["python", "def probe(argument):\n    return argu", 1, 15, "argument"],
    ["json", '{"$defs":{"engine":{"type":"integer"}},\n"$ref":"#/$defs/en"}', 1, 18, "#/$defs/engine"],
  ];
  for (const [language, content, line, col, name] of completionSamples) {
    const document = await vscode.workspace.openTextDocument({ language, content });
    await vscode.window.showTextDocument(document);
    const choices = await vscode.commands.executeCommand("vscode.executeCompletionItemProvider", document.uri, new vscode.Position(line, col));
    assert.ok(choices.items.some(item => (item.label.label || item.label) === name), language + " completion");
  }
  const script = await vscode.workspace.openTextDocument({ language: "typescript", content: "/** Compute speed. */\nfunction speed() { return 7; }\nspeed();" });
  const scriptHovers = await editorResults("vscode.executeHoverProvider", script.uri, new vscode.Position(2, 2));
  assert.ok(scriptHovers.some(hover => hoverText(hover).includes("Compute speed.")), "TypeScript JSDoc");
};
