import { execFileSync } from 'node:child_process';
import { mkdtempSync, readFileSync } from 'node:fs';
import { tmpdir } from 'node:os';
import { join } from 'node:path';
import { expect, it } from 'vitest';

const root = process.cwd(); // vitest runs from web/

// The client types are generated from api/openapi.yaml with `npm run gen:api`.
// If the contract changes and the types are not regenerated, this fails.
it('src/api/schema.d.ts is what openapi-typescript makes of api/openapi.yaml today', () => {
  const out = join(mkdtempSync(join(tmpdir(), 'virtlens-api-')), 'schema.d.ts');
  execFileSync('node', ['node_modules/openapi-typescript/bin/cli.js', '../api/openapi.yaml', '-o', out], {
    cwd: root,
    stdio: 'pipe',
  });
  expect(readFileSync(join(root, 'src/api/schema.d.ts'), 'utf8')).toBe(readFileSync(out, 'utf8'));
});
