import { render, screen, waitFor, within } from '@testing-library/react';
import userEvent from '@testing-library/user-event';
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest';
import { fakeServer } from '../test-server';
import { activityServer, NO_AUDIT, NOTE, sampleActivity } from '../test-activity';
import { pageServer } from '../test-vmpage';
import VMPage from './VMPage';

vi.mock('@carbon/charts-react', () => ({
  GaugeChart: () => <div data-testid="gauge" />,
  LineChart: () => <div data-testid="line" />,
}));

const zone = process.env.TZ;
beforeEach(() => {
  window.localStorage.clear();
  window.history.replaceState(null, '', '/vms/prod/web-01');
  fakeServer();
  pageServer();
});
afterEach(() => {
  if (zone === undefined) delete process.env.TZ;
  else process.env.TZ = zone;
});

const activity = async () => within(await screen.findByRole('region', { name: 'Activity' }));

describe('the activity table on the VM page', () => {
  it('has a column for each default column of the activity table and a row for each thing that happened', async () => {
    activityServer();
    render(<VMPage ns="prod" name="web-01" pollMs={10} />);
    const a = await activity();
    expect(await a.findByRole('columnheader', { name: 'Time' })).toBeInTheDocument();
    for (const h of ['Task', 'Outcome', 'Who', 'Detail', 'Took']) expect(a.getByRole('columnheader', { name: h })).toBeInTheDocument();
    for (const hidden of ['VM', 'Namespace', 'Basis', 'Read from']) expect(a.queryByRole('columnheader', { name: hidden })).toBeNull();
    expect(a.getAllByRole('row')).toHaveLength(1 + 4);
    expect(a.getByRole('row', { name: /Restarted.*Succeeded.*The cluster.*Started again 20 s after a crash.*10s/ })).toBeInTheDocument();
    expect(a.getByRole('row', { name: /Migration.*Failed.*Failed after reaching PreparingTarget: the target node was preparing\./ })).toBeInTheDocument();
  });

  it("shows every time in the browser's own time zone", async () => {
    process.env.TZ = 'Asia/Tokyo';
    activityServer();
    render(<VMPage ns="prod" name="web-01" pollMs={10} />);
    const a = await activity();
    expect(await a.findByText('2026-11-19 20:55:20 GMT+9')).toBeInTheDocument();
    expect(a.getByText('2026-11-19 19:00:12 GMT+9')).toBeInTheDocument();
    expect(a.queryByText(/UTC/)).toBeNull();
  });

  it('says a name is not known, and how a name that is known is known', async () => {
    activityServer();
    render(<VMPage ns="prod" name="web-01" pollMs={10} />);
    const a = await activity();
    const failed = await a.findByRole('row', { name: /Migration.*Failed/ });
    expect(within(failed).getByText('Not known')).toBeInTheDocument();
    const unknownWhy = within(failed).getByRole('button', { name: /how this is known/i });
    await userEvent.click(unknownWhy);
    expect(unknownWhy).toHaveAttribute('aria-expanded', 'true');
    expect(within(failed).getByText(NO_AUDIT, { exact: false })).toBeInTheDocument();
    const restarted = a.getByRole('row', { name: /Restarted/ });
    expect(within(restarted).getByText('The cluster')).toBeInTheDocument();
    await userEvent.click(within(restarted).getByRole('button', { name: /how this is known/i }));
    expect(within(restarted).getByText(/run strategy is Always/)).toBeInTheDocument();
  });

  it('shows a missing duration and a missing time as a dash, never as zero', async () => {
    activityServer();
    render(<VMPage ns="prod" name="web-01" pollMs={10} />);
    const a = await activity();
    const stopped = await a.findByRole('row', { name: /Stopped/ });
    const cells = within(stopped).getAllByRole('cell');
    expect(cells[0]).toHaveTextContent(/^–$/);
    expect(cells[cells.length - 1]).toHaveTextContent(/^–$/);
    expect(stopped).toHaveTextContent('The VM records no stop time.');
    const migration = a.getByRole('row', { name: /Migration/ });
    expect(within(migration).getAllByRole('cell').at(-1)).toHaveTextContent(/^–$/);
  });

  it('says how far back events go and what the table leaves out', async () => {
    process.env.TZ = 'Asia/Tokyo';
    activityServer();
    render(<VMPage ns="prod" name="web-01" pollMs={10} />);
    const a = await activity();
    expect(await a.findByText(NOTE)).toBeInTheDocument();
    expect(a.getByText(/The oldest of 12 events read is from 2026-11-19 20:00:00 GMT\+9\./)).toBeInTheDocument();
  });

  it('says no events were read, rather than that nothing happened', async () => {
    activityServer(() => sampleActivity({ coverage: { events: 0, eventsSince: null } }));
    render(<VMPage ns="prod" name="web-01" pollMs={10} />);
    const a = await activity();
    expect(await a.findByText(/No events were read/)).toBeInTheDocument();
  });

  it('says nothing is recorded for a VM with no rows, and does not call that nothing happening', async () => {
    activityServer(() => sampleActivity({ rows: [] }));
    render(<VMPage ns="prod" name="web-01" pollMs={10} />);
    const a = await activity();
    expect(await a.findByText(/Nothing is recorded for this VM/)).toBeInTheDocument();
    expect(a.queryByRole('table')).toBeNull();
  });

  it('shows what could not be read in the activity section and leaves the rest of the page alone', async () => {
    activityServer(() => ({ status: 502, error: 'VirtLens could not read the cluster just now.' }));
    render(<VMPage ns="prod" name="web-01" pollMs={10} />);
    const a = await activity();
    expect(await a.findByText(/Activity could not be loaded/)).toBeInTheDocument();
    expect(a.getByText(/could not read the cluster just now/)).toBeInTheDocument();
    expect(screen.getByRole('region', { name: 'Hardware' })).toBeInTheDocument();
    await waitFor(() => expect(screen.queryByText('Could not load the VM')).toBeNull());
  });

  it('asks for the activity of the VM it shows, again when the data is read again', async () => {
    const server = activityServer();
    const { rerender } = render(<VMPage ns="prod" name="web-01" pollMs={10} version={0} />);
    await activity();
    await waitFor(() => expect(server.calls.map((u) => u.pathname)).toEqual(['/api/v1/vms/prod/web-01/activity']));
    rerender(<VMPage ns="prod" name="web-01" pollMs={10} version={1} />);
    await waitFor(() => expect(server.calls).toHaveLength(2));
  });

  it('says why no names are shown when the audit log could not be read, and that it holds only the newest requests when it is full', async () => {
    const why = 'Your rights do not allow reading the audit log (the LokiStack gateway answered HTTP 403).';
    activityServer(() => sampleActivity({ audit: { state: 'not_known', reason: why } }));
    const { unmount } = render(<VMPage ns="prod" name="web-01" pollMs={10} />);
    expect(await (await activity()).findByText(why)).toBeInTheDocument();
    unmount();
    activityServer(() => sampleActivity({ audit: { state: 'read', truncated: true } }));
    render(<VMPage ns="prod" name="web-01" pollMs={10} />);
    expect(await (await activity()).findByText(/newest 200 requests of the last 30 days/)).toBeInTheDocument();
  });

  it('opens with two short sentences in body size and keeps the rest behind Show details', async () => {
    activityServer(() => sampleActivity({ audit: { state: 'not_known', reason: 'The LokiStack gateway did not answer.', detail: 'The gateway did not answer the audit query (no answer: dial tcp: lookup logging-loki-gateway-http.openshift-logging.svc on 172.26.0.10:53: no such host) at 12:00 UTC.' } }));
    render(<VMPage ns="prod" name="web-01" pollMs={10} />);
    const a = await activity();
    const intro = await a.findByRole('group', { name: 'About this list' });
    const sentences = within(intro).getAllByTestId('activity-sentence');
    expect(sentences.map((p) => p.textContent)).toEqual([expect.stringMatching(/^The oldest of 12 events read is from /), 'The LokiStack gateway did not answer.']);
    for (const p of sentences) {
      expect(p).toHaveClass('cds--type-body-02');
      expect(p).not.toHaveClass('vl-card-note');
    }
    const panel = within(intro).getByTestId('activity-details');
    expect(panel).not.toBeVisible();
    expect(within(panel).getByText(NOTE)).toBeInTheDocument();
    expect(within(panel).getByText(/no such host/)).toBeInTheDocument();
    await userEvent.click(within(intro).getByRole('button', { name: 'Show details' }));
    expect(panel).toBeVisible();
    expect(within(intro).getByRole('button', { name: 'Hide details' })).toHaveAttribute('aria-expanded', 'true');
  });

  it('never prints the raw error outside the details', async () => {
    activityServer(() => sampleActivity({ audit: { state: 'not_known', reason: 'The LokiStack gateway did not answer.', detail: 'dial tcp: lookup logging-loki-gateway-http.openshift-logging.svc: no such host' } }));
    render(<VMPage ns="prod" name="web-01" pollMs={10} />);
    const a = await activity();
    const intro = await a.findByRole('group', { name: 'About this list' });
    const raw = a.getAllByText(/dial tcp/);
    expect(raw).toHaveLength(1);
    expect(intro.querySelector('[data-testid="activity-details"]')).toContainElement(raw[0]);
  });

  it('puts the note about a full audit answer in the introduction, and has no button when there is nothing to add', async () => {
    activityServer(() => sampleActivity({ stateMessage: '', audit: { state: 'read', truncated: true } }));
    render(<VMPage ns="prod" name="web-01" pollMs={10} />);
    const a = await activity();
    expect(await a.findByText(/newest 200 requests of the last 30 days/)).toHaveAttribute('data-testid', 'activity-sentence');
    expect(a.queryByRole('button', { name: 'Show details' })).toBeNull();
  });
});
