const path = require('path');
const { findExecutable, runCheck, toRange, toMessage } = require('../diagnostics');

const exe = findExecutable('', [path.join(__dirname, '..', '..', '..')]);
let failed = 0;
const check = (name, ok, detail = '') => {
  if (!ok) failed++;
  console.log(ok ? 'ok  ' : 'FAIL', name, ok ? '' : detail);
};

(async () => {
  check('finds the built dscript next to the project', !!exe, 'run: go build -o dscript ./cmd/dscript in DannyScript/language');
  if (!exe) process.exit(1);

  const bad = 'from system/io import Stdout\n\ndefine name as string by set "Danny Script"\n\nfrom Stdout call PrintLine with "Hello world from $name!"\nfrom Stdout call PrintLine "Hello world from $name!"\n';
  const problems = await runCheck(exe, bad);
  check('reports exactly one problem for the missing with', problems.length === 1, JSON.stringify(problems));
  check('it is on line 6, column 28', problems[0].line === 6 && problems[0].column === 28, JSON.stringify(problems[0]));

  const range = toRange(problems[0], bad.split('\n'));
  check('the squiggle covers the text', range.startLine === 5 && range.startCharacter === 27 && range.endCharacter === 52, JSON.stringify(range));
  check('the message carries the help', toMessage(problems[0]).includes('help: write PrintLine with'), toMessage(problems[0]));

  check('no problems in a good file', (await runCheck(exe, 'define x as integer by set 1\n')).length === 0);
  check('an unknown character is reported', (await runCheck(exe, 'define x as integer = 5\n'))[0].column === 21);
  check('a range past the end of a short line is clamped', toRange({ line: 9, column: 40, length: 5 }, ['ab', 'cd']).startLine === 1);

  process.exit(failed ? 1 : 0);
})();
