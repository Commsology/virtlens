import type { CurrencyRule, RateInputs } from './api/types';

export const NO_RATES: RateInputs = { currency: '', vcpu: '', memory: '', storage: '' };

/**
 * Why a currency label would be refused, or '' when it is fine, by the rule the API publishes. This page
 * has no rule of its own, and the server stays the authority; with no rule yet nothing is said.
 */
export const currencyProblem = (rule: CurrencyRule | undefined, v: string) =>
  !rule || ([...v].length <= rule.maxLength && new RegExp(rule.pattern, 'u').test(v)) ? '' : rule.message;

const KEY = 'virtlens.report-rates';

/** The key one user's rates are kept under: a browser may be used by more than one person. */
export const ratesKey = (user: string) => `${KEY}.${user}`;

/**
 * The rates kept in this browser for the user. With no user there is nothing to key them by, and
 * a shared key would show one person's rates to the next, so nothing is read.
 */
export function loadRates(user: string | null): RateInputs {
  if (!user) return NO_RATES;
  try {
    const raw: unknown = JSON.parse(localStorage.getItem(ratesKey(user)) ?? 'null');
    if (raw && typeof raw === 'object') {
      const r = raw as Record<string, unknown>;
      // Each field of the rates, as text; anything else stored under it is forgotten.
      return Object.fromEntries(Object.keys(NO_RATES).map((k) => [k, typeof r[k] === 'string' ? r[k] : ''])) as unknown as RateInputs;
    }
  } catch {
    // Storage can be blocked or hold something else; the page works without it.
  }
  return NO_RATES;
}

/** Keeps the rates for the user, or forgets them when all are empty. With no user nothing is kept. */
export function keepRates(user: string | null, rates: RateInputs): void {
  if (!user) return;
  try {
    if (Object.values(rates).every((v) => v === '')) localStorage.removeItem(ratesKey(user));
    else localStorage.setItem(ratesKey(user), JSON.stringify(rates));
  } catch {
    // Nothing to keep them in: they last until the page is closed.
  }
}

/** The value of the rates header: a JSON object of the values given, escaped as a path segment. Null when none is given. */
export function ratesHeader(rates: RateInputs): string | null {
  const given = Object.fromEntries(Object.entries(rates).filter(([, v]) => v !== ''));
  return Object.keys(given).length ? encodeURIComponent(JSON.stringify(given)) : null;
}
