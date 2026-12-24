'use strict';
// Runs "dscript check" on a text and turns its answer into ranges. It has no
// dependency on VS Code, so it can be tested with plain node.

const { spawn } = require('child_process');
const fs = require('fs');
const path = require('path');

// findExecutable returns the dscript binary to use, or null. It tries the
// path from the settings, then the usual place inside each workspace folder.
function findExecutable(configured, workspaceFolders) {
  const candidates = [];
  if (configured) candidates.push(configured);
  for (const folder of workspaceFolders) {
    candidates.push(
      path.join(folder, 'DannyScript', 'language', 'dscript'),
      path.join(folder, 'language', 'dscript'),
      path.join(folder, 'dscript'),
    );
  }
  return candidates.find((c) => {
    try {
      return fs.statSync(c).isFile();
    } catch {
      return false;
    }
  }) || null;
}

// runCheck sends the text to "dscript check" and resolves with its problems.
function runCheck(executable, text, filePath = '', timeoutMs = 5000) {
  return new Promise((resolve, reject) => {
    const child = spawn(executable, filePath ? ['check', filePath] : ['check']);
    let out = '';
    const timer = setTimeout(() => {
      child.kill();
      reject(new Error('dscript check took too long'));
    }, timeoutMs);
    child.stdout.on('data', (chunk) => { out += chunk; });
    child.on('error', (err) => { clearTimeout(timer); reject(err); });
    child.on('close', (code) => {
      clearTimeout(timer);
      if (code !== 0) return reject(new Error(`dscript check exited with ${code}`));
      try {
        resolve(JSON.parse(out));
      } catch (err) {
        reject(err);
      }
    });
    child.stdin.on('error', () => {});
    child.stdin.end(text);
  });
}

// toRange turns a 1-based problem into a 0-based range clamped to its line.
function toRange(problem, lines) {
  const line = Math.min(Math.max(problem.line - 1, 0), Math.max(lines.length - 1, 0));
  const length = (lines[line] || '').replace(/\r$/, '').length;
  const start = Math.min(Math.max(problem.column - 1, 0), length);
  const end = Math.min(Math.max(start + problem.length, start + 1), Math.max(length, start + 1));
  return { startLine: line, startCharacter: start, endLine: line, endCharacter: end };
}

// toMessage joins the message and its help into the text of one squiggle.
function toMessage(problem) {
  return problem.help ? `${problem.message}\nhelp: ${problem.help}` : problem.message;
}

module.exports = { findExecutable, runCheck, toRange, toMessage };
