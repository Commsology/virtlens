import { render, screen, waitFor, within } from '@testing-library/react';
import userEvent from '@testing-library/user-event';
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest';
import type { SearchResult } from '../api/search';
import SearchOverlay from './SearchOverlay';

const result: SearchResult = {
  total: 3,
  truncated: false,
  groups: [
    {
      table: 'vms',
      title: 'Virtual machines',
      total: 2,
      hits: [
        { column: 'name', label: 'VM', value: 'etl-01', rows: 1, href: '/vms?filter=name:eq:etl-01&filter=namespace:eq:data', vm: 'data/etl-01' },
        { column: 'ips', label: 'All IPs', value: '10.205.4.31', rows: 3, href: '/vms?filter=ips:contains:10.205.4.31' },
      ],
    },
    { table: 'nics', title: 'Network interfaces', total: 1, hits: [{ column: 'ipv4', label: 'IPv4', value: '10.205.4.31', rows: 1, href: '/nics?filter=ipv4:eq:10.205.4.31' }] },
  ],
};

let body: SearchResult | { error: string };
let status = 200;
let urls: string[];

beforeEach(() => {
  body = result;
  status = 200;
  urls = [];
  window.history.replaceState(null, '', '/');
  vi.stubGlobal(
    'fetch',
    vi.fn(async (input: Request | string) => {
      urls.push(typeof input === 'string' ? input : input.url);
      return new Response(JSON.stringify(body), { status, headers: { 'Content-Type': 'application/json' } });
    }),
  );
});
afterEach(() => vi.unstubAllGlobals());

const field = () => screen.getByRole('combobox', { name: 'Search' });

