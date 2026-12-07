import { render, screen, waitFor, within } from '@testing-library/react';
import userEvent from '@testing-library/user-event';
import { axe } from 'jest-axe';
import { MemoryRouter, Route } from 'react-router-dom';
import { consoleFetchJSON } from '@openshift-console/dynamic-plugin-sdk';
import NodeTab from './NodeTab';
import { drainReportPath, HELP_PATH, nodeFindingsPath, nodeTablePath, nodeVMsPage, TABLES_PATH } from '../api/routes';
import { nodeObject, recordedAnswers, serveRecorded } from '../tab-test-utils';
import { bareText } from '../test-layout';

const fetchJSON = jest.mocked(consoleFetchJSON);

function open(name: string) {
  const places: string[] = [];
  const view = render(
    <MemoryRouter>
      <NodeTab obj={nodeObject(name)} />
      <Route
        render={({ location }) => {
          places.push(location.pathname + location.search);
          return null;
        }}
      />
    </MemoryRouter>,
  );
  return { ...view, places };
}

const heading = (name: string) => screen.findByRole('heading', { name });
const answerOf = (path: string) => recordedAnswers[path] as { rows: { id: string; cells: Record<string, unknown> }[]; total: number };

describe('the VirtLens tab of a node', () => {
  it('draws each section as a PatternFly card, with every piece of text in a PatternFly component', async () => {
    serveRecorded(fetchJSON);
    const { container } = open('node-3');
    await screen.findByRole('grid', { name: 'Virtual machines' });
    await screen.findByRole('grid', { name: 'What a drain does to each VM' });
    for (const name of ['Findings', 'Drain readiness', 'Virtual machines on this node']) expect(screen.getByRole('region', { name })).toHaveClass('pf-v6-c-card');
    expect(bareText(container)).toEqual([]);
  });

  it('asks the back end for this node only: the tables, its findings, the drain note and three filtered tables', async () => {
    const served = serveRecorded(fetchJSON);
    open('node-3');
    await heading('Virtual machines on this node');
    await screen.findByRole('grid', { name: 'Virtual machines' });
    expect([...new Set(served.requested)].filter((p) => p !== HELP_PATH).sort()).toEqual(
      [
        TABLES_PATH,
        nodeFindingsPath('node-3'),
        drainReportPath(),
        nodeTablePath('readiness', 'node-3'),
        nodeTablePath('perVM', 'node-3'),
        nodeTablePath('onNode', 'node-3'),
      ].sort(),
    );
  });

  it('has a section for findings, drain readiness and the VMs on the node', async () => {
    serveRecorded(fetchJSON);
    open('node-3');
    for (const name of ['Findings', 'Drain readiness', 'Virtual machines on this node']) expect(await heading(name)).toBeInTheDocument();
  });

  it('shows exactly the findings the back end gives for the node, including one about a VM that only names the node', async () => {
    serveRecorded(fetchJSON);
    open('node-5');
    const answer = recordedAnswers[nodeFindingsPath('node-5')] as { findings: { id: string; objectKind: string; message: string }[] };
    expect(answer.findings.some((f) => f.objectKind !== 'Node')).toBe(true);
    for (const f of answer.findings) expect(await screen.findByText(f.message)).toBeInTheDocument();
    const table = await screen.findByRole('grid', { name: 'Findings about node node-5' });
    expect(within(table).getAllByRole('row')).toHaveLength(answer.findings.length + 1);
  });

  it('says what the checks could not tell', async () => {
    serveRecorded(fetchJSON);
    open('node-3');
    const all = recordedAnswers[nodeFindingsPath('node-3')] as { notices: string[] };
    expect(all.notices.length).toBeGreaterThan(0);
    for (const n of all.notices) expect(await screen.findByText(n)).toBeInTheDocument();
  });

  it('shows no finding as no finding, not as healthy', async () => {
    serveRecorded(fetchJSON);
    open('node-4');
    expect(await screen.findByText('VirtLens raised no finding for this node.')).toBeInTheDocument();
    expect(screen.queryByText(/\bhealthy\b/i)).toBeNull();
  });

  it("shows the drain readiness of this node as the API gives it, with the API's note on what is not checked", async () => {
    serveRecorded(fetchJSON);
    open('node-3');
    const table = await screen.findByRole('grid', { name: 'Node drain readiness' });
    const row = answerOf(nodeTablePath('readiness', 'node-3')).rows[0];
    expect(within(table).getAllByRole('row')).toHaveLength(2);
    expect(within(table).getAllByText(String(row.cells.verdict)).length).toBeGreaterThan(0);
    const report = recordedAnswers[drainReportPath()] as { notes: string[] };
    for (const n of report.notes) expect(await screen.findByText(n)).toBeInTheDocument();
    expect(await screen.findByRole('grid', { name: 'What a drain does to each VM' })).toBeInTheDocument();
  });

  it('lists the VMs on the node, with the API title, and no more rows than the API sent', async () => {
    serveRecorded(fetchJSON);
    open('node-3');
    const table = await screen.findByRole('grid', { name: 'Virtual machines' });
    const answer = answerOf(nodeTablePath('onNode', 'node-3'));
    expect(within(table).getAllByRole('row')).toHaveLength(answer.rows.length + 1);
    for (const r of answer.rows) expect(within(table).getByText(String(r.cells.name))).toBeInTheDocument();
  });

  it('says how many VMs there are when the page holds fewer, and opens the inventory table of them', async () => {
    const base = answerOf(nodeTablePath('onNode', 'node-3'));
    serveRecorded(fetchJSON, { [nodeTablePath('onNode', 'node-3')]: { ...base, total: 250 } });
    const { places } = open('node-3');
    expect(await screen.findByText('Showing 4 of 250 VMs on this node.')).toBeInTheDocument();
    await userEvent.click(screen.getByRole('link', { name: 'Open all of them in the inventory tables' }));
    expect(places[places.length - 1]).toBe(nodeVMsPage('node-3'));
  });

  it('shows a table the cluster cannot give as the API says, not as an empty table', async () => {
    const base = answerOf(nodeTablePath('readiness', 'node-3'));
    serveRecorded(fetchJSON, { [nodeTablePath('readiness', 'node-3')]: { ...base, state: 'refused', stateMessage: 'You may not list instances.', rows: [], total: 0 } });
    open('node-3');
    expect(await screen.findByText('You may not list instances.')).toBeInTheDocument();
  });
});

