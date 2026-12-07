import { readFileSync } from 'node:fs';
import { fileURLToPath } from 'node:url';
import * as sass from 'sass';

const here = (p: string) => fileURLToPath(new URL(p, import.meta.url));

// The manual's stylesheet is built from manual.scss, whose colours are Carbon tokens, and committed beside the Go code that
// embeds it. This fails when the file was not rebuilt after the SCSS (or Carbon) changed: run `npm run build:manual-css`.
describe('the manual stylesheet', () => {
  const built = sass.compile(here('./manual.scss'), {
    loadPaths: [here('../node_modules')],
    style: 'compressed',
  }).css;

  it('is the build of manual.scss that is committed for the Go server to embed', () => {
    const committed = readFileSync(here('../../internal/manual/assets/manual.css'), 'utf8');
    expect(committed.trim()).toBe(built.trim());
  });

  it('writes no colour of its own, loads nothing from the network and has print rules and a dark theme', () => {
    const source = readFileSync(here('./manual.scss'), 'utf8');
    expect(source).not.toMatch(/#[0-9a-fA-F]{3,8}\b/);
    // The only url() allowed is one of the program's own fonts, by a relative name.
    expect(built).not.toMatch(/@import|url\((?!["']?fonts\/[A-Za-z0-9-]+\.woff2["']?\))/);
    expect(built).toContain('@media print');
    expect(built).toMatch(/prefers-color-scheme:\s*dark/);
  });
});
