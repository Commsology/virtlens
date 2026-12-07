import { errorText } from './export';
import type { components } from './schema';
import { notifySignedOut, sessionRefused } from './signedOut';
import { apiFetch } from './cluster';

export type Report = components['schemas']['Report'];

export type ReportCard = Report['summary']['cards'][number];

/** The showback rates as the page holds them: text, so a half-typed number is kept as typed. */
export interface RateInputs {
  currency: string;
  vcpu: string;
  memory: string;
  storage: string;
}

export const NO_RATES: RateInputs = { currency: '', vcpu: '', memory: '', storage: '' };

/** The report's summary, computed by the server from the signed-in user's own snapshot. Rates, when any are given, travel in a header and never in the address, which reaches logs and history. */
export async function fetchReport(id: string, rates: RateInputs = NO_RATES, signal?: AbortSignal): Promise<Report> {
  const headers: Record<string, string> = { Accept: 'application/json' };
  const given = Object.fromEntries(Object.entries(rates).filter(([, value]) => value !== ''));
  if (Object.keys(given).length) headers['X-VirtLens-Rates'] = encodeURIComponent(JSON.stringify(given));
  const res = await apiFetch(`/api/v1/reports/${encodeURIComponent(id)}`, { signal, headers });
  if (sessionRefused(res)) {
    notifySignedOut();
    throw new Error('Your session has ended. Sign in again.');
  }
  if (!res.ok) throw new RateError(await errorText(res), res.status);
  const body: unknown = await res.json().catch(() => null);
  if (!body || typeof body !== 'object' || !Array.isArray((body as Report).summary?.cards)) throw new Error('The server did not send a report.');
  return body as Report;
}

/** An error that carries the HTTP status, so a refused rate can be told from a cluster that could not be read. */
export class RateError extends Error {
  constructor(
    message: string,
    readonly status: number,
  ) {
    super(message);
  }
}

const KEY = 'virtlens.showback.rates';

/** The rates are kept per signed-in user: a browser may be used by more than one. */
const keyFor = (user: string) => `${KEY}.${user}`;

/** Runs a use of browser storage, which can throw (blocked site data, a private window); the page works without it. */
function guarded<T>(run: () => T): T | undefined {
  try {
    return run();
  } catch {
    return undefined;
  }
}

/**
 * Where a user's rates are kept. A user with no name has nothing to be told apart by, so theirs go in
 * this tab's session storage: they survive a reload, and no other person's visit can read them.
 */
const storeFor = (user: string) => (user ? localStorage : sessionStorage);

/** The rule the API publishes for a currency label (the report's rates.currencyRule). */
export type CurrencyRule = NonNullable<Report['rates']>['currencyRule'];

/**
 * Why a currency label would be refused, or '' when it is fine, by the rule the API publishes. This page
 * has no rule of its own, and the server stays the authority; with no rule yet nothing is said.
 */
export const currencyProblem = (rule: CurrencyRule | undefined, v: string) =>
  !rule || ([...v].length <= rule.maxLength && new RegExp(rule.pattern, 'u').test(v)) ? '' : rule.message;

/** The rates kept in this browser for the user. They are never sent anywhere but in a header of a report request. */
export function storedRates(user: string): RateInputs {
  // Each use of storage is guarded on its own: a browser that blocks one kind must not lose the other.
  // Rates kept before they were kept per user belong to nobody in particular: forget them.
  guarded(() => localStorage.removeItem(KEY));
  const raw = guarded(() => JSON.parse(storeFor(user).getItem(keyFor(user)) ?? 'null') as unknown);
  if (raw && typeof raw === 'object') {
    const r = raw as Record<string, unknown>;
    const s = (k: string) => (typeof r[k] === 'string' ? (r[k] as string) : '');
    return { currency: s('currency'), vcpu: s('vcpu'), memory: s('memory'), storage: s('storage') };
  }
  return NO_RATES;
}

export function keepRates(user: string, rates: RateInputs): void {
  if (Object.values(rates).every((v) => v === '')) guarded(() => storeFor(user).removeItem(keyFor(user)));
  else guarded(() => storeFor(user).setItem(keyFor(user), JSON.stringify(rates)));
}

/** Forgets the rates kept for a user with no name, so the next one to use this tab does not inherit them. Called on sign-out. */
export function forgetUnnamedRates(): void {
  guarded(() => sessionStorage.removeItem(keyFor('')));
}
