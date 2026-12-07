import { render, screen, waitFor, within } from '@testing-library/react';
import { MemoryRouter } from 'react-router-dom';
import { consoleFetchJSON } from '@openshift-console/dynamic-plugin-sdk';
import NodeTab from './NodeTab';
import VMTab from './VMTab';
import { drainReportPath, nodeFindingsPath, nodeTablePath, vmActivityPath, vmFindingsPath, vmGuestPath, vmMetricsPath } from '../api/routes';
import type { Column, Row } from '../api/types';
import { formatCell, formatLocalTime } from '../format';
import { digitsOfAnswers, nodeObject, recordedAnswers, serveRecorded, unexplainedDigits, unexplainedDigitsOn, vmObject } from '../tab-test-utils';

// The tab and the standalone VM page read the same routes. These tests render the tab from the
// recorded answers of those routes and check that each value it shows is the API's value, and
// that it shows no number the API did not send.

const fetchJSON = jest.mocked(consoleFetchJSON);
const answer = <T,>(path: string) => recordedAnswers[path] as T;
const dash = '–Not known';
type FindingText = { check: string; severity: string; message: string; fix: string };

/** What a cell of a row should read, from the API's value alone. */
const expectedCell = (column: Column, row: Row) => {
  const value = row.cells[column.key];
  return value === null || value === undefined ? dash : column.type === 'time' ? formatLocalTime(String(value)) : formatCell(value, column.type);
};
const cellsOf = (row: HTMLElement) => within(row).getAllByRole('cell').map((c) => c.textContent);
const bodyRows = (table: HTMLElement) => within(table).getAllByRole('row').slice(1);

const VMS: [string, string][] = [
  ['prod', 'web-01'],
  ['prod', 'legacy-app'],
  ['prod', 'report-01'],
  ['data', 'etl-01'],
];

