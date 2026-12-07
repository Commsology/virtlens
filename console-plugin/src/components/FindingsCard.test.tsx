import { act, render, screen, waitFor, within } from '@testing-library/react';
import userEvent from '@testing-library/user-event';
import { axe } from 'jest-axe';
import { MemoryRouter } from 'react-router-dom';
import { consoleFetchJSON } from '@openshift-console/dynamic-plugin-sdk';
import FindingsCard from './FindingsCard';
import { POLL_MS, findingPath, findingTitle, urgentFindings } from '../findingsView';
import { finding, health, noFindings, recordedHealth } from '../testHealth';
import { bareText } from '../test-layout';

const fetchJSON = jest.mocked(consoleFetchJSON);

type Reply = unknown | { fail: { status: number; sentence?: string } } | Error;

function serve(healthReply: Reply, statusReply: Reply = { scope: { fullRead: true, namespaces: [] } }) {
  fetchJSON.mockReset();
  fetchJSON.mockImplementation((url: string) => {
    const reply = url.endsWith('/api/v1/health') ? healthReply : statusReply;
    if (reply instanceof Error) return Promise.reject(reply);
    const fail = (reply as { fail?: { status: number; sentence?: string } } | null)?.fail;
    if (fail) return Promise.reject({ response: { status: fail.status }, ...(fail.sentence ? { json: { error: fail.sentence } } : {}) });
    return Promise.resolve(reply);
  });
}

const healthCalls = () => fetchJSON.mock.calls.filter(([u]) => String(u).endsWith('/api/v1/health')).length;

function show() {
  return render(
    <MemoryRouter>
      <FindingsCard />
    </MemoryRouter>,
  );
}

describe('the findings card with the recorded demo answer', () => {
  beforeEach(() => serve(recordedHealth));

  const tile = (name: string) => within(screen.getByRole('group', { name: 'Findings by severity' })).getByRole('group', { name });

  it('has a title and one tile per severity whose number is the API count', async () => {
    show();
    expect(await screen.findByRole('heading', { name: 'VirtLens findings' })).toBeInTheDocument();
    expect(within(tile('Errors')).getByText('10')).toBeInTheDocument();
    expect(within(tile('Warnings')).getByText('50')).toBeInTheDocument();
    expect(within(tile('Info')).getByText('49')).toBeInTheDocument();
  });

  it('shows each tile with its severity icon and opens Health filtered by that severity', async () => {
    show();
    await screen.findByRole('heading', { name: 'VirtLens findings' });
    for (const [name, severity, status] of [
      ['Errors', 'error', 'danger'],
      ['Warnings', 'warning', 'warning'],
      ['Info', 'info', 'info'],
    ]) {
      expect(within(tile(name)).getByRole('link', { name: new RegExp(name) })).toHaveAttribute('href', `/virtlens-health?severity=${severity}`);
      expect(tile(name).querySelector(`.pf-v6-c-icon__content.pf-m-${status}`)).not.toBeNull();
    }
  });

  it('lists the five most urgent findings, each as its severity and a short title of check and object, in order', async () => {
    show();
    const list = await screen.findByRole('list', { name: 'Most urgent findings' });
    const items = within(list).getAllByRole('listitem');
    expect(items).toHaveLength(5);
    urgentFindings(recordedHealth).forEach((f, i) => {
      expect(items[i]).toHaveTextContent(f.severity === 'error' ? 'Error' : f.severity === 'warning' ? 'Warning' : 'Info');
      expect(items[i]).toHaveTextContent(f.check);
      // The sentence is in the tooltip, not in the line.
      expect(items[i]).not.toHaveTextContent(f.message.slice(0, 40));
    });
  });

  it('names a finding by its check and its object, with the namespace when it has one, and a set by its kind', () => {
    expect(findingTitle(finding({ check: 'NR001', namespace: null, object: 'ibm-worker-001', objectKind: 'Node' }))).toBe('NR001 ibm-worker-001');
    expect(findingTitle(finding({ check: 'ST001', namespace: 'kube-system', object: 'obj-1703' }))).toBe('ST001 kube-system/obj-1703');
    expect(findingTitle(finding({ check: 'NW001', namespace: null, object: null, objectKind: 'VirtualMachines' }))).toBe('NW001 VirtualMachines');
  });

  it('keeps each finding to one line, two at most when it has to wrap', async () => {
    show();
    const list = await screen.findByRole('list', { name: 'Most urgent findings' });
    for (const item of within(list).getAllByRole('listitem')) {
      const title = item.querySelector('[data-clamp]') as HTMLElement;
      expect(title).not.toBeNull();
      // The browser's line clamp is checked where lines can be counted, in the harness's layout check.
      expect(title.style.overflow).toBe('hidden');
      expect(title.textContent).toBe(findingTitle(urgentFindings(recordedHealth)[within(list).getAllByRole('listitem').indexOf(item)]));
    }
  });

  it('gives the whole sentence of a finding in a tooltip', async () => {
    show();
    const list = await screen.findByRole('list', { name: 'Most urgent findings' });
    const first = urgentFindings(recordedHealth)[1];
    await userEvent.hover(within(list).getAllByRole('listitem')[1].querySelector('[data-clamp]') as HTMLElement);
    expect(await screen.findByRole('tooltip')).toHaveTextContent(first.message);
  });

  it('links each finding that has a target to its row in the VirtLens page, and leaves one without a target as text', async () => {
    show();
    const list = await screen.findByRole('list', { name: 'Most urgent findings' });
    const items = within(list).getAllByRole('listitem');
    urgentFindings(recordedHealth).forEach((f, i) => {
      const link = within(items[i]).queryByRole('link');
      const path = findingPath(f);
      if (path === null) expect(link).toBeNull();
      else expect(link).toHaveAttribute('href', path);
    });
    expect(within(items[0]).queryByRole('link')).toBeNull();
    expect(within(items[1]).getByRole('link')).toBeInTheDocument();
  });

  it('says how many checks could not run, as a link to Health where they are listed', async () => {
    show();
    expect(await screen.findByRole('link', { name: `Checks that could not run: ${recordedHealth.notices.length}` })).toHaveAttribute('href', '/virtlens-health');
  });

  it('links to the VirtLens page', async () => {
    show();
    expect(await screen.findByRole('link', { name: 'Open VirtLens' })).toHaveAttribute('href', '/virtlens');
  });

  it('holds every piece of text in a PatternFly component', async () => {
    const { container } = show();
    await screen.findByRole('list', { name: 'Most urgent findings' });
    expect(bareText(container)).toEqual([]);
  });

  it('has no accessibility violations', async () => {
    const { container } = show();
    await screen.findByRole('list', { name: 'Most urgent findings' });
    expect(await axe(container)).toHaveNoViolations();
  });
});

