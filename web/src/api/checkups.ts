import type { components } from './schema';
import { errorText } from './export';
import { notifySignedOut, sessionRefused } from './signedOut';

export type CheckupRequest = components['schemas']['CheckupRequest'];
export type CheckupPreflight = components['schemas']['CheckupPreflight'];
export type CheckupStarted = components['schemas']['CheckupStarted'];
export type CheckupProblem = { field: string; message: string };

/** The server refused the form: each problem names its field. */
export class CheckupProblems extends Error {
  constructor(public problems: CheckupProblem[]) {
    super('The checkup cannot run as it stands.');
  }
}

async function post(path: string, body: unknown, csrfToken: string): Promise<Response> {
  const res = await fetch(path, {
    method: 'POST',
    headers: { 'Content-Type': 'application/json', Accept: 'application/json', 'X-CSRF-Token': csrfToken },
    body: JSON.stringify(body),
  });
  if (sessionRefused(res)) {
    notifySignedOut();
    throw new Error('Your session has ended. Sign in again.');
  }
  if (res.status === 422) {
    const answer = (await res.json().catch(() => ({}))) as { problems?: CheckupProblem[] };
    throw new CheckupProblems(answer.problems ?? []);
  }
  if (!res.ok) throw new Error(await errorText(res));
  return res;
}

/** Check a checkup and get the confirmation that lets it run. Makes nothing in the cluster. */
export async function preflightCheckup(req: CheckupRequest, csrfToken: string): Promise<CheckupPreflight> {
  return (await (await post('/api/v1/checkups/preflight', req, csrfToken)).json()) as CheckupPreflight;
}

/** Run the checkup the person confirmed: the request again, with the namespace they typed and the confirmation. */
export async function runCheckup(req: CheckupRequest, confirmNamespace: string, confirmToken: string, csrfToken: string): Promise<CheckupStarted> {
  return (await (await post('/api/v1/checkups/run', { ...req, confirmNamespace, confirmToken }, csrfToken)).json()) as CheckupStarted;
}

/** Delete a run VirtLens started. */
export async function deleteCheckupRun(namespace: string, runId: string, csrfToken: string): Promise<string[]> {
  const body = (await (await post('/api/v1/checkups/delete', { namespace, runId }, csrfToken)).json()) as { deleted: string[] };
  return body.deleted;
}
