import { consoleFetchJSON } from '@openshift-console/dynamic-plugin-sdk';
import { rowsQuery, serializeTableState, type TableState } from '../tableState';
import { ratesHeader } from '../rates';
import { drainReportPath, HELP_PATH, nodeFindingsPath, nodeTablePath, vmActivityPath, vmFindingsPath, vmGuestPath, vmMetricsPath } from './routes';
import type { NodeTable } from './routes';
import type { Dashboard, Health, Help, HealthFilters, NodeFindings, RateInputs, Report, ReportEntry, Scope, SearchResult, ViewProblem, TableDef, TableList, TableRows, VMActivity, VMFindings, VMGuest, VMMetrics } from './types';

/** The plugin's name: the ConsolePlugin resource's, which the console puts in every proxy path. */
export const PLUGIN_NAME = 'virtlens';

/**
 * Where the console proxies to the back end. The ConsolePlugin resource names the proxy
 * "backend" and tells the console's own server to speak for the signed-in person, so the
 * credential is added there. This code never sees it.
 */
export const API_BASE = `/api/proxy/plugin/${PLUGIN_NAME}/backend`;

export class ApiError extends Error {
  constructor(
    message: string,
    readonly status: number,
    /** True when the sentence is the back end's own, as against one this client wrote. */
    readonly fromBackEnd = false,
  ) {
    super(message);
    this.name = 'ApiError';
  }
}

/** What a refused session is called, whoever refused it. The console signs people in, so signing in again is the console's. */
export const SIGN_IN_ENDED = 'Your sign-in ended. Sign in again.';

const WHEN_NO_SENTENCE = 'VirtLens did not answer. Try again in a moment.';

/**
 * The back end's own sentence when it wrote one, else a plain one. Nothing else of the answer is shown.
 * A 401 or 403 with no sentence of the back end's is the console's proxy refusing the session: it is
 * said as an ended sign-in with status 401, never as a status number.
 */
export function failure(e: unknown, whenNoSentence: string = WHEN_NO_SENTENCE): ApiError {
  const err = e as { response?: { status?: number }; json?: { error?: unknown } };
  const status = typeof err?.response?.status === 'number' ? err.response.status : 0;
  const sentence = err?.json?.error;
  const written = typeof sentence === 'string' && sentence !== '' ? sentence : null;
  if (written === null && (status === 401 || status === 403)) return new ApiError(SIGN_IN_ENDED, 401);
  return new ApiError(written ?? whenNoSentence, status, written !== null);
}

async function get<T>(path: string, headers?: Record<string, string>): Promise<T> {
  try {
    // A request with no extra header is made with the URL alone.
    return (await (headers ? consoleFetchJSON(`${API_BASE}${path}`, 'GET', { headers }) : consoleFetchJSON(`${API_BASE}${path}`))) as T;
  } catch (e) {
    throw failure(e);
  }
}

/** The manual page of each page of the plugin. The back end needs no sign-in for it; the console's proxy adds the caller's own credential all the same. */
export const getHelp = () => get<Help>(HELP_PATH);

export async function listTables(): Promise<TableDef[]> {
  return (await get<{ tables: TableDef[] }>('/api/v1/tables')).tables;
}

/** The tables with the headings they are listed under. A back end that sends no headings gives an empty list of them. */
export async function listTableGroups(): Promise<TableList> {
  const answer = await get<Partial<TableList>>('/api/v1/tables');
  return { groups: answer.groups ?? [], tables: answer.tables ?? [] };
}

/** One page of a table, for the search, filters, sort and page size of the view. */
export function getRows(id: string, state: TableState): Promise<TableRows> {
  return get<TableRows>(`/api/v1/tables/${encodeURIComponent(id)}?${rowsQuery(state)}`);
}

export const getVMFindings = (ns: string, name: string) => get<VMFindings>(vmFindingsPath(ns, name));
export const getVMActivity = (ns: string, name: string, podEvents: boolean) => get<VMActivity>(vmActivityPath(ns, name, podEvents));
export const getVMGuest = (ns: string, name: string) => get<VMGuest>(vmGuestPath(ns, name));
export const getVMMetrics = (ns: string, name: string) => get<VMMetrics>(vmMetricsPath(ns, name));
export const getNodeFindings = (node: string) => get<NodeFindings>(nodeFindingsPath(node));
export const getDrainReport = () => get<Report>(drainReportPath());

/** The rows of a node's table that belong to the node. */
export const getNodeRows = (which: NodeTable, node: string) => get<TableRows>(nodeTablePath(which, node));


/** The estate's headline figures, each counted over the rows of a table the caller may read. */
export const getDashboard = () => get<Dashboard>('/api/v1/dashboard');

export async function listReports(): Promise<ReportEntry[]> {
  return (await get<{ reports: ReportEntry[] }>('/api/v1/reports')).reports;
}

/** A report's summary. Rates, when any are given, travel in a header and never in the address, which reaches logs and history. */
export function getReport(id: string, rates: RateInputs): Promise<Report> {
  const header = ratesHeader(rates);
  return get<Report>(`/api/v1/reports/${encodeURIComponent(id)}`, header ? { 'X-VirtLens-Rates': header } : undefined);
}

/** The findings that pass the filters (all of them when none is given), with the counts and the notices of what could not be checked. */
export function getHealth(filters?: HealthFilters): Promise<Health> {
  const query = new URLSearchParams();
  if (filters?.severity) query.append('severity', filters.severity);
  if (filters?.kind) query.append('kind', filters.kind);
  if (filters?.ns) query.append('ns', filters.ns);
  const text = query.toString();
  return get<Health>(`/api/v1/health${text ? `?${text}` : ''}`);
}

/** Search every table's names, addresses, MACs, nodes, namespaces and labels, within what the caller may read. */
export const searchAll = (q: string) => get<SearchResult>(`/api/v1/search?q=${encodeURIComponent(q)}`);

/** What the back end finds wrong with a view in this version's tables: none means it fits. A page is not part of a view. */
export async function checkView(table: string, state: TableState): Promise<ViewProblem[]> {
  const query = serializeTableState({ ...state, page: 1 });
  return (await get<{ problems: ViewProblem[] }>(`/api/v1/views/check?table=${encodeURIComponent(table)}${query ? `&${query}` : ''}`)).problems;
}

/** What the caller may read: all of it, or the namespaces named. */
export async function getScope(): Promise<Scope> {
  return (await get<{ scope: Scope }>('/api/v1/status')).scope;
}
