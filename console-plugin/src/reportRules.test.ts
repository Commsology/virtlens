import { readdirSync, readFileSync, statSync } from 'fs';
import { join, relative } from 'path';
import pkg from '../package.json';
import english from '../locales/en/plugin__virtlens.json';
import extensions from '../console-extensions.json';
import { recordedReportList } from './test-utils';

const root = join(__dirname, '..');

function files(dir: string, skip: (path: string) => boolean = () => false): string[] {
  return readdirSync(dir).flatMap((name) => {
    const path = join(dir, name);
    if (skip(path)) return [];
    return statSync(path).isDirectory() ? files(path, skip) : [path];
  });
}

const sources = files(join(root, 'src'), (p) => p.endsWith(join('src', 'testdata')));
const text = (path: string) => readFileSync(path, 'utf8');

describe('the plugin holds no knowledge of any one report', () => {
  it('has the list of reports to check against', () => {
    expect(recordedReportList.length).toBeGreaterThanOrEqual(9);
  });

  it('names no report id in code: not as a string, not after a slash, not as a key of a table', () => {
    const hits: string[] = [];
    // The tabs' routes file names the drain report (a node's tab reads its note), and the rule on tables names it
    // in its list of what that file may name; every other file is held to this rule.
    for (const path of sources.filter((p) => p !== join(root, 'src', 'api', 'routes.ts') && !p.endsWith('rules.test.ts'))) {
      const body = text(path);
      for (const { id } of recordedReportList) {
        const literal = new RegExp(`(['"\`])${id}\\1|/${id}(?![A-Za-z0-9_])|\\b${id}\\s*:`);
        if (literal.test(body)) hits.push(`${relative(root, path)} names the report ${id}`);
      }
    }
    expect(hits).toEqual([]);
  });

  it('writes no report title in the navigation, in the message catalogue or in any component', () => {
    const shipped = [JSON.stringify(extensions), JSON.stringify(english), ...sources.filter((p) => !p.endsWith('.test.ts') && !p.endsWith('.test.tsx')).map(text)].join('\n');
    for (const { title } of recordedReportList) expect(shipped).not.toContain(title);
  });

  it('has no condition on a report: nothing compares an id or a title with a string', () => {
    const hits: string[] = [];
    for (const path of sources.filter((p) => /components|api|rates|user/.test(p) && !/\.test\./.test(p) && !p.endsWith('testUser.tsx'))) {
      const body = text(path);
      if (/\b(id|title)\s*[!=]==?\s*['"`]/.test(body)) hits.push(`${relative(root, path)} compares an id or a title with a literal`);
    }
    expect(hits).toEqual([]);
  });
});

type Extension = { type: string; properties: Record<string, unknown> };
const list = extensions as Extension[];

describe('the navigation and routes for health and reports', () => {
  const perspectives = ['virtualization-perspective', 'admin'];

  it.each(perspectives)('has a Health item and a Reports item in the VirtLens section of the %s perspective', (perspective) => {
    const section = list.find((e) => e.type === 'console.navigation/section' && e.properties.perspective === perspective)!;
    const items = list.filter((e) => e.type === 'console.navigation/href' && e.properties.section === section.properties.id);
    expect(items.map((i) => i.properties.name)).toEqual(['%plugin__virtlens~Inventory tables%', '%plugin__virtlens~Health%', '%plugin__virtlens~Reports%']);
  });

  it('opens each item at a route of its own that no other route swallows', () => {
    const routes = list.filter((e) => e.type === 'console.page/route').map((e) => ({ path: String(e.properties.path), exact: e.properties.exact, ref: (e.properties.component as { $codeRef: string }).$codeRef }));
    for (const item of list.filter((e) => e.type === 'console.navigation/href')) {
      const href = String(item.properties.href);
      const match = routes.filter((r) => href === r.path || href.startsWith(`${r.path}/`));
      expect(match.length).toBe(1);
    }
    const exposed = Object.keys(pkg.consolePlugin.exposedModules);
    for (const r of routes) expect(exposed).toContain(r.ref);
    expect(new Set(routes.map((r) => r.path)).size).toBe(routes.length);
    expect(routes.map((r) => r.path)).toEqual(expect.arrayContaining(['/virtlens-health', '/virtlens-reports']));
  });
});
