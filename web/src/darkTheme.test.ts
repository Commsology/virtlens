import { readdirSync, readFileSync, statSync } from 'node:fs';
import { fileURLToPath } from 'node:url';
import * as sass from 'sass';

const here = (p: string) => fileURLToPath(new URL(p, import.meta.url));

// The Dark theme only changes colours if the stylesheet defines Carbon's g100 tokens under the class the app sets on <html>.
describe('the dark theme', () => {
  const css = sass.compile(here('./app.scss'), { loadPaths: [here('../node_modules')], style: 'compressed' }).css;

  it('defines the g100 tokens on the cds--g100 class', () => {
    expect(css).toMatch(/\.cds--g100\{[^}]*--cds-background:#161616/);
  });

  it('keeps the printed page on white whichever theme is chosen', () => {
    expect(css).toMatch(/@media print\{[^]*:root\.cds--g100\{[^}]*background-color:Canvas/);
  });
});

describe('colours in the web sources', () => {
  const files: string[] = [];
  const walk = (dir: string) => {
    for (const name of readdirSync(dir)) {
      const path = `${dir}/${name}`;
      if (statSync(path).isDirectory()) walk(path);
      else if (/\.(scss|css|tsx?)$/.test(name) && !/\.test\.|schema\.d\.ts|manual\.scss/.test(name)) files.push(path);
    }
  };
  walk(here('.'));

  it('are Carbon tokens: no hex or rgb literal outside the tests and the manual', () => {
    const bad = files.filter((f) => /#[0-9a-fA-F]{3,8}\b|rgba?\(/.test(readFileSync(f, 'utf8')));
    expect(bad).toEqual([]);
  });
});
