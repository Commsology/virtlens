// Writes the third-party notices the binary serves at /third-party-notices.txt:
// every package that ships to the browser (the production packages of package-lock.json),
// with its licence and where its source is, and each licence text once.
//
//   node scripts/notices.mjs        (npm run notices)
//
// A test compares the committed file with build(), so a package added or changed
// without running this fails the tests. It reads only the lock file and the packages
// installed under node_modules; an optional package (a platform build that may not be
// installed) is described from its family's main package so the output is the same everywhere.
import { createHash } from 'node:crypto';
import { existsSync, readdirSync, readFileSync, writeFileSync } from 'node:fs';
import { dirname, join } from 'node:path';
import { fileURLToPath } from 'node:url';

const SOURCE = {
  elkjs: 'https://github.com/eclipse-elk/elk (the Eclipse Layout Kernel, which elkjs compiles to JavaScript; elkjs itself: https://github.com/kieler/elkjs)',
};
// What is relied on where a package offers a choice of licences.
const USED_UNDER = { elkjs: 'EPL-2.0' };

// A platform build of a package (an optional package with an os or cpu in the lock file) is installed only on its own
// platform. The Parcel watcher's builds come from one repository under one LICENSE, so they are described from the
// main package, which every install has: the output is then the same on every machine.
const FAMILY = { '@parcel/watcher-': '@parcel/watcher' };
const familyOf = (name) => Object.entries(FAMILY).find(([prefix]) => name.startsWith(prefix))?.[1];

const read = (path) => readFileSync(path, 'utf8').replace(/\r\n/g, '\n').trimEnd();

function licenceText(dir) {
  const file = readdirSync(dir).filter((f) => /^(licen[cs]e|copying)/i.test(f)).sort()[0];
  return file ? read(join(dir, file)) : null;
}

function repository(pkg) {
  const r = typeof pkg.repository === 'string' ? pkg.repository : pkg.repository?.url;
  return (r ?? pkg.homepage ?? 'not stated').replace(/^git\+/, '').replace(/\.git$/, '').replace(/^git:\/\//, 'https://');
}

export function build(root) {
  const lock = JSON.parse(readFileSync(join(root, 'package-lock.json'), 'utf8')).packages;
  const entries = [];
  for (const [path, meta] of Object.entries(lock)) {
    if (!path.startsWith('node_modules/') || meta.dev) continue;
    const name = path.slice(path.lastIndexOf('node_modules/') + 'node_modules/'.length);
    const platformBuild = Boolean(meta.os || meta.cpu);
    const family = platformBuild ? familyOf(name) : undefined;
    if (platformBuild && !family) throw new Error(`${name} is a platform build with no family in FAMILY: its licence text cannot be found on every machine`);
    const dir = family ? join(root, 'node_modules', family) : join(root, path);
    if (!existsSync(join(dir, 'package.json'))) throw new Error(`${name} is not installed under ${dir}: run npm ci before npm run notices`);
    const pkg = JSON.parse(readFileSync(join(dir, 'package.json'), 'utf8'));
    entries.push({
      id: `${name}@${meta.version}`,
      name,
      licence: meta.license ?? pkg.license ?? 'not stated',
      source: SOURCE[name] ?? repository(pkg),
      text: licenceText(dir),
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
    'VirtLens includes the packages below in its web interface. Each is used under its own licence, which is',
    'given in full after the list. elkjs is available under the Eclipse Public License 2.0 (or the GPL 3.0 or later);',
    'VirtLens uses it under the EPL 2.0, and the source of the Eclipse Layout Kernel is at https://github.com/eclipse-elk/elk.',
    '',
    '== Packages',
    '',
  ];
  for (const e of entries) {
    out.push(`${e.id}`, `  Licence: ${e.licence}${USED_UNDER[e.name] ? ` (used under ${USED_UNDER[e.name]})` : ''}`, `  Source: ${e.source}`);
    out.push(`  Licence text: ${e.hash ? `L-${e.hash}` : `none in the package, which declares ${e.licence}`}`, '');
  }
  out.push('== Licence texts', '');
  for (const [hash, t] of ordered) {
    out.push(`-- L-${hash}`, `Used by: ${t.users.join(', ')}`, '', t.text, '');
  }
  return `${out.join('\n')}\n`;
}

if (process.argv[1] === fileURLToPath(import.meta.url)) {
  const root = join(dirname(fileURLToPath(import.meta.url)), '..');
  writeFileSync(join(root, 'public', 'third-party-notices.txt'), build(root));
}
