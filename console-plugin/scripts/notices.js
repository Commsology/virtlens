// Writes the third-party notices the plugin image ships at /third-party-notices.txt: the
// packages the plugin's bundle holds (the PatternFly packages it imports, React, and what
// they depend on, found in package-lock.json), each with its licence and where its source is,
// and each licence text once.
//
//   node scripts/notices.js        (npm run notices)
//
// A test compares the committed file with build(), so a changed lock file without
// running this fails the tests. Tools that only build or test the plugin are not in the
// bundle and are not listed.
const { createHash } = require('crypto');
const { existsSync, readdirSync, readFileSync, writeFileSync } = require('fs');
const { join } = require('path');

// What the bundle imports. `webpack --json` listed these modules from node_modules in the
// production bundle (21 November 2026): the three PatternFly packages and their
// dependencies, with React as the console's fallback copy.
const BUNDLED_ROOTS = ['@patternfly/react-core', '@patternfly/react-icons', '@patternfly/react-table', 'react', 'react-dom'];

const read = (path) => readFileSync(path, 'utf8').replace(/\r\n/g, '\n').trimEnd();

function licenceText(dir) {
  const file = readdirSync(dir)
    .filter((f) => /^(licen[cs]e|copying)/i.test(f))
    .sort()[0];
  return file ? read(join(dir, file)) : null;
}

function repository(pkg) {
  const r = typeof pkg.repository === 'string' ? pkg.repository : pkg.repository && pkg.repository.url;
  return (r || pkg.homepage || 'not stated').replace(/^git\+/, '').replace(/\.git$/, '').replace(/^git:\/\//, 'https://');
}

// The lock file path of the package a dependency name resolves to from a package: the nearest
// node_modules folder up the tree that has it.
function resolve(lock, from, name) {
  let base = from;
  for (;;) {
    const candidate = `${base ? `${base}/` : ''}node_modules/${name}`;
    if (lock[candidate]) return candidate;
    if (!base) return null;
    const cut = base.lastIndexOf('/node_modules/');
    base = cut === -1 ? '' : base.slice(0, cut);
  }
}

function build(root) {
  const lock = JSON.parse(readFileSync(join(root, 'package-lock.json'), 'utf8')).packages;
  const wanted = new Set();
  const queue = BUNDLED_ROOTS.map((n) => resolve(lock, '', n));
  for (const start of queue) if (!start) throw new Error('a bundled package is not in the lock file');
  while (queue.length) {
    const path = queue.pop();
    if (wanted.has(path)) continue;
    wanted.add(path);
    for (const dep of Object.keys(lock[path].dependencies || {})) {
      const found = resolve(lock, path, dep);
      if (found) queue.push(found);
    }
  }

  const entries = [];
  for (const path of wanted) {
    const meta = lock[path];
    const name = path.slice(path.lastIndexOf('node_modules/') + 'node_modules/'.length);
    const dir = join(root, path);
    const installed = existsSync(join(dir, 'package.json'));
    const pkg = installed ? JSON.parse(readFileSync(join(dir, 'package.json'), 'utf8')) : {};
    entries.push({
      id: `${name}@${meta.version}`,
      licence: meta.license || pkg.license || 'not stated',
      source: installed ? repository(pkg) : 'see the package',
      text: installed ? licenceText(dir) : null,
    });
  }
  entries.sort((a, b) => (a.id < b.id ? -1 : a.id > b.id ? 1 : 0));

  const texts = new Map();
  for (const e of entries) {
    if (!e.text) continue;
    const hash = createHash('sha256').update(e.text).digest('hex').slice(0, 12);
    if (!texts.has(hash)) texts.set(hash, { text: e.text, users: [] });
    texts.get(hash).users.push(e.id);
    e.hash = hash;
  }
  const ordered = [...texts.entries()].sort((a, b) => (a[1].users[0] < b[1].users[0] ? -1 : 1));

  const out = [
    'Third-party notices',
    '',
    'The VirtLens console plugin includes the packages below. Each is used under its own licence, which is',
    'given in full after the list.',
    '',
    '== Packages',
    '',
  ];
  for (const e of entries) {
    out.push(`${e.id}`, `  Licence: ${e.licence}`, `  Source: ${e.source}`, `  Licence text: ${e.hash ? `L-${e.hash}` : 'see the package'}`, '');
  }
  out.push('== Licence texts', '');
  for (const [hash, t] of ordered) out.push(`-- L-${hash}`, `Used by: ${t.users.join(', ')}`, '', t.text, '');
  return `${out.join('\n').trimEnd()}\n`;
}

module.exports = { BUNDLED_ROOTS, build };

if (require.main === module) {
  const root = join(__dirname, '..');
  writeFileSync(join(root, 'notices', 'third-party-notices.txt'), build(root));
}
