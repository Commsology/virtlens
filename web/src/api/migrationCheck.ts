import type { components } from './schema';
import { errorText } from './export';
import { notifySignedOut, sessionRefused } from './signedOut';
import { apiFetch } from './cluster';

export type MigrationCheck = components['schemas']['MigrationCheck'];
export type MigrationReport = components['schemas']['MigrationReport'];

const PATH = '/api/v1/migration-check';

async function answer(res: Response): Promise<MigrationCheck> {
  if (sessionRefused(res)) {
    notifySignedOut();
    throw new Error('Your session has ended.');
  }
  if (!res.ok) throw new Error(await errorText(res));
  return (await res.json()) as MigrationCheck;
}

export type ListName = 'matched' | 'ambiguous' | 'unmatched' | 'openshiftUnmatched';
export interface Pages {
  pageSize: number;
  page: Record<ListName, number>;
}
export const FIRST_PAGES: Pages = { pageSize: 50, page: { matched: 1, ambiguous: 1, unmatched: 1, openshiftUnmatched: 1 } };

/** The file this session holds, matched to the cluster as it is now; one page of each list. */
export async function fetchMigrationCheck(pages: Pages, signal?: AbortSignal): Promise<MigrationCheck> {
  const q = new URLSearchParams({ pageSize: String(pages.pageSize) });
  for (const [list, n] of Object.entries(pages.page)) q.set(`${list}Page`, String(n));
  return answer(await apiFetch(`${PATH}?${q}`, { signal, headers: { Accept: 'application/json' } }));
}

/** Send an RVTools workbook. The server reads it in memory and keeps only the parsed rows on the session. */
export async function uploadMigrationFile(file: File, csrfToken: string): Promise<MigrationCheck> {
  const form = new FormData();
  form.append('file', file, file.name);
  return answer(await apiFetch(PATH, { method: 'POST', headers: { 'X-CSRF-Token': csrfToken, Accept: 'application/json' }, body: form }));
}

/** Make the server forget the file. */
export async function clearMigrationFile(csrfToken: string): Promise<void> {
  const res = await apiFetch(`${PATH}/clear`, { method: 'POST', headers: { 'X-CSRF-Token': csrfToken } });
  if (sessionRefused(res)) {
    notifySignedOut();
    return;
  }
  if (!res.ok) throw new Error(await errorText(res));
}
