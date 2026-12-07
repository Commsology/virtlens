import { notifySignedOut, sessionRefused } from './signedOut';
import { apiFetch } from './cluster';

export async function errorText(res: Response): Promise<string> {
  try {
    const body: unknown = await res.json();
    if (body && typeof body === 'object' && 'error' in body && typeof body.error === 'string') return body.error;
  } catch {
    // not JSON
  }
  return `The server answered HTTP ${res.status}.`;
}

/** The file name a Content-Disposition header gives, or the fallback. */
export function fileNameOf(header: string | null, fallback: string): string {
  const m = /filename="([^"\\/]+)"/.exec(header ?? '');
  return m ? m[1] : fallback;
}

/**
 * Save a file the server builds. It is fetched first so that an ended session
 * goes to the login page and a refusal is shown as a message: neither is ever
 * saved as if it were data. The answer must have the content type expected, so a
 * login page or an error page is never saved under the file's name.
 */
async function download(url: string, accept: string, what: string, fallbackName: string): Promise<string[]> {
  const res = await apiFetch(url, { headers: { Accept: accept } });
  if (sessionRefused(res)) {
    notifySignedOut();
    return [];
  }
  if (!res.ok) throw new Error(await errorText(res));
  if (!(res.headers.get('Content-Type') ?? '').startsWith(accept)) {
    throw new Error(`The server did not send a ${what}, so nothing was saved.`);
  }
  const name = fileNameOf(res.headers.get('Content-Disposition'), fallbackName);
  const href = URL.createObjectURL(await res.blob());
  const a = document.createElement('a');
  a.href = href;
  a.download = name;
  document.body.appendChild(a);
  a.click();
  a.remove();
  URL.revokeObjectURL(href);
  return missingText(res.headers.get('X-Clusters-Missing'));
}

const WHY: Record<string, string> = { not_signed_in: 'not signed in', slow: 'did not answer in time', unreachable: 'could not be read' };

/**
 * The clusters an all-clusters file does not hold, from the server's X-Clusters-Missing header
 * (name:state pairs), each with its reason. Empty when nothing is left out.
 */
export function missingText(header: string | null): string[] {
  return (header ?? '')
    .split(',')
    .filter(Boolean)
    .map((pair) => {
      const [name, state] = pair.split(':');
      return `${name} (${WHY[state] ?? state})`;
    });
}

/** Saves the file and resolves with the clusters it does not hold, if any. */
export function downloadCsv(url: string, fileName: string): Promise<string[]> {
  return download(url, 'text/csv', 'CSV', fileName);
}

const XLSX = 'application/vnd.openxmlformats-officedocument.spreadsheetml.sheet';

/** The workbook of every table, in VirtLens's own layout. */
export function downloadWorkbook(): Promise<string[]> {
  return download('/api/v1/export.xlsx?layout=native', XLSX, 'workbook', 'virtlens.xlsx');
}

/** The workbook in the RVTools layout (its sheet and column names), for tools that read RVTools files. */
export function downloadRVToolsWorkbook(): Promise<string[]> {
  return download('/api/v1/export.xlsx?layout=rvtools', XLSX, 'workbook', 'virtlens-rvtools.xlsx');
}

export type ReportFormat = 'html' | 'json' | 'ansible' | 'pdf';

const REPORT_TYPES: Record<ReportFormat, [accept: string, what: string, name: string]> = {
  html: ['text/html', 'HTML report', 'virtlens.html'],
  json: ['application/json', 'JSON file', 'virtlens.json'],
  ansible: ['application/yaml', 'Ansible inventory', 'virtlens-inventory.yml'],
  pdf: ['application/pdf', 'PDF', 'virtlens-summary.pdf'],
};

/** The report of the chosen sections and VMs; the server checks every value in the query. */
export async function downloadReport(format: ReportFormat, query: URLSearchParams): Promise<void> {
  const [accept, what, name] = REPORT_TYPES[format];
  await download(`/api/v1/export?${query.toString()}`, accept, what, name);
}

/** The diagnostics bundle (a tar.gz) of one VM or node, saved under the name the server gives it. */
export async function downloadDiagnostics(url: string, fallbackName: string): Promise<void> {
  await download(url, 'application/gzip', 'diagnostics bundle', fallbackName);
}