describe('what a finding says is shown as text, never as markup', () => {
  it('shows a message with tags in it as the characters it is', async () => {
    serve(health({ findings: [finding({ message: '<img src=x onerror=alert(1)> and <b>bold</b>', link: null })] }));
    const { container } = show();
    const list = await screen.findByRole('list', { name: 'Most urgent findings' });
    await userEvent.hover(list.querySelector('[data-clamp]') as HTMLElement);
    expect(await screen.findByText(/<img src=x onerror=alert\(1\)> and <b>bold<\/b>/)).toBeInTheDocument();
    expect(container.querySelector('img, b')).toBeNull();
  });
});

describe('a link in the card', () => {
  it('opens the table the API names with the filters it gives', async () => {
    serve(health({ findings: [finding({ check: 'VM001', namespace: 'ns', object: 'x', link: { table: 'abc', filters: ['name:eq:x'] } })] }));
    show();
    expect(await screen.findByRole('link', { name: 'VM001 ns/x' })).toHaveAttribute('href', '/virtlens/abc?filter=name:eq:x');
  });
});

describe('when the card is shown and when it is not', () => {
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

  it('shows nothing for a limited user with no namespace to read', async () => {
    serve(noFindings(['x']), { scope: { fullRead: false, namespaces: [] } });
    const { container } = show();
    await waitFor(() => expect(fetchJSON).toHaveBeenCalledTimes(2));
    await act(async () => undefined);
    expect(container).toBeEmptyDOMElement();
  });

  it('shows a spinner while the first answer is awaited', () => {
    fetchJSON.mockReset();
    fetchJSON.mockImplementation(() => new Promise(() => undefined));
    show();
    expect(screen.getByRole('progressbar', { name: 'Loading' })).toBeInTheDocument();
  });

  it('says no findings, and that every check ran, only when no check was left out', async () => {
    serve(noFindings());
    show();
    expect(await screen.findByText('No findings. Every check ran.')).toBeInTheDocument();
    expect(screen.queryByText(/could not run/)).toBeNull();
  });

  it('does not say every check ran, and says how many did not, when there are no findings and some checks could not run', async () => {
    serve(noFindings(['a', 'b']), { scope: { fullRead: false, namespaces: ['x'] } });
    const { container } = show();
    expect(await screen.findByText('No findings among the checks that ran.')).toBeInTheDocument();
    expect(screen.getByRole('link', { name: 'Checks that could not run: 2' })).toBeInTheDocument();
    expect(container.textContent).not.toMatch(/every check ran|all clear|healthy/i);
    expect(await axe(container)).toHaveNoViolations();
  });

  it('says findings are not known, with the reason, and shows no count, when the back end could not compute them', async () => {
    serve({ fail: { status: 503, sentence: 'The inventory is not loaded yet.' } });
    const { container } = show();
    expect(await screen.findByText('Findings are not known')).toBeInTheDocument();
    expect(screen.getByText('The inventory is not loaded yet.')).toBeInTheDocument();
    expect(screen.queryByRole('group', { name: 'Findings by severity' })).toBeNull();
    expect(container.textContent).not.toMatch(/\d/);
    expect(container.textContent).not.toMatch(/no findings|all clear|healthy/i);
    expect(await axe(container)).toHaveNoViolations();
  });

  it('says VirtLens is not reachable, and not that all is well, when the back end does not answer', async () => {
    serve(new TypeError('Failed to fetch'));
    const { container } = show();
    expect(await screen.findByText('VirtLens is not reachable')).toBeInTheDocument();
    expect(container.textContent).not.toMatch(/\d|no findings|all clear|healthy/i);
    expect(await axe(container)).toHaveNoViolations();
  });
});

