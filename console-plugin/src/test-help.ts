import { readFileSync } from 'fs';
import { join } from 'path';
import type { Help, HelpEntry } from './api/types';

const slugs = JSON.parse(readFileSync(join(__dirname, '..', '..', 'docs', 'manual', 'reference', 'slugs.json'), 'utf8')) as {
  tables: Record<string, string>;
  reports: Record<string, string>;
  pluginPages: Record<string, { page: string | null }>;
  webPages: Record<string, { page: string | null }>;
};

export const contents: HelpEntry = { path: '/docs/', title: 'Manual contents' };
const entry = (slug: string): HelpEntry => ({ path: `/docs/${slug}`, title: `Title of ${slug}` });

/** The help map the back end would publish for the real slugs.json, each manual page titled "Title of <name>". */
export const HELP: Help = {
  contents,
  tables: Object.fromEntries(Object.entries(slugs.tables).map(([id, s]) => [id, entry(s)])),
  reports: Object.fromEntries(Object.entries(slugs.reports).map(([id, s]) => [id, entry(s)])),
  pages: Object.fromEntries(Object.entries(slugs.webPages).map(([id, p]) => [id, p.page ? entry(p.page) : contents])),
  pluginPages: Object.fromEntries(Object.entries(slugs.pluginPages).map(([id, p]) => [id, p.page ? entry(p.page) : contents])),
};
