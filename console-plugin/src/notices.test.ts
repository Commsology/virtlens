import { readFileSync } from 'fs';
import { join } from 'path';
import { BUNDLED_ROOTS, build } from '../scripts/notices';

const root = join(__dirname, '..');
const committed = readFileSync(join(root, 'notices', 'third-party-notices.txt'), 'utf8');

describe('the third-party notices shipped in the plugin image', () => {
  it('are the ones generated from the lock file for the packages the bundle holds, so a changed lock file without new notices fails (run npm run notices)', () => {
    expect(committed).toBe(build(root));
  });

  it('name the PatternFly packages the bundle holds, each with a licence and its source', () => {
    for (const name of BUNDLED_ROOTS) {
      const at = committed.indexOf(`\n${name}@`);
      expect(at).toBeGreaterThan(-1);
      const entry = committed.slice(at, committed.indexOf('\n\n', at));
      expect(entry).toMatch(/Licence: \S+/);
      expect(entry).toMatch(/Source: https?:\/\//);
    }
  });

  it('leave out the test-only packages, which are not in the bundle', () => {
    for (const name of ['axe-core', 'jest', 'typescript', 'webpack']) expect(committed).not.toContain(`\n${name}@`);
  });

  it('are copied into the image by the build, next to the plugin files', () => {
    const webpack = readFileSync(join(root, 'webpack.config.ts'), 'utf8');
    expect(webpack).toContain('third-party-notices.txt');
  });
});