describe('when the card asks again', () => {
  beforeEach(() => {
    jest.useFakeTimers();
    serve(recordedHealth);
    Object.defineProperty(document, 'hidden', { configurable: true, value: false });
  });
  afterEach(() => {
    jest.useRealTimers();
    Reflect.deleteProperty(document, 'hidden');
  });

  const advance = (ms: number) => act(async () => void jest.advanceTimersByTime(ms));
  const setHidden = (hidden: boolean) =>
    act(async () => {
      Object.defineProperty(document, 'hidden', { configurable: true, value: hidden });
      document.dispatchEvent(new Event('visibilitychange'));
    });

  it('reads once when it appears and then once every minute while the tab is visible', async () => {
    show();
    await advance(0);
    expect(healthCalls()).toBe(1);
    await advance(POLL_MS - 1);
    expect(healthCalls()).toBe(1);
    await advance(1);
    expect(healthCalls()).toBe(2);
    await advance(POLL_MS);
    expect(healthCalls()).toBe(3);
    expect(POLL_MS).toBe(60_000);
  });

  it('does not ask while the tab is hidden, and asks as soon as it is visible again', async () => {
    show();
    await advance(0);
    await setHidden(true);
    await advance(POLL_MS * 5);
    expect(healthCalls()).toBe(1);
    await setHidden(false);
    expect(healthCalls()).toBe(2);
    await advance(POLL_MS);
    expect(healthCalls()).toBe(3);
  });

  it('does not ask again on becoming visible when it has not been waiting', async () => {
    show();
    await advance(0);
    await setHidden(true);
    await setHidden(false);
    expect(healthCalls()).toBe(1);
  });

  it('never has two reads in flight: a slow answer delays the next minute', async () => {
    let release: (v: unknown) => void = () => undefined;
    fetchJSON.mockReset();
    fetchJSON.mockImplementation(() => new Promise((r) => (release = r)));
    show();
    await advance(POLL_MS * 3);
    expect(healthCalls()).toBe(1);
    await act(async () => release(recordedHealth));
    await advance(POLL_MS);
    expect(healthCalls()).toBe(2);
  });

  it('stops asking when the card goes away', async () => {
    const { unmount } = show();
    await advance(0);
    unmount();
    await advance(POLL_MS * 3);
    expect(healthCalls()).toBe(1);
  });

  it('shows the newer answer, and a user who loses their rights loses the card', async () => {
    const { container } = show();
    await advance(0);
    expect(screen.getByRole('list', { name: 'Most urgent findings' })).toBeInTheDocument();
    serve({ fail: { status: 403 } });
    await advance(POLL_MS);
    expect(container).toBeEmptyDOMElement();
  });
});

describe('a card that goes away during a read', () => {
  beforeEach(() => jest.useFakeTimers());
  afterEach(() => jest.useRealTimers());

  it('sets no state and leaves no timer when the answer comes after it has gone', async () => {
    const errors = jest.spyOn(console, 'error').mockImplementation(() => undefined);
    let release: (v: unknown) => void = () => undefined;
    fetchJSON.mockReset();
    fetchJSON.mockImplementation(() => new Promise((r) => (release = r)));
    const { unmount } = show();
    await act(async () => void (await jest.advanceTimersByTimeAsync(0)));
    unmount();
    await act(async () => release(recordedHealth));
    await act(async () => void (await jest.advanceTimersByTimeAsync(0)));
    expect(errors).not.toHaveBeenCalled();
    expect(jest.getTimerCount()).toBe(0);
    errors.mockRestore();
  });
});
