'use strict';
// The completion logic for DannyScript. It has no dependency on VS Code, so
// it can be tested with plain node. extension.js turns its answers into
// VS Code completion items.

const KEYWORDS = [
  'define', 'as', 'by', 'set', 'call', 'from', 'import', 'with', 'which',
  'receives', 'returns', 'and', 'or', 'not', 'do', 'if', 'else', 'loop',
  'while', 'forever', 'for', 'each', 'in', 'to', 'match', 'when', 'otherwise',
  'exit', 'function', 'restart', 'add', 'change', 'at', 'has', 'one', 'of',
  'mutable', 'panic', 'self', 'is', 'less', 'greater', 'than', 'equals',
  'comment', 'True', 'False',
];

const TYPES = ['integer', 'decimal', 'string', 'boolean'];

// The built-in libraries and what they hold. This mirrors the evaluator.
const SYSTEM = {
  'system/io': {
    Stdout: { PrintLine: 'write a line', PrintError: 'write an error with its stack' },
    Stderr: { PrintLine: 'write a line to standard error', PrintError: 'write an error with its stack' },
    Stdin: { ReadLine: 'read a line, given a prompt' },
  },
  'system/filesystem': {
    Directory: { GetFilesAndFolders: 'the names of the files and folders in a folder, can fail' },
  },
  'system/types': {
    Integer: { fromString: 'text to integer, can fail' },
    List: { Empty: 'a new empty list' },
    Map: { Empty: 'a new empty map' },
  },
};

// The fields of each File that GetFilesAndFolders returns. Keep in step with
// newFile in language/evaluator/evaluator.go.
const FILE_FIELDS = { Name: 'string', Parent: 'string', Size: 'integer', IsFolder: 'boolean' };

const RESULT_PARTS = {
  IsOk: 'True when there is a value',
  Value: 'the value, only after checking IsOk',
  Error: 'the error, only when IsOk is False',
  Message: 'the error text',
  Stack: 'where the error was made',
  Cause: 'the error this one wraps',
  HasCause: 'True when the error wraps another',
  Text: 'the text of an enum case',
};

const indentOf = (line) => /^\s*/.exec(line)[0].length;
const isBlank = (line) => line.trim() === '';

// parse reads the definitions in a file: enums, structs, methods, functions,
// variables and imports. It reads lines, not a full syntax tree, so it keeps
// working while the file is half typed.
function parse(text) {
  const lines = text.split(/\r?\n/);
  const out = { enums: {}, structs: { File: FILE_FIELDS }, methods: {}, funcs: {}, vars: {}, imports: {} };

  const children = (i) => {
    const base = indentOf(lines[i]);
    const found = [];
    for (let j = i + 1; j < lines.length; j++) {
      if (isBlank(lines[j])) continue;
      if (indentOf(lines[j]) <= base) break;
      found.push(lines[j]);
    }
    return found;
  };

  lines.forEach((line, i) => {
    let m;
    if ((m = /^\s*from\s+([\w/]+)\s+import\s+(.*)$/.exec(line))) {
      for (const name of m[2].trim().split(/\s+/).filter(Boolean)) out.imports[name] = m[1];
      return;
    }
    if (/^\s*comment\b/.test(line)) return;

    if ((m = /^\s*define\s+(\w+)\s+as\s+one\s+of\s*(.*)$/.exec(line))) {
      const cases = [];
      if (m[2].trim()) {
        cases.push(...m[2].trim().split(/\s+/).filter((c) => /^[A-Za-z_]\w*$/.test(c)));
      } else {
        for (const child of children(i)) {
          const cm = /^\s*([A-Za-z_]\w*)/.exec(child);
          if (cm) cases.push(cm[1]);
        }
      }
      out.enums[m[1]] = cases;
      return;
    }
    if ((m = /^\s*define\s+(\w+)\s+which\s+has\s*$/.exec(line))) {
      const fields = {};
      for (const child of children(i)) {
        const fm = /^\s*(\w+)\s+as\s+(?:mutable\s+)?(\w+)/.exec(child);
        if (fm) fields[fm[1]] = fm[2];
      }
      out.structs[m[1]] = fields;
      return;
    }

    const params = /\breceives\b(.*)$/.exec(line);
    if (params) {
      for (const pm of params[1].matchAll(/(\w+)\s+as\s+(?:mutable\s+)?(\w+)/g)) out.vars[pm[1]] = pm[2];
    }
    if ((m = /^\s*define\s+(\w+)\s+for\s+(\w+)/.exec(line))) {
      (out.methods[m[2]] = out.methods[m[2]] || []).push(m[1]);
      return;
    }
    if ((m = /^\s*define\s+(\w+)\s*(?:which\b.*)?$/.exec(line))) {
      out.funcs[m[1]] = true;
      return;
    }
    if ((m = /^\s*define\s+(\w+)\s+as\s+(?:mutable\s+)?(?:New\s+)?(\w+)/.exec(line))) {
      // A value that can fail is a result, whatever its basic type is.
      out.vars[m[1]] = /\bor\s+Error\b/.test(line) ? 'result' : m[2];
      return;
    }
    if ((m = /^\s*for\s+each\s+(\w+)\s+in\b/.exec(line))) {
      out.vars[m[1]] = /\bDirectory\s+call\s+GetFilesAndFolders\b/.test(line) ? 'File' : null;
    }
  });
  return out;
}

