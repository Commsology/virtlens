import { readFileSync } from 'node:fs';
import { vi } from 'vitest';
import type { Help, HelpEntry } from './api/help';

const slugs = JSON.parse(readFileSync('../docs/manual/reference/slugs.json', 'utf8')) as {
  tables: Record<string, string>;
  reports: Record<string, string>;
  webPages: Record<string, { page: string | null }>;
  pluginPages: Record<string, { page: string | null }>;
};

const contents: HelpEntry = { path: '/docs/', title: 'Manual contents' };
const entry = (slug: string): HelpEntry => ({ path: `/docs/${slug}`, title: `Title of ${slug}` });

/** The help map the back end would publish for the real slugs.json, with each manual page titled "Title of <name>". */
export const HELP: Help = {
  contents,
  tables: Object.fromEntries(Object.entries(slugs.tables).map(([id, s]) => [id, entry(s)])),
  reports: Object.fromEntries(Object.entries(slugs.reports).map(([id, s]) => [id, entry(s)])),
  pages: Object.fromEntries(Object.entries(slugs.webPages).map(([id, p]) => [id, p.page ? entry(p.page) : contents])),
  pluginPages: Object.fromEntries(Object.entries(slugs.pluginPages).map(([id, p]) => [id, p.page ? entry(p.page) : contents])),
};

/** Puts the help route in front of whatever fetch fake is installed: it answers with the map, or with the status given. */
export function serveHelp(status = 200): void {
  const inner = globalThis.fetch;
  vi.stubGlobal(
    'fetch',
    vi.fn(async (input: Request | string, init?: RequestInit) => {
      const url = typeof input === 'string' ? input : input.url;
      if (new URL(url, 'http://localhost').pathname === '/api/v1/help') {
        return new Response(status === 200 ? JSON.stringify(HELP) : '{}', { status, headers: { 'Content-Type': 'application/json' } });
      }
      return inner(input, init);
    }),
  );
}
