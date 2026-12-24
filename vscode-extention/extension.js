'use strict';
const vscode = require('vscode');
const fs = require('fs');
const path = require('path');
const { complete } = require('./completions');
const { findExecutable, runCheck, toRange, toMessage } = require('./diagnostics');

const KINDS = {
  keyword: vscode.CompletionItemKind.Keyword,
  type: vscode.CompletionItemKind.TypeParameter,
  enum: vscode.CompletionItemKind.Enum,
  'enum-member': vscode.CompletionItemKind.EnumMember,
  struct: vscode.CompletionItemKind.Struct,
  function: vscode.CompletionItemKind.Function,
  method: vscode.CompletionItemKind.Method,
  field: vscode.CompletionItemKind.Field,
  variable: vscode.CompletionItemKind.Variable,
  class: vscode.CompletionItemKind.Class,
  module: vscode.CompletionItemKind.Module,
};

function activate(context) {
  const provider = {
    provideCompletionItems(document, position, _token, ctx) {
      const before = document.lineAt(position.line).text.slice(0, position.character);
      const trigger = ctx.triggerKind === vscode.CompletionTriggerKind.TriggerCharacter ? ctx.triggerCharacter : '';
      // Modules are looked up next to the file being edited.
      const readLocal = (name) => {
        try {
          return fs.readFileSync(path.join(path.dirname(document.uri.fsPath), `${name}.ds`), 'utf8');
        } catch {
          return null;
        }
      };
      const answers = complete({ text: document.getText(), line: position.line, before, trigger, readLocal });
      return answers.map((a, index) => {
        const entry = new vscode.CompletionItem(a.label, KINDS[a.kind] ?? vscode.CompletionItemKind.Text);
        entry.detail = a.detail || undefined;
        if (a.insertText) entry.insertText = a.snippet ? new vscode.SnippetString(a.insertText) : a.insertText;
        entry.sortText = String(index).padStart(4, '0');
        return entry;
      });
    },
  };
  context.subscriptions.push(vscode.languages.registerCompletionItemProvider('dannyscript', provider, '.', ' ', '/'));
  startDiagnostics(context);
}

// startDiagnostics shows syntax errors as squiggles while you edit. It asks
// "dscript check" about the text in the editor, saved or not.
function startDiagnostics(context) {
  const collection = vscode.languages.createDiagnosticCollection('dannyscript');
  const timers = new Map();
  let warned = false;

  const executable = () => {
    const configured = vscode.workspace.getConfiguration('dannyscript').get('executablePath');
    const folders = (vscode.workspace.workspaceFolders || []).map((f) => f.uri.fsPath);
    return findExecutable(configured, folders);
  };

  async function check(document) {
    if (document.languageId !== 'dannyscript') return;
    const exe = executable();
    if (!exe) {
      if (!warned) {
        warned = true;
        vscode.window.showWarningMessage(
          'DannyScript: to show errors, build the checker with "go build -o dscript ./cmd/dscript" inside DannyScript/language, or set dannyscript.executablePath.');
      }
      return;
    }
    const version = document.version;
    try {
      const problems = await runCheck(exe, document.getText(), document.uri.fsPath);
      if (document.version !== version) return; // the text changed while checking
      const lines = document.getText().split('\n');
      collection.set(document.uri, problems.map((p) => {
        const r = toRange(p, lines);
        const range = new vscode.Range(r.startLine, r.startCharacter, r.endLine, r.endCharacter);
        const diagnostic = new vscode.Diagnostic(range, toMessage(p), vscode.DiagnosticSeverity.Error);
        diagnostic.source = 'dannyscript';
        return diagnostic;
      }));
    } catch (err) {
      collection.delete(document.uri);
    }
  }

  const later = (document) => {
    clearTimeout(timers.get(document.uri.toString()));
    timers.set(document.uri.toString(), setTimeout(() => check(document), 300));
  };

  context.subscriptions.push(
    collection,
    vscode.workspace.onDidOpenTextDocument(check),
    vscode.workspace.onDidSaveTextDocument(check),
    vscode.workspace.onDidChangeTextDocument((e) => {
      if (vscode.workspace.getConfiguration('dannyscript').get('checkOnType')) later(e.document);
    }),
    vscode.workspace.onDidCloseTextDocument((d) => collection.delete(d.uri)),
  );
  vscode.workspace.textDocuments.forEach(check);
}

function deactivate() {}

module.exports = { activate, deactivate };
