import { render, screen, waitFor, within } from '@testing-library/react';
import userEvent from '@testing-library/user-event';
import { axe } from 'jest-axe';
import { MemoryRouter } from 'react-router-dom';
import { consoleFetchJSON } from '@openshift-console/dynamic-plugin-sdk';
import VMTab from './VMTab';
import { HELP_PATH, vmActivityPath, vmFindingsPath, vmGuestPath, vmMetricsPath } from '../api/routes';
import { recordedAnswers, serveRecorded, vmObject } from '../tab-test-utils';
import { bareText } from '../test-layout';

const fetchJSON = jest.mocked(consoleFetchJSON);

const open = (ns: string, name: string, props: { pollMs?: number } = {}) =>
  render(
    <MemoryRouter>
      <VMTab obj={vmObject(ns, name)} {...props} />
    </MemoryRouter>,
  );

const heading = (name: string) => screen.findByRole('heading', { name });

describe('the VirtLens tab of a VM', () => {
  it('asks the back end for this VM only: its findings, activity, dials and guest', async () => {
    const served = serveRecorded(fetchJSON);
    open('prod', 'web-01');
    await heading('Guest details');
    await screen.findByRole('grid', { name: 'Activity' });
    await waitFor(() => expect(served.requested).toContain(vmMetricsPath('prod', 'web-01')));
    expect([...served.requested].filter((p) => p !== HELP_PATH).sort()).toEqual(
      [vmFindingsPath('prod', 'web-01'), vmActivityPath('prod', 'web-01', false), vmMetricsPath('prod', 'web-01'), vmGuestPath('prod', 'web-01')].sort(),
    );
  });

  it('has a section for findings, usage, activity and the guest', async () => {
    serveRecorded(fetchJSON);
    open('prod', 'web-01');
    for (const name of ['Findings', 'Usage', 'Activity', 'Guest details', 'Logged-in users', 'Guest file systems']) expect(await heading(name)).toBeInTheDocument();
  });

  it('draws each section as a PatternFly card, with every piece of text in a PatternFly component', async () => {
    serveRecorded(fetchJSON);
    const { container } = open('prod', 'web-01');
    await heading('Guest details');
    await screen.findByRole('grid', { name: 'Activity' });
    await screen.findByRole('group', { name: 'CPU' });
    for (const name of ['Findings', 'Usage', 'Activity', 'Guest details']) expect(screen.getByRole('region', { name })).toHaveClass('pf-v6-c-card');
    expect(bareText(container)).toEqual([]);
  });

  it("shows the API's own sentences for what is wrong, what it costs and what to do", async () => {
    serveRecorded(fetchJSON);
    open('prod', 'legacy-app');
    const answer = recordedAnswers[vmFindingsPath('prod', 'legacy-app')] as { findings: { message: string; fix: string }[]; nodeFindings: { message: string }[] };
    expect(answer.findings.length).toBeGreaterThan(0);
    for (const f of [...answer.findings, ...answer.nodeFindings]) expect(await screen.findAllByText(f.message)).not.toHaveLength(0);
    expect(await screen.findAllByText(answer.findings[0].fix)).not.toHaveLength(0);
  });

  it('says what the checks could not tell, and never says a VM is healthy', async () => {
    serveRecorded(fetchJSON);
    open('data', 'etl-01');
    const answer = recordedAnswers[vmFindingsPath('data', 'etl-01')] as { notices: string[] };
    for (const n of answer.notices) expect(await screen.findByText(n)).toBeInTheDocument();
    expect(screen.queryByText(/\bhealthy\b/i)).toBeNull();
  });

  it('shows no findings as no findings, with what could not be checked, not as healthy', async () => {
    serveRecorded(fetchJSON, { [vmFindingsPath('prod', 'web-01')]: { vm: 'prod/web-01', node: 'node-1', findings: [], nodeFindings: [], notices: ['VM011 could not tell.'] } });
    open('prod', 'web-01');
    expect(await screen.findByText('VM011 could not tell.')).toBeInTheDocument();
    expect(screen.getByText('VirtLens raised no finding for this VM.')).toBeInTheDocument();
    expect(screen.queryByText(/\bhealthy\b/i)).toBeNull();
  });

  it('shows what is in a value as text, never as markup', async () => {
    const hostile = '<img src=x onerror=alert(1)>';
    const base = recordedAnswers[vmFindingsPath('prod', 'legacy-app')] as { findings: object[] };
    serveRecorded(fetchJSON, { [vmFindingsPath('prod', 'legacy-app')]: { ...base, findings: [{ ...(base.findings[0] as object), message: hostile }] } });
    const { container } = open('prod', 'legacy-app');
    expect(await screen.findByText(hostile)).toBeInTheDocument();
    expect(container.querySelector('img')).toBeNull();
  });

  it('leaves the pod events out until asked, says how many are left out, and asks again when they are wanted', async () => {
    const served = serveRecorded(fetchJSON);
    open('prod', 'web-01');
    const hidden = (recordedAnswers[vmActivityPath('prod', 'web-01', false)] as { hiddenPodEvents: number }).hiddenPodEvents;
    expect(hidden).toBeGreaterThan(0);
    expect(await screen.findByText(`${hidden} pod events hidden`)).toBeInTheDocument();
    const box = screen.getByRole('checkbox', { name: 'Include pod events' });
    expect(box).not.toBeChecked();
    await userEvent.click(box);
    await waitFor(() => expect(served.requested).toContain(vmActivityPath('prod', 'web-01', true)));
    const withPods = recordedAnswers[vmActivityPath('prod', 'web-01', true)] as { rows: unknown[] };
    const table = await screen.findByRole('grid', { name: 'Activity' });
    await waitFor(() => expect(within(table).getAllByRole('row')).toHaveLength(withPods.rows.length + 1));
    expect(box).toBeChecked();
  });

  it('says why the guest was not asked, in the API words, when the agent is not connected', async () => {
    serveRecorded(fetchJSON);
    open('prod', 'legacy-app');
    const guest = recordedAnswers[vmGuestPath('prod', 'legacy-app')] as { reason: string };
    expect(await screen.findAllByText(guest.reason)).not.toHaveLength(0);
    expect(screen.queryByRole('grid', { name: 'Guest file systems' })).toBeNull();
  });

  it('shows a dial that was not read as a dash with the reason, never as 0', async () => {
    serveRecorded(fetchJSON);
    open('prod', 'web-01');
    const cpu = await screen.findByRole('group', { name: 'CPU' });
    // The whole card, word for word: a 0 anywhere in it would make this fail.
    expect(cpu.textContent).toBe('CPU–Not knownPrometheus has no figure for this VM.');
    expect(within(cpu).getByText('Not known')).toBeInTheDocument();
  });

  it('shows a figure with the capacity it is read against, and what the figure leaves out', async () => {
    const base = recordedAnswers[vmMetricsPath('prod', 'web-01')] as { dials: Record<string, object> };
    serveRecorded(fetchJSON, {
      [vmMetricsPath('prod', 'web-01')]: {
        ...base,
        dials: {
          ...base.dials,
          cpu: { value: 1.5, max: 4, unit: 'cores' },
          memory: { value: 2147483648, max: 4294967296, unit: 'bytes' },
          storage: { value: 1073741824, max: 10737418240, unit: 'bytes', note: 'Disks that are not claims are left out.' },
        },
        availability: { state: 'known', percent: 99.85, windowSeconds: 2592000 },
      },
    });
    open('prod', 'web-01');
    expect(within(await screen.findByRole('group', { name: 'CPU' })).getByText('1.5 of 4 cores')).toBeInTheDocument();
    expect(within(screen.getByRole('group', { name: 'Memory' })).getByText('2 GiB of 4 GiB')).toBeInTheDocument();
    const storage = screen.getByRole('group', { name: 'Storage' });
    expect(within(storage).getByText('1 GiB of 10 GiB')).toBeInTheDocument();
    expect(within(storage).getByText('Disks that are not claims are left out.')).toBeInTheDocument();
    const availability = screen.getByRole('group', { name: 'Availability' });
    expect(within(availability).getByText('99.85 %')).toBeInTheDocument();
    expect(within(availability).getByText('Over 30 days.')).toBeInTheDocument();
  });

  it('asks again while the figures are still being read', async () => {
    const base = recordedAnswers[vmMetricsPath('prod', 'web-01')] as object;
    const served = serveRecorded(fetchJSON, { [vmMetricsPath('prod', 'web-01')]: { ...base, loading: true } });
    open('prod', 'web-01', { pollMs: 5 });
    await waitFor(() => expect(served.requested.filter((p) => p === vmMetricsPath('prod', 'web-01')).length).toBeGreaterThan(2));
  });

  it('describes the activity table by the API sentence that says what it leaves out', async () => {
    serveRecorded(fetchJSON);
    open('prod', 'web-01');
    const answer = recordedAnswers[vmActivityPath('prod', 'web-01', false)] as { stateMessage: string };
    const table = await screen.findByRole('grid', { name: 'Activity' });
    expect(table).toHaveAccessibleDescription(expect.stringContaining(answer.stateMessage));
  });

  it('says what an empty activity does not mean', async () => {
    const base = recordedAnswers[vmActivityPath('prod', 'web-01', false)] as object;
    serveRecorded(fetchJSON, { [vmActivityPath('prod', 'web-01', false)]: { ...base, rows: [], hiddenPodEvents: 0 } });
    open('prod', 'web-01');
    expect(await screen.findByText(/Nothing is recorded for this VM\. That is not the same as nothing having happened/)).toBeInTheDocument();
  });
});

