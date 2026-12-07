import { consoleFetch } from '@openshift-console/dynamic-plugin-sdk';
import { API_BASE, ApiError, failure, SIGN_IN_ENDED } from './client';

// The console's default wait for a request is shorter than a big workbook may need. nginx in front
// of the back end gives up at 120 seconds, so waiting a little longer here lets its answer arrive
// as a sentence instead of the browser giving up first.
const DOWNLOAD_TIMEOUT_MS = 150_000;

const NOT_IN_TIME = 'The file was not ready in time. A large export may be easier from the standalone VirtLens page.';

/** The name the back end gave the file, if it is plain (letters, digits, dot, dash, underscore, at most 100, not starting with a dot); else the fallback. */
function fileName(header: string | null, fallback: string): string {
  const found = /^[^;]*;\s*filename=(?:"([A-Za-z0-9._-]{1,100})"|([A-Za-z0-9._-]{1,100}))\s*(?:;|$)/.exec(header ?? '');
  const name = found?.[1] ?? found?.[2];
  return name && !name.startsWith('.') ? name : fallback;
}

// The files the plugin offers: a table as CSV (its id as the API lists it), the workbook, the report
// export (HTML, JSON, Ansible or PDF) and the diagnostics bundle of one VM or node.
const DOWNLOADABLE =
  /^\/api\/v1\/(?:export\.xlsx|export|tables\/[A-Za-z0-9_-]+\.csv|vms\/[a-z0-9.-]+\/[a-z0-9.-]+\/diagnostics|nodes\/[a-z0-9.-]+\/diagnostics)(?:\?[^#]*)?$/;

/** Whether the path is one of the files this page downloads. */
export const isDownloadable = (path: string): boolean => DOWNLOADABLE.test(path);

// A browser may not have started to read an object URL the moment the save is requested.
const RELEASE_AFTER_MS = 1000;

async function refusal(res: Response): Promise<ApiError> {
  const body: unknown = await res.json().catch(() => null);
  const sentence = (body as { error?: unknown } | null)?.error;
  if (typeof sentence === 'string' && sentence !== '') return new ApiError(sentence, res.status, true);
  return res.status === 401 || res.status === 403 ? new ApiError(SIGN_IN_ENDED, 401) : new ApiError(NOT_IN_TIME, res.status);
}

/**
 * Fetches a file of the API through the console's proxy and saves it in the browser. The console adds
 * the signed-in user's credential on its own server, so this code never holds one. The whole file is
 * held in memory before it is saved. An answer that is JSON and not an attachment (an ended session), is shown
 * as the sentence it carries and saves nothing.
 */
export async function downloadFile(path: string, fallbackName: string): Promise<void> {
  if (!isDownloadable(path)) throw new ApiError('That is not a file this page downloads.', 0);
  let res: Response;
  try {
    res = await consoleFetch(`${API_BASE}${path}`, undefined, DOWNLOAD_TIMEOUT_MS);
  } catch (e) {
    throw failure(e, NOT_IN_TIME);
  }
  // A JSON answer is a sentence, not a file, unless the back end sent it as an attachment (the JSON export).
  const attached = /^\s*attachment\s*;/i.test(res.headers.get('content-disposition') ?? '');
  if (!res.ok || ((res.headers.get('content-type') ?? '').includes('json') && !attached)) throw await refusal(res);
  const blob = await res.blob();
  const url = URL.createObjectURL(blob);
  const link = document.createElement('a');
  link.href = url;
  link.download = fileName(res.headers.get('content-disposition'), fallbackName);
  document.body.appendChild(link);
  link.click();
  document.body.removeChild(link);
  setTimeout(() => URL.revokeObjectURL(url), RELEASE_AFTER_MS);
}