// publicNames lists the capitalized top-level names a module defines.
function publicNames(text) {
  const names = [];
  for (const line of text.split(/\r?\n/)) {
    const m = /^define\s+([A-Z]\w*)\b/.exec(line);
    if (m && !names.includes(m[1])) names.push(m[1]);
  }
  return names;
}

// inComment says whether a position sits in a comment, so nothing is offered.
function inComment(lines, lineNumber, before) {
  const trimmed = before.trimStart();
  if (/^comment\b/.test(trimmed)) return true;
  let current = indentOf(before);
  for (let j = lineNumber - 1; j >= 0 && current > 0; j--) {
    if (isBlank(lines[j])) continue;
    const ind = indentOf(lines[j]);
    if (ind < current) {
      if (/^\s*comment\s*$/.test(lines[j])) return true;
      current = ind;
    }
  }
  return false;
}

function inString(before) {
  const stripped = before.replace(/\$\{[^}]*\}/g, '').replace(/\\./g, '');
  const double = (stripped.match(/"/g) || []).length;
  const single = (stripped.match(/'/g) || []).length;
  return double % 2 === 1 || single % 2 === 1;
}

// enclosingType finds the struct a method belongs to, so self can be resolved.
function enclosingType(lines, lineNumber) {
  for (let j = lineNumber; j >= 0; j--) {
    const m = /^define\s+\w+\s+for\s+(\w+)/.exec(lines[j]);
    if (m) return m[1];
  }
  return null;
}

const item = (label, kind, detail, extra) => ({ label, kind, detail, ...extra });

// complete answers with a list of {label, kind, detail, insertText?}.
// input: { text, line, before, trigger, readLocal }
//   before is the text of the current line up to the cursor.
//   trigger is the character that opened the list, or '' when it was typed.
function complete({ text, line, before, trigger = '', readLocal = () => null }) {
  const lines = text.split(/\r?\n/);
  if (inComment(lines, line, before) || inString(before)) return [];
  const doc = parse(text);
  const typed = trigger === ' ';

  // from system/ ...
  let m = /^\s*from\s+system\/(\w*)$/.exec(before);
  if (m) {
    return Object.keys(SYSTEM).map((k) => item(k.slice('system/'.length), 'module', k));
  }

  // from <module> import <names>
  if ((m = /^\s*from\s+([\w/]+)\s+import\s+([\w\s]*)$/.exec(before))) {
    const already = m[2].trim().split(/\s+/);
    let names = [];
    if (SYSTEM[m[1]]) {
      names = Object.keys(SYSTEM[m[1]]).map((n) => item(n, 'class', m[1]));
    } else {
      const src = readLocal(m[1].split('/').pop());
      if (src) names = publicNames(src).map((n) => item(n, 'function', `from ${m[1]}`));
    }
    return names.filter((n) => !already.includes(n.label));
  }

  // x.<member>
  if ((m = /([A-Za-z_]\w*(?:\.\w+)*)\.(\w*)$/.exec(before))) {
    const path = m[1].split('.');
    let type = path[0] === 'self' ? enclosingType(lines, line) : doc.vars[path[0]];
    if (doc.enums[path[0]] && path.length === 1) {
      return doc.enums[path[0]].map((c) => item(c, 'enum-member', `case of ${path[0]}`));
    }
    for (const part of path.slice(1)) type = type && doc.structs[type] ? doc.structs[type][part] : null;
    if (type && doc.structs[type]) {
      return Object.entries(doc.structs[type]).map(([f, t]) => item(f, 'field', t));
    }
    if (type && doc.enums[type]) {
      return [item('Text', 'field', RESULT_PARTS.Text)];
    }
    // Only a result, or an error, has these parts. For anything else the
    // type is unknown, and listing result parts would be wrong.
    const last = path[path.length - 1];
    if ((path.length === 1 && doc.vars[path[0]] === 'result') || last === 'Error' || last === 'Cause') {
      return Object.entries(RESULT_PARTS).map(([n, d]) => item(n, 'field', d));
    }
    return [];
  }

  // from <name> call <member>
  if ((m = /\bfrom\s+(\w+)\s+call\s+(\w*)$/.exec(before))) {
    const name = m[1];
    const module = doc.imports[name];
    if (module && SYSTEM[module] && SYSTEM[module][name]) {
      return Object.entries(SYSTEM[module][name]).map(([f, d]) => item(f, 'function', d, { insertText: `${f} with $1`, snippet: true }));
    }
    const type = name === 'self' ? enclosingType(lines, line) : doc.vars[name];
    if (type && doc.methods[type]) return doc.methods[type].map((f) => item(f, 'method', `method of ${type}`));
    return [];
  }

  // call <function>
  if ((m = /\bcall\s+(\w*)$/.exec(before))) {
    const names = new Set(Object.keys(doc.funcs));
    for (const [n, module] of Object.entries(doc.imports)) if (!SYSTEM[module]) names.add(n);
    return [...names].map((n) => item(n, 'function', 'function'));
  }

  // as <type>, of <type>
  if (/\b(?:as|of)\s+(?:mutable\s+)?(\w*)$/.test(before)) {
    return [
      ...TYPES.map((t) => item(t, 'type', 'basic type')),
      item('list of', 'type', 'a list'),
      item('Map of', 'type', 'a map'),
      item('mutable', 'keyword', 'can be changed'),
      ...Object.keys(doc.enums).map((t) => item(t, 'enum', 'enum')),
      ...Object.keys(doc.structs).map((t) => item(t, 'struct', 'struct')),
    ];
  }

  // by <source>
  if (/\bby\s+(\w*)$/.test(before)) {
    return ['set', 'call', 'from', 'match', 'New'].map((k) => item(k, 'keyword', 'where the value comes from'));
  }

  if (typed) return [];

  // Anywhere else: keywords, and the names defined in this file.
  const out = KEYWORDS.map((k) => item(k, 'keyword', ''));
  for (const n of Object.keys(doc.enums)) out.push(item(n, 'enum', 'enum'));
  for (const n of Object.keys(doc.structs)) out.push(item(n, 'struct', 'struct'));
  for (const n of Object.keys(doc.funcs)) out.push(item(n, 'function', 'function'));
  for (const n of Object.keys(doc.vars)) out.push(item(n, 'variable', doc.vars[n] || ''));
  for (const n of Object.keys(doc.imports)) out.push(item(n, 'class', doc.imports[n]));
  return out;
}

module.exports = { complete, parse, publicNames, KEYWORDS, SYSTEM };
