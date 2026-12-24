const fs = require('fs');
const path = require('path');
const { complete } = require('../completions.js');
const ex = path.join(__dirname, '..', '..', 'examples');
const readLocal = (n) => { try { return fs.readFileSync(path.join(ex, n + '.ds'), 'utf8'); } catch { return null; } };
const labels = (text, before, trigger = '', line) => {
  const lines = text.split('\n');
  const l = line ?? lines.length - 1;
  return complete({ text, line: l, before, trigger, readLocal }).map((i) => i.label);
};
let failed = 0;
const check = (name, got, want, absent = []) => {
  const ok = want.every((w) => got.includes(w)) && absent.every((a) => !got.includes(a));
  if (!ok) failed++;
  console.log(ok ? 'ok  ' : 'FAIL', name, ok ? '' : `\n     got: ${got.slice(0, 14).join(' ')}\n     want: ${want} absent: ${absent}`);
};

const head = 'from system/io import Stdout Stderr Stdin\n';
check('after "from system/"', labels('from system/', 'from system/'), ['io', 'types']);
check('import from system/io', labels('from system/io import ', 'from system/io import '), ['Stdout', 'Stderr', 'Stdin']);
check('import skips ones already listed', labels('from system/io import Stdout ', 'from system/io import Stdout '), ['Stderr'], ['Stdout']);
check('import from local module math', labels('from math import ', 'from math import '), ['Add', 'Subtract', 'Divide']);
check('from Stdout call', labels(head + 'from Stdout call ', 'from Stdout call ', ' '), ['PrintLine', 'PrintError'], ['ReadLine']);
check('from Stdin call', labels(head + 'from Stdin call ', 'from Stdin call ', ' '), ['ReadLine'], ['PrintLine']);
check('by from Integer call', labels('from system/types import Integer\ndefine n as integer by from Integer call ', 'define n as integer by from Integer call ', ' '), ['fromString']);

const objects = fs.readFileSync(path.join(ex, 'objects.ds'), 'utf8');
check('enum cases after "Country."', labels(objects + '\nx Country.', 'x Country.'), ['Ecuador', 'Colombia', 'Peru']);
check('struct fields after "ana."', labels(objects + '\nfrom Stdout call PrintLine with ana.', 'from Stdout call PrintLine with ana.'), ['Name', 'Age', 'Travels', 'Counter']);
check('methods after "from ana call"', labels(objects + '\nfrom ana call ', 'from ana call ', ' '), ['Greet', 'Live', 'Travel']);
check('self fields inside a method', labels('define Person which has\n    Name as string\n    Age as integer\n\ndefine Greet for Person\n    x self.', '    x self.', '', 5), ['Name', 'Age']);
check('result parts after unknown value.', labels('define r as integer or Error by call F\nr.', 'r.'), ['IsOk', 'Value', 'Error']);
check('File fields inside a for each over GetFilesAndFolders', labels('from system/filesystem import Directory\nfor each file in from Directory call GetFilesAndFolders with "." or panic with error\n    from Stdout call PrintLine with file.', '    from Stdout call PrintLine with file.', '', 2), ['Name', 'Parent', 'Size', 'IsFolder'], ['IsOk', 'Value']);
check('no suggestions for a name of unknown type', labels('define n as string by set "x"\nfrom Stdout call PrintLine with n.', 'from Stdout call PrintLine with n.', '', 1), [], ['IsOk', 'Name']);
check('types after "as"', labels(objects + '\ndefine q as ', 'define q as '), ['integer', 'string', 'Country', 'Person', 'list of', 'Map of']);
check('by sources', labels('define q as integer by ', 'define q as integer by '), ['set', 'call', 'match']);
check('call lists functions', labels('define Hello which receives n as string\n    exit with n\ncall ', 'call ', ' '), ['Hello']);
check('call lists imported local functions', labels('from math import Add Divide\ncall ', 'call ', ' '), ['Add', 'Divide']);
check('keywords anywhere', labels('', 'de'), ['define', 'loop', 'match']);
check('no suggestions inside a string', labels('x "he', 'x "he'), [], ['define']);
check('no suggestions in a one-line comment', labels('comment he', 'comment he'), [], ['define']);
check('no suggestions in a comment block', labels('comment\n    some te', '    some te', '', 1), [], ['define']);
check('suggestions return after the block ends', labels('comment\n    text\nde', 'de', '', 2), ['define']);
check('no list on space outside a known place', labels('define x as integer by set 5 ', 'define x as integer by set 5 ', ' '), []);

// every example file: nothing should throw while typing at any line end
let cursors = 0;
for (const f of fs.readdirSync(ex).filter((f) => f.endsWith('.ds'))) {
  const text = fs.readFileSync(path.join(ex, f), 'utf8');
  text.split('\n').forEach((l, i) => { complete({ text, line: i, before: l, readLocal }); cursors++; });
}
console.log(`ran ${cursors} cursor positions across the examples without an error`);
process.exit(failed ? 1 : 0);
