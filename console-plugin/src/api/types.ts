// The parts of api/openapi.yaml that the plugin reads. Table ids, titles, columns and
// filters are never written here: they come from GET /api/v1/tables.

export type ColumnType = 'string' | 'int' | 'bytes' | 'badge' | 'cores' | 'ratio' | 'link' | 'url' | 'time' | 'duration';

export interface LinkKind {
  table: string;
  namespaced: boolean;
}

export interface Column {
  key: string;
  label: string;
  type: ColumnType;
  default: boolean;
  filter: 'none' | 'enum' | 'text' | 'range';
  sort: boolean;
  help?: string;
  unit?: string;
  linkTable?: string;
  linkColumn?: string;
  linkKindColumn?: string;
  linkKinds?: Record<string, LinkKind>;
  lowerBoundColumn?: string;
}

export interface TableDef {
  id: string;
  title: string;
  /** The heading the table is listed under. */
  group: string;
  columns: Column[];
}

/** GET /api/v1/tables: the tables, and the headings they are listed under, in order. */
export interface TableList {
  groups: string[];
  tables: TableDef[];
}

/** A string, a whole number, or null: not known, which is not zero. */
export type Cell = string | number | null;

export interface Row {
  id: string;
  cells: Record<string, Cell | undefined>;
}

export interface TableRows {
  table: string;
  state?: 'ok' | 'not_installed' | 'refused' | 'partial';
  stateMessage?: string;
  total: number;
  unfilteredTotal: number;
  page: number;
  pageSize: number;
  rows: Row[];
  facets: Record<string, Record<string, number>>;
  hints?: string[];
}

/** One entry of GET /api/v1/reports. */
/** One headline figure of GET /api/v1/dashboard. A null value is not known; the reason then says why. The address opens the rows it counts. */
export interface DashboardCard {
  id: string;
  label: string;
  value: number | null;
  total?: number;
  reason?: string;
  note?: string;
  href?: string;
}

/** The part of GET /api/v1/dashboard the plugin reads: its headline figures. */
export interface Dashboard {
  cards: DashboardCard[];
}

export interface ReportEntry {
  id: string;
  title: string;
}

export interface ReportCard {
  id: string;
  label: string;
  /** A whole number, or null: not known, and then reason says why. Never zero for a missing figure. */
  value: number | null;
  unit?: string;
  reason?: string;
  note?: string;
}

export interface Threshold {
  key: string;
  label: string;
  value: string;
  unit: string;
  flag: string;
}

export interface ReportList {
  id: string;
  title: string;
  rows: { label: string; value: number }[];
  reason?: string;
}

/** The rule the API publishes for a currency label: the page checks with this and has no rule of its own. */
export interface CurrencyRule {
  pattern: string;
  maxLength: number;
  message: string;
}

export interface Amounts {
  currency: string;
  total: number | null;
  note: string;
  rows: { namespace: string; vcpu: number | null; memory: number | null; storage: number | null; total: number | null }[];
}

/** GET /api/v1/reports/{id}. The rows of the report are the table with the same id. */
export interface Report {
  id: string;
  title: string;
  scope?: string;
  notes: string[];
  thresholds: Threshold[];
  thresholdsNote?: string;
  sentences?: string[];
  related?: ReportEntry[];
  summary: { cards: ReportCard[]; lists: ReportList[] };
  rates?: { currency: string; vcpuMonth: number | null; memoryGiBMonth: number | null; storageGiBMonth: number | null; currencyRule: CurrencyRule };
  amounts?: Amounts;
}

export type Severity = 'error' | 'warning' | 'info';

export interface FindingLink {
  table: string;
  filters: string[];
}

export interface Finding {
  id: string;
  check: string;
  severity: Severity;
  kind: string;
  namespace: string | null;
  object: string | null;
  objectKind: string;
  related: { kind: string; namespace: string; name: string }[];
  message: string;
  impact: string;
  fix: string;
  docUrl: string;
  /** The row of the object in its table; null for a finding about a set of objects. */
  link: FindingLink | null;
}

