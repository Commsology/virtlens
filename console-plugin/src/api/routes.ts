import { eqFilter, parseTableState, rowsQuery } from '../tableState';

// The addresses the VM and node tabs read, written once. This is the one file that may name a
// table of the registry: a tab is about one kind of object, so it has to ask for the tables that
// hold that object's rows. rules.test.ts says which tables it may name.

const segment = encodeURIComponent;

/** One VM, and what the standalone VM page reads for it. */
const vmPath = (ns: string, name: string) => `/api/v1/vms/${segment(ns)}/${segment(name)}`;

export const vmFindingsPath = (ns: string, name: string) => `${vmPath(ns, name)}/findings`;
export const vmActivityPath = (ns: string, name: string, podEvents: boolean) => `${vmPath(ns, name)}/activity${podEvents ? '?podEvents=true' : ''}`;
export const vmGuestPath = (ns: string, name: string) => `${vmPath(ns, name)}/guest`;
export const vmDiagnosticsPath = (ns: string, name: string) => `${vmPath(ns, name)}/diagnostics`;
export const vmMetricsPath = (ns: string, name: string) => `${vmPath(ns, name)}/metrics`;

export const TABLES_PATH = '/api/v1/tables';

/** The manual page of each page of the plugin: read by the Help link, which is not about any VM or node. */
export const HELP_PATH = '/api/v1/help';

/** The findings that concern one node: the ones the nodes table counts for it. */
export const nodeFindingsPath = (node: string) => `/api/v1/nodes/${segment(node)}/findings`;

/** The diagnostics bundle of one node. */
export const nodeDiagnosticsPath = (node: string) => `/api/v1/nodes/${segment(node)}/diagnostics`;

/** The drain report: the note on what its check does not look at. */
export const drainReportPath = () => '/api/v1/reports/drain';

/** The tables of a node's tab, by what each holds. */
const NODE_TABLES = { readiness: 'drain', perVM: 'drainVMs', onNode: 'vms' } as const;
export type NodeTable = keyof typeof NODE_TABLES;

/** The most rows of a node's tables one tab asks for. */
const NODE_PAGE_SIZE = 100;

/** The filters that select the rows of one node in a table that has a node column. */
export const nodeFilters = (node: string) => [eqFilter('node', node)];

/** The address of the rows of one node's table. */
export const nodeTablePath = (which: NodeTable, node: string) =>
  `${TABLES_PATH}/${segment(NODE_TABLES[which])}?${rowsQuery({ ...parseTableState(''), filters: nodeFilters(node), pageSize: NODE_PAGE_SIZE })}`;

/** The id of the table a node's tab reads for a purpose. */
export const nodeTableId = (which: NodeTable) => NODE_TABLES[which];

/** The page of the inventory tables that lists the VMs of one node. */
export const nodeVMsPage = (node: string) => `/virtlens/${segment(NODE_TABLES.onNode)}?filter=${eqFilter('node', node)}`;