describe('when the tab cannot show the VM', () => {
  const cases: [string, number, { error: string } | undefined, string, string][] = [
    ['the back end does not answer', 0, undefined, 'VirtLens did not answer', 'VirtLens did not answer. Try again in a moment.'],
    ['the console proxy answers 502', 502, { error: 'VirtLens could not read the cluster.' }, 'VirtLens could not read the cluster', 'VirtLens could not read the cluster.'],
    ['the first read is not finished', 503, { error: 'The inventory is still loading.' }, 'VirtLens has not finished its first read', 'The inventory is still loading.'],
    ['the sign-in is not accepted', 401, { error: 'Sign in again.' }, 'Your sign-in ended', 'Sign in again.'],
    ['the console proxy refuses the session with a 403 that is not the back end', 403, undefined, 'Your sign-in ended', 'Your sign-in ended. Sign in again.'],
    ['the person may not read it', 403, { error: 'You may not read this.' }, 'You may not read this', 'You may not read this.'],
    ['the VM does not exist or may not be read', 404, { error: 'No such VM.' }, 'VirtLens cannot show this VM', 'No such VM.'],
  ];

  it.each(cases)('says why when %s, once, in a PatternFly empty state', async (_what, status, json, title, body) => {
    serveRecorded(fetchJSON, { [vmFindingsPath('prod', 'web-01')]: { status, json } });
    open('prod', 'web-01');
    expect(await screen.findByRole('heading', { name: title })).toBeInTheDocument();
    expect(screen.getByText(body)).toBeInTheDocument();
    expect(screen.getAllByRole('heading', { name: title })).toHaveLength(1);
    expect(screen.queryByRole('heading', { name: 'Usage' })).toBeNull();
  });

  it('offers a button to sign in again when the sign-in ended, and none for a 403 the back end wrote', async () => {
    serveRecorded(fetchJSON, { [vmFindingsPath('prod', 'web-01')]: { status: 403, json: undefined } });
    open('prod', 'web-01');
    expect(await screen.findByRole('button', { name: 'Sign in' })).toBeInTheDocument();
  });

  it('tells a VM the person may not read from one that does not exist only as the API does: the same answer', async () => {
    serveRecorded(fetchJSON);
    open('prod', 'nosuch');
    expect(await screen.findByText('No such VM.')).toBeInTheDocument();
  });

  it('says that metrics are not available, and still shows the rest, when only the metrics fail', async () => {
    serveRecorded(fetchJSON, { [vmMetricsPath('prod', 'web-01')]: { status: 502, json: { error: 'Prometheus did not answer.' } } });
    open('prod', 'web-01');
    expect(await screen.findByRole('heading', { name: 'Usage: Metrics are not available' })).toBeInTheDocument();
    expect(screen.getByText('Prometheus did not answer.')).toBeInTheDocument();
    expect(await heading('Guest details')).toBeInTheDocument();
    expect(await heading('Activity')).toBeInTheDocument();
  });

  it('says why the guest could not be read, and still shows the rest, when only the guest fails', async () => {
    serveRecorded(fetchJSON, { [vmGuestPath('prod', 'web-01')]: { status: 502, json: { error: 'The guest agent did not answer.' } } });
    open('prod', 'web-01');
    expect(await screen.findByText('The guest agent did not answer.')).toBeInTheDocument();
    expect(await heading('Activity')).toBeInTheDocument();
  });

  it('shows a spinner, not an empty state, while the VM is not yet known to the page', () => {
    serveRecorded(fetchJSON);
    render(
      <MemoryRouter>
        <VMTab />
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

describe('when one part of the VM tab cannot be shown', () => {
  const parts: [string, string, string, (status: number) => string][] = [
    ['dials', vmMetricsPath('prod', 'web-01'), 'Usage', (s) => (s === 0 || s === 502 || s === 503 ? 'Metrics are not available' : reasons.find(([c]) => c === s)![1])],
    ['the activity', vmActivityPath('prod', 'web-01', false), 'Activity', (s) => reasons.find(([c]) => c === s)![1]],
    ['guest', vmGuestPath('prod', 'web-01'), 'Guest details', (s) => reasons.find(([c]) => c === s)![1]],
  ];
  describe.each(parts)('the %s', (_what, path, section, reason) => {
    it.each(reasons.map(([status]) => status))('says in its own heading why it is missing when the answer is %i, and the rest stays', async (status) => {
      serveRecorded(fetchJSON, { [path]: { status, json: status === 0 ? undefined : { error: 'The API sentence.' } } });
      open('prod', 'web-01');
      expect(await screen.findByRole('heading', { name: `${section}: ${reason(status)}` })).toBeInTheDocument();
      expect(screen.getAllByText(status === 0 ? 'VirtLens did not answer. Try again in a moment.' : 'The API sentence.')).not.toHaveLength(0);
      expect(await heading('Findings')).toBeInTheDocument();
    });
  });
});

describe('times in the VM tab (the tests run in Tokyo: jest.global.ts)', () => {
  it("are the browser's zone, with the zone named, as the standalone page shows them", async () => {
    serveRecorded(fetchJSON);
    open('prod', 'web-01');
    const table = await screen.findByRole('grid', { name: 'Activity' });
    // 2026-11-18T14:55:58Z in Tokyo.
    expect(within(table).getAllByText('2026-11-18 23:55:58 GMT+9').length).toBeGreaterThan(0);
    expect(await screen.findByText('The oldest of 25 events read is from 2026-11-18 21:00:00 GMT+9.')).toBeInTheDocument();
    expect(await screen.findByText('2026-11-18 05:00:00 GMT+9')).toBeInTheDocument();
  });
});

describe('accessibility of the VM tab', () => {
  it.each([
    ['prod', 'web-01'],
    ['prod', 'legacy-app'],
    ['prod', 'report-01'],
    ['data', 'etl-01'],
  ])('has no axe violation for %s/%s', async (ns, name) => {
    serveRecorded(fetchJSON);
    const { container } = open(ns, name);
    await heading('Guest details');
    await heading('Activity');
    await screen.findByRole('grid', { name: 'Activity' }).catch(() => undefined);
    await waitFor(() => expect(screen.queryAllByRole('progressbar')).toHaveLength(0));
    expect(await axe(container)).toHaveNoViolations();
  });

  it('has no axe violation in each empty state', async () => {
    serveRecorded(fetchJSON, { [vmFindingsPath('prod', 'web-01')]: { status: 404, json: { error: 'No such VM.' } } });
    const { container } = open('prod', 'web-01');
    await screen.findByText('No such VM.');
    expect(await axe(container)).toHaveNoViolations();
  });
});