/** GET /api/v1/health. */
export interface Health {
  counts: Record<Severity, number>;
  total: number;
  findings: Finding[];
  /** One sentence for each check, or part of one, that could not tell. */
  notices: string[];
  kinds: string[];
  namespaces: string[];
}

export interface HealthFilters {
  severity: Severity | '';
  kind: string;
  ns: string;
}

/** What a person typed for the rates of a report that takes them, kept as text so a half-typed number stays as typed. */
export interface RateInputs {
  currency: string;
  vcpu: string;
  memory: string;
  storage: string;
}

/** The part of GET /api/v1/status that says what the caller may read. */
export interface Scope {
  fullRead: boolean;
  namespaces: string[];
}

export interface NodeFindings {
  node: string;
  findings: Finding[];
  notices: string[];
}

export interface VMFindings {
  vm: string;
  node: string | null;
  findings: Finding[];
  nodeFindings: Finding[];
  notices: string[];
}

export interface VMActivity {
  vm: string;
  state: 'ok' | 'not_installed' | 'refused' | 'partial';
  stateMessage?: string;
  columns: Column[];
  rows: Row[];
  coverage: { events: number; eventsSince: string | null };
  hiddenPodEvents: number;
}

export type GuestPartState = 'ok' | 'not_read' | 'not_connected' | 'refused' | 'failed';

export interface VMGuest {
  state: 'ok' | 'not_running' | 'not_connected';
  reason?: string;
  info: {
    state: GuestPartState;
    reason?: string;
    agentVersion?: string;
    hostname?: string;
    timezone?: string;
    os: { name?: string; prettyName?: string; kernelRelease?: string; machine?: string };
  };
  users: { state: GuestPartState; reason?: string; items: { name: string; domain?: string; loginTime: string | null }[] };
  fileSystems: {
    state: GuestPartState;
    reason?: string;
    source: 'guest agent' | 'metrics' | null;
    items: {
      mountPoint: string | null;
      fsType: string | null;
      diskName: string | null;
      capacityBytes: number | null;
      usedBytes: number | null;
      freeBytes: number | null;
      freePercent: number | null;
    }[];
  };
}

export interface Dial {
  value: number | null;
  max: number | null;
  unit: string;
  reason?: string;
  note?: string;
}

export interface VMMetrics {
  running: boolean;
  loading?: boolean;
  dials: Record<string, Dial>;
  series: { state: 'ready' | 'loading' | 'unavailable'; reason?: string };
  availability: { state: 'known' | 'not_known' | 'loading'; percent: number | null; windowSeconds?: number; sinceCreated?: boolean; reason?: string };
}

/** Where a Help link goes: the address of a manual page, relative to the back end's own address, and its title. */
export interface HelpEntry {
  path: string;
  title: string;
}

/** GET /api/v1/help: the manual page of every page of the web interface and of the plugin, by id. */
export interface Help {
  contents: HelpEntry;
  tables: Record<string, HelpEntry>;
  reports: Record<string, HelpEntry>;
  pages: Record<string, HelpEntry>;
  pluginPages: Record<string, HelpEntry>;
}

/** One hit of GET /api/v1/search: the text that matched, where, and the table filtered to the rows that share it. */
export interface SearchHit {
  column: string;
  label: string;
  value: string;
  rows: number;
  href: string;
  vm?: string;
}

export interface SearchGroup {
  table: string;
  title: string;
  total: number;
  hits: SearchHit[];
}

/** The answer of GET /api/v1/search. */
export interface SearchResult {
  total: number;
  truncated: boolean;
  groups: SearchGroup[];
}

/** One problem GET /api/v1/views/check found in a view. */
export interface ViewProblem {
  field: string;
  message: string;
}
