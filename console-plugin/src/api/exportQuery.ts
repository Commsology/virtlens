export type ReportFormat = 'html' | 'json' | 'ansible' | 'pdf';

/** What the person chose for a report. The back end checks every value and says what is wrong; nothing is checked here. */
export interface ExportChoice {
  namespaces: string[];
  nodes: string[];
  labels: string[];
  /** The ids of the tables to include, or null for all of them. */
  sections: string[] | null;
}

/** The address of a report of the chosen format and VMs. A section is named only when some table is left out. */
export function exportPath(format: ReportFormat, choice: ExportChoice): string {
  const query = new URLSearchParams({ format });
  choice.sections?.forEach((id) => query.append('section', id));
  choice.namespaces.forEach((v) => query.append('namespace', v));
  choice.nodes.forEach((v) => query.append('node', v));
  choice.labels.forEach((v) => query.append('label', v));
  return `/api/v1/export?${query.toString()}`;
}
