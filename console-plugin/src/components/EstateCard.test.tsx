import { act, render, screen, waitFor, within } from '@testing-library/react';
import { axe } from 'jest-axe';
import { MemoryRouter } from 'react-router-dom';
import { consoleFetchJSON } from '@openshift-console/dynamic-plugin-sdk';
import EstateCard from './EstateCard';
import { bareText } from '../test-layout';
import recorded from '../testdata/dashboard-demo.json';

const fetchJSON = jest.mocked(consoleFetchJSON);

const card = (id: string, label: string, value: number | null, more: Record<string, unknown> = {}) => ({ id, label, value, ...more });

// GET /api/v1/dashboard as `virtlens serve` gives it for the fixture bundle (its cards).
const dashboard = recorded as { cards: { id: string; label: string; value: number | null; total?: number; note?: string; href?: string }[] };
const recordedCard = (id: string) => dashboard.cards.find((c) => c.id === id)!;

function serve(reply: unknown) {
  fetchJSON.mockReset();
  fetchJSON.mockImplementation((url: string) => {
    if (!url.endsWith('/api/v1/dashboard')) return Promise.reject({ response: { status: 404 } });
    const fail = (reply as { fail?: { status: number; sentence?: string } }).fail;
    if (fail) return Promise.reject({ response: { status: fail.status }, ...(fail.sentence ? { json: { error: fail.sentence } } : {}) });
    return Promise.resolve(reply);
  });
}

const show = () =>
  render(
    <MemoryRouter>
      <EstateCard />
    </MemoryRouter>,
  );

const tile = (name: string) => within(screen.getByRole('group', { name: 'Estate figures' })).getByRole('group', { name });

describe('the estate card', () => {
  it('shows VMs, nodes ready and old snapshots as tiles, each the API figure and a link to the rows it counts', async () => {
    serve(dashboard);
    show();
    expect(await screen.findByRole('heading', { name: 'Estate' })).toBeInTheDocument();
    await screen.findByRole('group', { name: 'Estate figures' });
    const vms = recordedCard('totalVMs');
    const nodes = recordedCard('nodesReady');
    const old = recordedCard('oldSnapshots');
    expect(within(tile('VMs')).getByText(String(vms.value))).toBeInTheDocument();
    expect(within(tile('VMs')).getByRole('link', { name: /VMs/ })).toHaveAttribute('href', `/virtlens${vms.href}`);
    expect(within(tile('Nodes ready')).getByText(`${nodes.value} of ${nodes.total}`)).toBeInTheDocument();
    expect(within(tile('Nodes ready')).getByRole('link', { name: /Nodes ready/ })).toHaveAttribute('href', `/virtlens${nodes.href}`);
    expect(within(tile('Old snapshots')).getByText(String(old.value))).toBeInTheDocument();
    expect(within(tile('Old snapshots')).getByText(old.note!)).toBeInTheDocument();
    expect(screen.queryByText('Running')).toBeNull();
  });

  it('shows a figure that could not be read as a dash with the reason, never 0', async () => {
    serve({ ...dashboard, cards: [recordedCard('totalVMs'), card('nodesReady', 'Nodes ready', null, { reason: 'You may not list nodes.' })] });
    const { container } = show();
    await screen.findByRole('group', { name: 'Estate figures' });
    expect(within(tile('Nodes ready')).getByText('Not known')).toBeInTheDocument();
    expect(within(tile('Nodes ready')).getByText('You may not list nodes.')).toBeInTheDocument();
    expect(within(tile('Nodes ready')).queryByText('0')).toBeNull();
    // A card the answer does not have is not known either: it is not left out silently.
    expect(within(tile('Old snapshots')).getByText('Not known')).toBeInTheDocument();
    expect(await axe(container)).toHaveNoViolations();
  });

  it('says the estate is not known, with the reason and no figure, when the back end could not compute it', async () => {
    serve({ fail: { status: 503, sentence: 'The inventory is not loaded yet.' } });
    const { container } = show();
    expect(await screen.findByText('The estate is not known')).toBeInTheDocument();
    expect(screen.getByText('The inventory is not loaded yet.')).toBeInTheDocument();
    expect(container.textContent).not.toMatch(/\d/);
  });

  it('shows nothing at all for a user the API refuses', async () => {
    for (const status of [401, 403, 404]) {
      serve({ fail: { status } });
      const { container, unmount } = show();
      await waitFor(() => expect(fetchJSON).toHaveBeenCalled());
      await act(async () => undefined);
      expect(container).toBeEmptyDOMElement();
      unmount();
    }
  });

  it('holds every piece of text in a PatternFly component and has no accessibility violations', async () => {
    serve(dashboard);
    const { container } = show();
    await screen.findByRole('group', { name: 'Estate figures' });
    expect(bareText(container)).toEqual([]);
    expect(await axe(container)).toHaveNoViolations();
  });
});
