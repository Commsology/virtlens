import { readdirSync, readFileSync, statSync } from 'node:fs';
import { join } from 'node:path';
import { describe, expect, it } from 'vitest';

// Two front ends, one back end: web/ is Carbon only and console-plugin/ is
// PatternFly only (design decision D4). console-plugin/src/rules.test.ts checks
// the other half.
const webRoot = join(__dirname, '..');

function files(dir: string): string[] {
  return readdirSync(dir).flatMap((name) => {
    if (['node_modules', 'dist', 'test-results', 'playwright-report'].includes(name)) return [];
    const path = join(dir, name);
    return statSync(path).isDirectory() ? files(path) : [path];
  });
}

describe('web/ uses no PatternFly', () => {
  it('lists no PatternFly package or console SDK package', () => {
    const pkg = JSON.parse(readFileSync(join(webRoot, 'package.json'), 'utf8')) as Record<string, Record<string, string>>;
    const names = Object.keys({ ...pkg.dependencies, ...pkg.devDependencies });
    expect(names.filter((n) => n.startsWith('@patternfly') || n.startsWith('@openshift-console'))).toEqual([]);
  });

  it('imports none in any source file', () => {
    const own = join('src', 'noPatternfly.test.ts');
    const hits = files(join(webRoot, 'src'))
      .filter((p) => /\.(ts|tsx|scss|css)$/.test(p) && !p.endsWith(own))
      .filter((p) => /@patternfly|@openshift-console|pf-v[0-9]-/.test(readFileSync(p, 'utf8')));
    expect(hits).toEqual([]);
  });
});