describe('when the tab cannot show the node', () => {
  it('says why, once, when the tables cannot be read', async () => {
    serveRecorded(fetchJSON, { [TABLES_PATH]: { status: 0 } });
    open('node-3');
    expect(await screen.findByRole('heading', { name: 'VirtLens did not answer' })).toBeInTheDocument();
    expect(screen.queryByRole('heading', { name: 'Findings' })).toBeNull();
  });

  it.each([
    [401, 'Your sign-in ended'],
    [403, 'You may not read this'],
    [503, 'VirtLens has not finished its first read'],
  ])('says why when the answer is %i', async (status, title) => {
    serveRecorded(fetchJSON, { [TABLES_PATH]: { status, json: { error: 'The API sentence.' } } });
    open('node-3');
    expect(await screen.findByRole('heading', { name: title })).toBeInTheDocument();
    expect(screen.getByText('The API sentence.')).toBeInTheDocument();
  });

  it('says why the findings could not be read, and still shows the rest', async () => {
    serveRecorded(fetchJSON, { [nodeFindingsPath('node-3')]: { status: 502, json: { error: 'The cluster did not answer.' } } });
    open('node-3');
    expect(await screen.findByRole('heading', { name: 'Findings: VirtLens could not read the cluster' })).toBeInTheDocument();
    expect(await screen.findByText('The cluster did not answer.')).toBeInTheDocument();
    expect(await screen.findByRole('grid', { name: 'Virtual machines' })).toBeInTheDocument();
  });

  it('shows a spinner while the node is not yet known to the page', () => {
    serveRecorded(fetchJSON);
    render(
      <MemoryRouter>
        <NodeTab />
      </MemoryRouter>,
    );
    expect(screen.getByRole('progressbar', { name: 'Loading' })).toBeInTheDocument();
    expect(fetchJSON).not.toHaveBeenCalled();
  });
});

const reasons: [number, string][] = [
  [0, 'VirtLens did not answer'],
  [401, 'Your sign-in ended'],
  [403, 'You may not read this'],
  [404, 'VirtLens has nothing by that name that you may read'],
  [502, 'VirtLens could not read the cluster'],
  [503, 'VirtLens has not finished its first read'],
];

describe('when one part of the node tab cannot be shown', () => {
  const parts: [string, (node: string) => string, string][] = [
    ['the findings', nodeFindingsPath, 'Findings'],
    ['drain readiness rows', (n) => nodeTablePath('readiness', n), 'Node drain readiness'],
    ['drain rows per VM', (n) => nodeTablePath('perVM', n), 'What a drain does to each VM'],
    ['VMs on the node', (n) => nodeTablePath('onNode', n), 'Virtual machines'],
  ];
  describe.each(parts)('the %s', (_what, path, section) => {
    it.each(reasons)('says in its own heading why it is missing when the answer is %i, and the rest stays', async (status, reason) => {
      serveRecorded(fetchJSON, { [path('node-3')]: { status, json: status === 0 ? undefined : { error: 'The API sentence.' } } });
      open('node-3');
      expect(await screen.findByRole('heading', { name: `${section}: ${reason}` })).toBeInTheDocument();
      expect(screen.getAllByRole('heading', { name: new RegExp(`^${section}: `) })).toHaveLength(1);
      expect(await heading('Drain readiness')).toBeInTheDocument();
    });
  });
});

describe('accessibility of the node tab', () => {
  it.each(['node-3', 'node-1'])('has no axe violation for %s', async (name) => {
    serveRecorded(fetchJSON);
    const { container } = open(name);
    await screen.findByRole('grid', { name: 'Virtual machines' });
    await screen.findByRole('grid', { name: 'What a drain does to each VM' });
    await waitFor(() => expect(screen.queryAllByRole('progressbar')).toHaveLength(0));
    expect(await axe(container)).toHaveNoViolations();
  });
});
