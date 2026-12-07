import { readdirSync, readFileSync, statSync } from 'fs';
import { join, relative } from 'path';
import pkg from '../package.json';
import english from '../locales/en/plugin__virtlens.json';
import extensions from '../console-extensions.json';
import { recordedTables } from './test-utils';

const root = join(__dirname, '..');

function files(dir: string, skip: (path: string) => boolean = () => false): string[] {
  return readdirSync(dir).flatMap((name) => {
    const path = join(dir, name);
    if (skip(path)) return [];
    return statSync(path).isDirectory() ? files(path, skip) : [path];
  });
}

// The recorded answers are data; everything else under src is code or a test.
const sources = files(join(root, 'src'), (p) => p.endsWith(`${join('src', 'testdata')}`));
const text = (path: string) => readFileSync(path, 'utf8');
// A tab is about one kind of object, so it must ask for the tables that hold that object's rows;
// the addresses it reads are written once, here.
const routesFile = join(root, 'src', 'api', 'routes.ts');

describe('what this folder may and may not contain', () => {
  it('has the recorded answers to check against', () => {
    expect(recordedTables.length).toBeGreaterThan(30);
    expect(sources.length).toBeGreaterThan(5);
  });

  it('names no table of the registry: ids, titles and columns come from the API only', () => {
    const ids = recordedTables.map((t) => t.id);
    const hits: string[] = [];
    for (const path of sources.filter((p) => p !== routesFile && !p.endsWith('rules.test.ts'))) {
      const body = text(path);
      for (const id of ids) {
        // A string that is exactly a table id, in any kind of quotes, or an id after a slash in a path.
        const literal = new RegExp(`(['"\`])${id}\\1|/${id}(?![A-Za-z0-9_])`);
        if (literal.test(body)) hits.push(`${relative(root, path)} names the table ${id}`);
      }
    }
    expect(hits).toEqual([]);
  });

  it('names tables in the one routes file only, and only the ones the VM and node tabs read', () => {
    const named = recordedTables.map((t) => t.id).filter((id) => new RegExp(`(['"\`])${id}\\1|/${id}(?![A-Za-z0-9_])`).test(text(routesFile)));
    expect(named.sort()).toEqual(['activity', 'drain', 'drainVMs', 'findings', 'nodes', 'vms']);
  });

  it('uses no Carbon: a plugin must look like the console', () => {
    const all = JSON.stringify({ ...pkg.devDependencies, ...(pkg as { dependencies?: object }).dependencies });
    expect(all).not.toContain('@carbon');
    const hits = sources.filter((p) => !p.endsWith('rules.test.ts') && /@carbon|carbon-components|\bcds--/.test(text(p)));
    expect(hits.map((p) => relative(root, p))).toEqual([]);
  });

  it('never reads, stores or logs a credential and never builds HTML from data', () => {
    const forbidden: [RegExp, string][] = [
      [/authorization/i, 'an Authorization header'],
      [/\btoken/i, 'a token'],
      [/localStorage|sessionStorage|indexedDB/, 'browser storage'],
      [/document\.cookie/, 'a cookie'],
      [/dangerouslySetInnerHTML|innerHTML|outerHTML|insertAdjacentHTML|document\.write/, 'HTML built from a string'],
      [/\beval\(|new Function\(/, 'dynamic code'],
      [/console\.(log|info|debug|warn|error)/, 'a log line'],
    ];
    const hits: string[] = [];
    // The two places that keep a person's own entries between visits, under a key of the user, are
    // src/rates.ts (T44) and src/savedViews.ts (#228); their tests must name the storage to check it. Nothing else may use storage.
    const mayStore = (path: string) =>
      ['rates.ts', 'rates.test.ts', 'savedViews.ts', join('components', 'ReportsPage.test.tsx'), join('components', 'savedViews.test.tsx')].some((name) => path.endsWith(join('src', name)));
    for (const path of sources.filter((p) => !p.endsWith('rules.test.ts'))) {
      const body = text(path);
      for (const [re, what] of forbidden) {
        if (what === 'browser storage' && mayStore(path)) continue;
        if (re.test(body)) hits.push(`${relative(root, path)} has ${what}`);
      }
    }
    expect(hits).toEqual([]);
  });
});

type Extension = { type: string; properties: Record<string, unknown> };
const list = extensions as Extension[];

describe('console-extensions.json', () => {
  it('uses only console extension types', () => {
    for (const e of list) expect(e.type).toMatch(/^console\./);
  });

  it('points every component at a module the package exposes', () => {
    const exposed = Object.keys(pkg.consolePlugin.exposedModules);
    const refs = list.flatMap((e) => {
      const c = e.properties.component as { $codeRef?: string } | undefined;
      return c?.$codeRef ? [c.$codeRef.split('.')[0]] : [];
    });
    expect(refs.length).toBeGreaterThan(0);
    for (const ref of refs) expect(exposed).toContain(ref);
  });

  it('writes every shown name as a message of the plugin namespace that the catalogue has', () => {
    const messages = JSON.stringify(list).match(/%[^%]+%/g) ?? [];
    expect(messages.length).toBeGreaterThan(0);
    for (const m of messages) {
      const [ns, key] = m.slice(1, -1).split('~');
      expect(ns).toBe(`plugin__${pkg.consolePlugin.name}`);
      expect(english).toHaveProperty([key]);
    }
    for (const e of list) {
      if (typeof e.properties.name === 'string') expect(e.properties.name).toMatch(/^%plugin__virtlens~.+%$/);
    }
  });

  it('has a VirtLens navigation section and an item in it that opens the page, in the Virtualization perspective', () => {
    const section = list.find((e) => e.type === 'console.navigation/section' && e.properties.perspective === 'virtualization-perspective');
    expect(section).toBeDefined();
    const item = list.find((e) => e.type === 'console.navigation/href' && e.properties.section === section?.properties.id);
    expect(item).toBeDefined();
    const route = list.find((e) => e.type === 'console.page/route');
    expect(route?.properties.exact).toBe(false);
    expect(String(item?.properties.href).startsWith(String(route?.properties.path))).toBe(true);
  });
});
