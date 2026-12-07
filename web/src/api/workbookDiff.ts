import type { components } from './schema';
import { errorText } from './export';
import { notifySignedOut, sessionRefused } from './signedOut';
import { apiFetch } from './cluster';

export type WorkbookDiff = components['schemas']['WorkbookDiff'];

const PATH = '/api/v1/workbook-diff';

/** The token to send with a comparison. Nothing is held for the caller. */
export async function fetchDiffToken(signal?: AbortSignal): Promise<string> {
  const res = await apiFetch(PATH, { signal, headers: { Accept: 'application/json' } });
  if (sessionRefused(res)) {
    notifySignedOut();
    throw new Error('Your session has ended.');
  }
  if (!res.ok) throw new Error(await errorText(res));
  return ((await res.json()) as components['schemas']['WorkbookDiffToken']).csrfToken;
}

/** Send two workbooks. The server reads them in memory and keeps neither. */
export async function compareWorkbooks(older: File, newer: File, csrfToken: string): Promise<WorkbookDiff> {
  const form = new FormData();
  form.append('old', older, older.name);
  form.append('new', newer, newer.name);
  const res = await apiFetch(PATH, { method: 'POST', headers: { 'X-CSRF-Token': csrfToken, Accept: 'application/json' }, body: form });
  if (sessionRefused(res)) {
    notifySignedOut();
    throw new Error('Your session has ended.');
  }
  if (!res.ok) throw new Error(await errorText(res));
  return (await res.json()) as WorkbookDiff;
}