describe('the search overlay', () => {
  it('is a dialog with the search field focused, and says how short a query may be', async () => {
    render(<SearchOverlay open initialQuery="" onClose={() => {}} />);
    expect(screen.getByRole('dialog')).toBeInTheDocument();
    await waitFor(() => expect(field()).toHaveFocus());
    expect(screen.getByText(/at least 2 characters/i)).toBeInTheDocument();
    expect(urls).toEqual([]);
  });

  it('does not ask the server for a single character', async () => {
    const user = userEvent.setup();
    render(<SearchOverlay open initialQuery="" onClose={() => {}} />);
    await user.type(field(), 'e');
    await new Promise((r) => setTimeout(r, 400));
    expect(urls).toEqual([]);
  });

  it('groups hits by table with a link to each, and announces the counts', async () => {
    const user = userEvent.setup();
    render(<SearchOverlay open initialQuery="" onClose={() => {}} />);
    await user.type(field(), '10.205');
    const vms = await screen.findByRole('group', { name: 'Virtual machines' });
    expect(within(vms).getByRole('option', { name: /etl-01/ })).toHaveAttribute('href', '/vms?filter=name:eq:etl-01&filter=namespace:eq:data');
    expect(within(vms).getByRole('option', { name: /10\.205\.4\.31/ })).toHaveTextContent('3 rows');
    expect(within(screen.getByRole('group', { name: 'Network interfaces' })).getByRole('option')).toHaveAttribute('href', '/nics?filter=ipv4:eq:10.205.4.31');
    expect(urls).toEqual(['/api/v1/search?q=10.205']);
    expect(screen.getByRole('status')).toHaveTextContent('3 results in 2 tables');
  });

  it('starts from the text it is opened with', async () => {
    render(<SearchOverlay open initialQuery="etl" onClose={() => {}} />);
    expect(field()).toHaveValue('etl');
    expect(await screen.findByRole('group', { name: 'Virtual machines' })).toBeInTheDocument();
    expect(urls).toEqual(['/api/v1/search?q=etl']);
  });

  it('moves through the results with the arrow keys and opens the chosen one with Enter', async () => {
    const user = userEvent.setup();
    const onClose = vi.fn();
    render(<SearchOverlay open initialQuery="etl" onClose={onClose} />);
    await screen.findByRole('group', { name: 'Virtual machines' });
    const options = screen.getAllByRole('option');
    expect(field()).not.toHaveAttribute('aria-activedescendant');
    await user.keyboard('{ArrowDown}');
    expect(field()).toHaveAttribute('aria-activedescendant', options[0].id);
    expect(options[0]).toHaveAttribute('aria-selected', 'true');
    await user.keyboard('{ArrowDown}{ArrowDown}');
    expect(field()).toHaveAttribute('aria-activedescendant', options[2].id);
    await user.keyboard('{ArrowDown}');
    expect(field()).toHaveAttribute('aria-activedescendant', options[0].id);
    await user.keyboard('{ArrowUp}');
    expect(field()).toHaveAttribute('aria-activedescendant', options[2].id);
    await user.keyboard('{Enter}');
    expect(window.location.pathname + window.location.search).toBe('/nics?filter=ipv4:eq:10.205.4.31');
    expect(onClose).toHaveBeenCalled();
  });

  it('opens a result when it is clicked', async () => {
    const user = userEvent.setup();
    const onClose = vi.fn();
    render(<SearchOverlay open initialQuery="etl" onClose={onClose} />);
    await user.click(await screen.findByRole('option', { name: /etl-01/ }));
    expect(window.location.pathname).toBe('/vms');
    expect(onClose).toHaveBeenCalled();
  });

  it('closes on Escape', async () => {
    const user = userEvent.setup();
    const onClose = vi.fn();
    render(<SearchOverlay open initialQuery="" onClose={onClose} />);
    await user.keyboard('{Escape}');
    expect(onClose).toHaveBeenCalled();
  });

  it('says plainly when nothing matches', async () => {
    body = { total: 0, truncated: false, groups: [] };
    render(<SearchOverlay open initialQuery="zzzz" onClose={() => {}} />);
    expect(await screen.findByText(/No results for/)).toBeInTheDocument();
    expect(screen.getByRole('status')).toHaveTextContent('No results');
  });

  it('says that more matched than are shown', async () => {
    body = { ...result, total: 87, truncated: true };
    render(<SearchOverlay open initialQuery="etl" onClose={() => {}} />);
    expect(await screen.findByText(/Showing the best 3 of 87/)).toBeInTheDocument();
  });

  it('shows the reason when the server refuses, as an alert, and no stale results', async () => {
    body = { error: 'Too many searches. Wait a minute and try again.' };
    status = 429;
    render(<SearchOverlay open initialQuery="etl" onClose={() => {}} />);
    expect(await screen.findByRole('alert')).toHaveTextContent('Too many searches');
    expect(screen.queryByRole('option')).toBeNull();
  });

  it('sends one request for a word typed quickly, not one for every key', async () => {
    const user = userEvent.setup();
    render(<SearchOverlay open initialQuery="" onClose={() => {}} />);
    await user.type(field(), 'etl-01');
    await screen.findByRole('group', { name: 'Virtual machines' });
    expect(urls).toEqual(['/api/v1/search?q=etl-01']);
  });

  it('keeps the options out of the tab order: the field is the one tab stop and the arrow keys choose', async () => {
    render(<SearchOverlay open initialQuery="etl" onClose={() => {}} />);
    await screen.findByRole('group', { name: 'Virtual machines' });
    for (const o of screen.getAllByRole('option')) expect(o).toHaveAttribute('tabindex', '-1');
  });

  it('describes the list as a listbox the field controls, with exactly the active option selected', async () => {
    const user = userEvent.setup();
    render(<SearchOverlay open initialQuery="etl" onClose={() => {}} />);
    await screen.findByRole('group', { name: 'Virtual machines' });
    const listbox = screen.getByRole('listbox', { name: 'Search results' });
    expect(field()).toHaveAttribute('aria-expanded', 'true');
    expect(field()).toHaveAttribute('aria-controls', listbox.id);
    expect(field()).toHaveAttribute('aria-autocomplete', 'list');
    expect(field()).toHaveAttribute('aria-haspopup', 'listbox');
    const options = within(listbox).getAllByRole('option');
    expect(options.every((o) => o.getAttribute('aria-selected') === 'false')).toBe(true);
    await user.keyboard('{ArrowDown}{ArrowDown}');
    const active = document.getElementById(field().getAttribute('aria-activedescendant') ?? '');
    expect(active).toBe(options[1]);
    expect(options.map((o) => o.getAttribute('aria-selected'))).toEqual(['false', 'true', 'false']);
    expect(options.every((o) => listbox.contains(o))).toBe(true);
  });

  it('hides the old results and refuses Enter from the moment the text changes until the new answer arrives', async () => {
    const user = userEvent.setup();
    render(<SearchOverlay open initialQuery="etl" onClose={() => {}} />);
    await screen.findByRole('group', { name: 'Virtual machines' });
    let release: (r: Response) => void = () => {};
    vi.mocked(fetch).mockImplementationOnce(() => new Promise<Response>((resolve) => (release = resolve)));
    await user.type(field(), '-');
    expect(screen.queryByRole('option')).toBeNull();
    expect(field()).toHaveAttribute('aria-expanded', 'false');
    await user.keyboard('{ArrowDown}{Enter}');
    expect(window.location.pathname).toBe('/');
    await screen.findByText('Searching…');
    await user.keyboard('{Enter}');
    expect(window.location.pathname).toBe('/');
    await waitFor(() => expect(fetch).toHaveBeenCalledTimes(2));
    release(new Response(JSON.stringify(body), { status: 200, headers: { 'Content-Type': 'application/json' } }));
    expect(await screen.findByRole('group', { name: 'Virtual machines' })).toBeInTheDocument();
  });

  it('never lets an answer to an older text replace the answer to a newer one', async () => {
    const user = userEvent.setup();
    const pending: { url: string; release: (r: Response) => void }[] = [];
    vi.mocked(fetch).mockImplementation(
      (input) => new Promise<Response>((resolve) => pending.push({ url: typeof input === 'string' ? input : (input as Request).url, release: resolve })),
    );
    const reply = (hit: string) =>
      new Response(JSON.stringify({ total: 1, truncated: false, groups: [{ table: 'vms', title: 'Virtual machines', total: 1, hits: [{ column: 'name', label: 'VM', value: hit, rows: 1, href: `/vms?q=${hit}` }] }] }), {
        status: 200,
        headers: { 'Content-Type': 'application/json' },
      });
    render(<SearchOverlay open initialQuery="" onClose={() => {}} />);
    await user.type(field(), 'ab');
    await waitFor(() => expect(pending).toHaveLength(1));
    await user.type(field(), 'c');
    await waitFor(() => expect(pending).toHaveLength(2));
    pending[1].release(reply('abc-new'));
    expect(await screen.findByRole('option', { name: /abc-new/ })).toBeInTheDocument();
    pending[0].release(reply('ab-old'));
    await new Promise((r) => setTimeout(r, 50));
    expect(screen.queryByRole('option', { name: /ab-old/ })).toBeNull();
    expect(screen.getByRole('option', { name: /abc-new/ })).toBeInTheDocument();
  });

  it('renders nothing while closed', () => {
    render(<SearchOverlay open={false} initialQuery="" onClose={() => {}} />);
    expect(screen.queryByRole('dialog')).toBeNull();
  });
});