describe.each(VMS)('the tab of VM %s/%s shows what the API says', (ns, name) => {
  const paths = [vmFindingsPath(ns, name), vmActivityPath(ns, name, false), vmGuestPath(ns, name), vmMetricsPath(ns, name)];

  async function shown() {
    serveRecorded(fetchJSON);
    const view = render(
      <MemoryRouter>
        <VMTab obj={vmObject(ns, name)} />
      </MemoryRouter>,
    );
    await screen.findByRole('heading', { name: 'Guest details' });
    await screen.findByRole('heading', { name: 'Activity' });
    await waitFor(() => expect(screen.queryAllByRole('progressbar')).toHaveLength(0));
    await waitFor(() => expect(screen.getAllByRole('group').length).toBeGreaterThan(5));
    return view;
  }

  it('shows each finding with its API check, severity, message and fix', async () => {
    await shown();
    const findings = answer<{ findings: FindingText[]; nodeFindings: FindingText[]; notices: string[] }>(paths[0]);
    for (const f of [...findings.findings, ...findings.nodeFindings]) {
      expect((await screen.findAllByText(f.message)).length).toBeGreaterThan(0);
      expect(screen.getAllByText(f.fix).length).toBeGreaterThan(0);
      expect(screen.getAllByText(f.check).length).toBeGreaterThan(0);
    }
    for (const n of findings.notices) expect(screen.getByText(n)).toBeInTheDocument();
  });

  it('shows each activity row cell by cell, in the API default columns, with the basis beside Who', async () => {
    await shown();
    const activity = answer<{ columns: Column[]; rows: Row[] }>(paths[1]);
    const columns = activity.columns.filter((c) => c.default || c.key === 'basis');
    const table = screen.queryByRole('grid', { name: 'Activity' });
    if (activity.rows.length === 0) return expect(table).toBeNull();
    expect(within(table as HTMLElement).getAllByRole('columnheader').map((h) => h.textContent)).toEqual(columns.map((c) => c.label));
    const rows = bodyRows(table as HTMLElement);
    expect(rows).toHaveLength(activity.rows.length);
    activity.rows.forEach((r, i) => expect(cellsOf(rows[i])).toEqual(columns.map((c) => expectedCell(c, r))));
  });

  it('shows each guest file system cell by cell', async () => {
    await shown();
    const guest = answer<{ fileSystems: { items: Record<string, string | number | null>[] } }>(paths[2]);
    const items = guest.fileSystems.items;
    const table = screen.queryByRole('grid', { name: 'Guest file systems' });
    if (items.length === 0) return expect(table).toBeNull();
    const text = (v: string | number | null, type: string) => (v === null ? dash : formatCell(v, type));
    const rows = bodyRows(table as HTMLElement);
    expect(rows).toHaveLength(items.length);
    items.forEach((f, i) =>
      expect(cellsOf(rows[i])).toEqual([
        text(f.mountPoint, 'string'),
        text(f.fsType, 'string'),
        text(f.diskName, 'string'),
        text(f.capacityBytes, 'bytes'),
        text(f.usedBytes, 'bytes'),
        text(f.freeBytes, 'bytes'),
        f.freePercent === null ? dash : `${Number.parseFloat(Number(f.freePercent).toFixed(1))} %`,
      ]),
    );
  });

  it('shows each guest detail the API gives and a dash for each it does not', async () => {
    await shown();
    const guest = answer<{ state: string; reason?: string; info: { agentVersion?: string; hostname?: string; timezone?: string; os: { prettyName?: string; kernelRelease?: string; machine?: string } } }>(paths[2]);
    if (guest.state !== 'ok') return expect(screen.getAllByText(guest.reason as string).length).toBeGreaterThan(0);
    const facts = { 'Operating system': guest.info.os.prettyName, Kernel: guest.info.os.kernelRelease, Architecture: guest.info.os.machine, 'Agent version': guest.info.agentVersion, Hostname: guest.info.hostname, 'Time zone': guest.info.timezone };
    for (const [label, value] of Object.entries(facts)) {
      const term = screen.getByText(label, { selector: 'dt *, dt' });
      const details = term.closest('.pf-v6-c-description-list__group')?.querySelector('dd') as HTMLElement;
      expect(details.textContent).toBe(value === undefined || value === '' ? dash : value);
    }
  });

  it('shows each dial as the API gives it', async () => {
    await shown();
    const metrics = answer<{ dials: Record<string, { value: number | null; max: number | null; unit: string; reason?: string; note?: string }> }>(paths[3]);
    for (const [id, dial] of Object.entries(metrics.dials)) {
      const label = { cpu: 'CPU', cpuReady: 'CPU ready', memory: 'Memory', storage: 'Storage', netRx: 'Network in', netTx: 'Network out', iopsRead: 'Read IOPS', iopsWrite: 'Write IOPS', latencyRead: 'Read latency', latencyWrite: 'Write latency' }[id] as string;
      const card = screen.getByRole('group', { name: label });
      if (dial.value === null) {
        expect(card).toHaveTextContent(dash);
        if (dial.reason) expect(card).toHaveTextContent(dial.reason);
        // What the card says besides the API's own sentences has no digit: a missing figure is not a 0.
        expect((card.textContent ?? '').replace(dial.reason ?? '', '').replace(dial.note ?? '', '')).not.toMatch(/\d/);
      } else {
        const unit = dial.unit === 'bytes' ? (v: number) => formatCell(v, 'bytes') : dial.unit === 'bytes/s' ? (v: number) => `${formatCell(v, 'bytes')}/s` : dial.unit === 'percent' ? (v: number) => `${Number.parseFloat(v.toFixed(2))} %` : dial.unit === 'cores' ? (v: number) => String(Number.parseFloat(v.toFixed(3))) : (v: number) => `${Number.parseFloat(v.toFixed(2))} ${dial.unit}`;
        const cores = dial.unit === 'cores' ? ' cores' : '';
        const expected = dial.max && dial.unit !== 'percent' ? `${unit(dial.value)} of ${unit(dial.max)}${cores}` : `${unit(dial.value)}${cores}`;
        expect(card).toHaveTextContent(expected);
      }
      if (dial.note) expect(card).toHaveTextContent(dial.note);
    }
  });

  it('shows no number that none of the answers account for', async () => {
    const { container } = await shown();
    const allowed = digitsOfAnswers([...paths.map((p) => answer(p)), { namespace: ns, name }]);
    expect(unexplainedDigitsOn(container, allowed)).toEqual([]);
  });
});

describe('the check that no number is invented', () => {
  it('flags a figure that no answer holds', () => {
    const allowed = digitsOfAnswers([answer(vmGuestPath('prod', 'web-01'))]);
    expect(unexplainedDigits('Used 40 GiB of 4711 GiB', allowed)).toContain('4711');
    expect(unexplainedDigits('42949672960 bytes', allowed)).toEqual([]);
  });

  it('flags a zero that stands where the API sent null', () => {
    expect(unexplainedDigits('CPU 0', digitsOfAnswers([{ value: null }]))).toEqual(['0']);
  });
});

