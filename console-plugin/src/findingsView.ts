import { ApiError, getHealth, getScope } from './api/client';
import type { Finding, Health, Severity } from './api/types';
import { serializeTableState, parseTableState } from './tableState';

/** How often findings are read again while the tab is visible and the back end answers. The back end holds the answer for one snapshot, so a read is cheap. */
export const POLL_MS = 60_000;

const RANK: Record<Severity, number> = { error: 0, warning: 1, info: 2 };

/** The most urgent findings: by severity, then in the order the API gave them (it sends the worst first). */
export function urgentFindings(answer: Health, limit = 5): Finding[] {
  return answer.findings
    .map((f, i) => ({ f, i }))
    .sort((a, b) => RANK[a.f.severity] - RANK[b.f.severity] || a.i - b.i)
    .slice(0, limit)
    .map(({ f }) => f);
}

/** The plugin page's address for a finding's row, from the table and filters the API names; null when it names none. */
export function findingPath(f: Finding): string | null {
  if (!f.link) return null;
  const query = serializeTableState({ ...parseTableState(''), filters: f.link.filters });
  return `/virtlens/${encodeURIComponent(f.link.table)}${query ? `?${query}` : ''}`;
}

/** A finding in a few words: its check and its object (with the namespace when it has one), or the kind of objects a finding about a set is about. */
export function findingTitle(f: Finding): string {
  const what = f.object ? (f.namespace ? `${f.namespace}/${f.object}` : f.object) : f.objectKind;
  return `${f.check} ${what}`;
}

export type FindingsView =
  | { kind: 'hidden' }
  | { kind: 'unreachable' }
  | { kind: 'notKnown'; reason: string }
  | { kind: 'ready'; counts: Record<Severity, number>; total: number; notices: number; top: Finding[] };

const UNREADABLE = 'VirtLens sent an answer that could not be read.';
const NOT_ALLOWED = [401, 403, 404];

const isCount = (n: unknown): n is number => typeof n === 'number' && Number.isInteger(n) && n >= 0;

/** The answer as a health answer, or null when any part the card relies on is missing or of the wrong kind. */
function readable(answer: unknown): Health | null {
  const h = answer as Partial<Health> | null;
  if (typeof h !== 'object' || h === null) return null;
  const c = h.counts;
  if (typeof c !== 'object' || c === null || !isCount(c.error) || !isCount(c.warning) || !isCount(c.info)) return null;
  if (!Array.isArray(h.findings) || !Array.isArray(h.notices) || !isCount(h.total)) return null;
  return h as Health;
}

/** True when the caller is limited and has no namespace to read: nothing could be found for them. */
async function readsNothing(): Promise<boolean> {
  try {
    const scope = await getScope();
    return scope.fullRead === false && Array.isArray(scope.namespaces) && scope.namespaces.length === 0;
  } catch {
    // Not knowing the scope is no reason to hide findings the caller was given.
    return false;
  }
}

/**
 * What the card shows. Hidden: the API refuses the caller (401, 403, 404) or, with no findings,
 * the caller is limited to no namespace at all. Not known: the back end answered but could not
 * compute health, or its answer is not the one this reads. Not reachable: it did not answer.
 * No count is ever made up for any of these, and notices are never a reason to hide.
 */
export async function loadFindingsView(): Promise<FindingsView> {
  let answer: unknown;
  try {
    answer = await getHealth();
  } catch (e) {
    const err = e instanceof ApiError ? e : null;
    if (err && NOT_ALLOWED.includes(err.status)) return { kind: 'hidden' };
    if (err && err.fromBackEnd && (err.status === 502 || err.status === 503)) return { kind: 'notKnown', reason: err.message };
    return { kind: 'unreachable' };
  }
  const health = readable(answer);
  if (!health) return { kind: 'notKnown', reason: UNREADABLE };
  const { error, warning, info } = health.counts;
  if (error + warning + info === 0 && health.findings.length === 0 && (await readsNothing())) return { kind: 'hidden' };
  return { kind: 'ready', counts: health.counts, total: health.total, notices: health.notices.length, top: urgentFindings(health) };
}
