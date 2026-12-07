import type { Finding, Health } from './api/types';
import healthAnswer from './testdata/health-demo.json';

/** The recorded answer of GET /api/v1/health from `virtlens serve --demo`. */
export const recordedHealth = healthAnswer as unknown as Health;

/** A health answer built from the recorded one with the given changes. */
export function health(change: Partial<Health> = {}): Health {
  return { ...recordedHealth, ...change };
}

/** An answer with no findings, as a user who can read objects but has no problems gets. */
export function noFindings(notices: string[] = []): Health {
  return { counts: { error: 0, warning: 0, info: 0 }, total: 0, findings: [], notices, kinds: [], namespaces: [] };
}

/** A finding built from the recorded ones with the given changes. */
export function finding(change: Partial<Finding>): Finding {
  return { ...recordedHealth.findings[0], ...change };
}