describe.each(['node-3', 'node-1', 'node-5'])('the tab of node %s shows what the API says', (node) => {
  async function shown() {
    serveRecorded(fetchJSON);
    const view = render(
      <MemoryRouter>
        <NodeTab obj={nodeObject(node)} />
      </MemoryRouter>,
    );
    await screen.findByRole('grid', { name: 'Virtual machines' }).catch(() => undefined);
    await screen.findByRole('heading', { name: 'Virtual machines on this node' });
    await waitFor(() => expect(screen.queryAllByRole('progressbar')).toHaveLength(0));
    await screen.findByRole('grid', { name: 'What a drain does to each VM' }).catch(() => undefined);
    return view;
  }

  it.each([
    ['readiness', 'Node drain readiness'],
    ['perVM', 'What a drain does to each VM'],
    ['onNode', 'Virtual machines'],
  ] as const)('shows the %s rows cell by cell, in the API default columns', async (id, title) => {
    await shown();
    const rows = answer<{ rows: Row[] }>(nodeTablePath(id, node)).rows;
    const columns = (answer<{ tables: { id: string; title: string; columns: Column[] }[] }>('/api/v1/tables').tables.find((t) => t.title === title) ??
      { columns: [] as Column[] }).columns.filter((c) => c.default);
    if (rows.length === 0) return;
    const table = await screen.findByRole('grid', { name: title });
    expect(within(table).getAllByRole('columnheader').map((h) => h.textContent)).toEqual(columns.map((c) => c.label));
    const shownRows = bodyRows(table);
    expect(shownRows).toHaveLength(rows.length);
    rows.forEach((r, i) => expect(cellsOf(shownRows[i])).toEqual(columns.map((c) => expectedCell(c, r))));
  });

  it("shows each finding the back end gives for the node, and no other, with the node's notices", async () => {
    await shown();
    const given = answer<{ findings: FindingText[]; notices: string[] }>(nodeFindingsPath(node));
    if (given.findings.length === 0) return expect(screen.queryByRole('grid', { name: `Findings about node ${node}` })).toBeNull();
    const table = await screen.findByRole('grid', { name: `Findings about node ${node}` });
    expect(bodyRows(table)).toHaveLength(given.findings.length);
    const text = table.textContent ?? '';
    for (const f of given.findings) for (const part of [f.check, f.message, f.fix]) expect(text).toContain(part);
    for (const n of given.notices) expect(screen.getByText(n)).toBeInTheDocument();
  });

  it('shows no number that none of the answers account for', async () => {
    const { container } = await shown();
    const answers = [nodeFindingsPath(node), drainReportPath(), nodeTablePath('readiness', node), nodeTablePath('perVM', node), nodeTablePath('onNode', node)].map((p) => answer(p));
    const allowed = digitsOfAnswers([...answers, { node }]);
    expect(unexplainedDigitsOn(container, allowed)).toEqual([]);
  });
});

describe('what the tabs show, written out in full for one recorded answer', () => {
  // These strings are written by hand, not computed from the answers or by the plugin's own
  // formatters, so a wrong format (a time cut to the hour, a size in the wrong unit) fails here.
  const activityRows = [
    ['2026-11-18 23:55:58 GMT+9', 'Started', 'Succeeded', dash, dash, '0m', "Who did it is not known: it needs the cluster's audit log, which this version does not read."],
    ['2026-05-25 01:50:04 GMT+9'],
  ];
  const fileSystems = [
    ['/', 'xfs', 'vda4', '40 GiB', '21.2 GiB', '18.8 GiB', '47 %'],
    ['/boot', 'xfs', 'vda3', '1 GiB', '583.7 MiB', '440.3 MiB', '43 %'],
  ];

  async function vmTab() {
    serveRecorded(fetchJSON);
    render(
      <MemoryRouter>
        <VMTab obj={vmObject('prod', 'web-01')} />
      </MemoryRouter>,
    );
    const activity = await screen.findByRole('grid', { name: 'Activity' });
    const guest = await screen.findByRole('grid', { name: 'Guest file systems' });
    await waitFor(() => expect(screen.getAllByRole('group').length).toBeGreaterThan(5));
    return {
      activity: bodyRows(activity).map(cellsOf),
      guest: bodyRows(guest).map(cellsOf),
    };
  }

  const same = (shown: (string | null)[][], want: string[][]) => want.every((row, i) => row.every((text, j) => shown[i]?.[j] === text));

  it('shows the activity times in the browser zone and the guest file systems in binary units', async () => {
    const shown = await vmTab();
    expect(same(shown.activity, activityRows)).toBe(true);
    expect(shown.guest).toEqual(fileSystems);
    expect(within(screen.getByRole('group', { name: 'CPU ready' })).getByText('0.4 %')).toBeInTheDocument();
    expect(within(screen.getByRole('group', { name: 'Read IOPS' })).getByText('254 ops/s')).toBeInTheDocument();
  });

  it('would fail if the times were cut to the hour, a unit were wrong or a percentage were rounded', async () => {
    const shown = await vmTab();
    const cut = shown.activity.map((row) => row.map((c) => (c ?? '').replace(/(\d\d:)\d\d:\d\d/, '$100:00')));
    expect(same(cut, activityRows)).toBe(false);
    const wrongUnit = shown.guest.map((row) => row.map((c) => (c ?? '').replace('GiB', 'GB')));
    expect(wrongUnit).not.toEqual(fileSystems);
    const rounded = shown.guest.map((row) => row.map((c) => (c ?? '').replace('47 %', '50 %')));
    expect(rounded).not.toEqual(fileSystems);
  });

  it("shows a node's first VM row as the API's cells in the units a person reads", async () => {
    serveRecorded(fetchJSON);
    render(
      <MemoryRouter>
        <NodeTab obj={nodeObject('node-3')} />
      </MemoryRouter>,
    );
    const table = await screen.findByRole('grid', { name: 'Virtual machines' });
    expect(cellsOf(bodyRows(table)[0]).slice(0, 5)).toEqual(['etl-01', 'data', 'Running', '8', '48 GiB']);
    expect(cellsOf(bodyRows(table)[1]).slice(0, 5)).toEqual(['proxy-02', 'edge', 'Stopped', '1', '1 GiB']);
  });
});
