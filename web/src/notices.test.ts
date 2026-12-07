import { readFileSync } from 'node:fs';
import { describe, expect, it } from 'vitest';
import { build } from '../scripts/notices.mjs';

// Vitest runs from the web folder.
const root = `${process.cwd()}/`;
const committed = readFileSync(`${root}public/third-party-notices.txt`, 'utf8');
const lock = JSON.parse(readFileSync(`${root}package-lock.json`, 'utf8')) as { packages: Record<string, { version?: string; dev?: boolean }> };

describe('the third-party notices the binary serves', () => {
  it('are the ones generated from the packages the lock file holds, so a new package without a notice fails (run npm run notices)', () => {
    expect(committed).toBe(build(root));
  });

  it('name every package that ships to the browser, with its version', () => {
    const missing: string[] = [];
    for (const [path, pkg] of Object.entries(lock.packages)) {
      if (!path.startsWith('node_modules/') || pkg.dev) continue;
      const name = path.slice(path.lastIndexOf('node_modules/') + 'node_modules/'.length);
      if (!committed.includes(`${name}@${pkg.version}`)) missing.push(`${name}@${pkg.version}`);
    }
    expect(missing).toEqual([]);
  });

  it('give the graph libraries their licences and where the ELK source is', () => {
    expect(committed).toMatch(/elkjs@0\.13\.0[^\n]*\n[^\n]*EPL-2\.0/);
    expect(committed).toContain('https://github.com/eclipse-elk/elk');
    expect(committed).toMatch(/@xyflow\/react@12\.12\.1[^\n]*\n[^\n]*MIT/);
    expect(committed).toContain('Eclipse Public License - v 2.0');
    expect(committed).toContain('Permission is hereby granted, free of charge');
  });

  it('give the licence text of every package whose published files hold one, and say plainly when a package holds none', () => {
    expect(committed).not.toContain('see the package');
    for (const name of ['@types/trusted-types@2.0.7', 'node-addon-api@7.1.1', '@parcel/watcher@2.6.0', '@parcel/watcher-linux-x64-glibc@2.6.0', '@parcel/watcher-win32-x64@2.6.0']) {
      expect(committed).toMatch(new RegExp(`\\n${name.replace(/[/@.]/g, (c) => `\\${c}`)}\\n  Licence: MIT\\n  Source: [^\\n]+\\n  Licence text: L-[0-9a-f]{12}\\n`));
    }
    // @carbon/utils-position declares MIT and its published files hold no licence file: the list says so and invents no text.
    expect(committed).toMatch(/\n@carbon\/utils-position@1\.3\.0\n {2}Licence: MIT\n {2}Source: [^\n]+\n {2}Licence text: none in the package, which declares MIT\n/);
  });
});

