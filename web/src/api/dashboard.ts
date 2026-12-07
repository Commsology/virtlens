import type { components } from './schema';
import { errorText } from './export';
import { notifySignedOut, sessionRefused } from './signedOut';
import { apiFetch } from './cluster';

export type Dashboard = components['schemas']['Dashboard'];
export type DashboardCard = Dashboard['cards'][number];
export type DashboardChart = Dashboard['charts'][number];
export type DashboardPoint = DashboardChart['points'][number];

/** The cards and chart series, computed by the server from the signed-in user's own snapshot. */
export async function fetchDashboard(signal?: AbortSignal): Promise<Dashboard> {
  const res = await apiFetch('/api/v1/dashboard', { signal, headers: { Accept: 'application/json' } });
  if (sessionRefused(res)) {
    notifySignedOut();
    throw new Error('Your session has ended. Sign in again.');
  }
  if (!res.ok) throw new Error(await errorText(res));
  const body: unknown = await res.json().catch(() => null);
  if (!body || typeof body !== 'object' || !Array.isArray((body as Dashboard).cards) || !Array.isArray((body as Dashboard).charts)) {
    throw new Error('The server did not send a dashboard.');
  }
  return body as Dashboard;
}
