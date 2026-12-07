import createClient from 'openapi-fetch';
import type { components, paths } from './schema';
import { apiFetch } from './cluster';
import { notifySignedOut, sessionRefused } from './signedOut';

// A Request needs an absolute URL; the API is on the same origin as the page.
// fetch is looked up on each call so tests can replace it, and the selected cluster is named on every request.
export const api = createClient<paths>({
  baseUrl: window.location.origin,
  fetch: (request) => apiFetch(request),
});

// A refused session (a 401, or the sign-in proxy's refusal) means the session is gone; the app moves to the login page.
api.use({
  onResponse({ response }) {
    if (sessionRefused(response)) notifySignedOut();
  },
});

export type Table = components['schemas']['Table'];
export type Column = components['schemas']['Column'];
export type TableRows = components['schemas']['TableRows'];
export type VMDetail = components['schemas']['VMDetail'];
export type VMMetrics = components['schemas']['VMMetrics'];
export type VMGuest = components['schemas']['VMGuest'];
export type VMActivity = components['schemas']['VMActivity'];
export type Topology = components['schemas']['Topology'];
export type VMFindings = components['schemas']['VMFindings'];
export type HealthResult = components['schemas']['Health'];
export type HealthAcross = components['schemas']['HealthAcross'];
export type ReportAcross = components['schemas']['ReportAcross'];
export type HealthFinding = components['schemas']['Finding'];
