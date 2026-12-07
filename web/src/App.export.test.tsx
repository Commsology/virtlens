import { render, screen, waitFor } from '@testing-library/react';
import userEvent from '@testing-library/user-event';
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest';
import App from './App';
import { fakeSignInServer } from './test-auth-server';

const XLSX = 'application/vnd.openxmlformats-officedocument.spreadsheetml.sheet';
let saved: string[];
let blobs: Blob[];
let release: () => void;
let workbookCalls: string[];

/** Puts a workbook route in front of the sign-in fake; the answer waits until release() is called. */
function serveWorkbook(answer: () => Response) {
  const inner = globalThis.fetch;
  vi.stubGlobal(
    'fetch',
    vi.fn(async (input: Request | string, init?: RequestInit) => {
      const url = new URL(typeof input === 'string' ? input : input.url, 'http://localhost');
      if (url.pathname === '/api/v1/export.xlsx') {
        workbookCalls.push(url.search);
        await new Promise<void>((resolve) => (release = resolve));
        return answer();
      }
      return inner(input, init);
    }),
  );
}

const sheet = () =>
  new Response('PK', {
    headers: { 'Content-Type': XLSX, 'Content-Disposition': 'attachment; filename="virtlens-lab-cluster-20261120-1405.xlsx"' },
  });

beforeEach(() => {
  window.matchMedia = vi.fn().mockImplementation((query: string) => ({
    matches: false,
    media: query,
    addEventListener: vi.fn(),
    removeEventListener: vi.fn(),
  })) as unknown as typeof window.matchMedia;
  window.history.replaceState(null, '', '/vms');
  saved = [];
  blobs = [];
  workbookCalls = [];
  vi.stubGlobal(
    'URL',
    Object.assign(URL, {
      createObjectURL: vi.fn((b: Blob) => {
        blobs.push(b);
        return 'blob:x';
      }),
      revokeObjectURL: vi.fn(),
    }),
  );
  vi.spyOn(HTMLAnchorElement.prototype, 'click').mockImplementation(function (this: HTMLAnchorElement) {
    saved.push(this.download);
  });
});
afterEach(() => vi.restoreAllMocks());

async function openMenu(user: ReturnType<typeof userEvent.setup>) {
  await screen.findByText('web-01');
  await user.click(screen.getByRole('button', { name: 'Export' }));
}

describe('the Export menu in the header', () => {
  it('offers the whole workbook and this table as CSV', async () => {
    const user = userEvent.setup();
    fakeSignInServer({ signedIn: true });
    render(<App />);
    await openMenu(user);
    expect(screen.getByRole('button', { name: 'Workbook (all tables)' })).toBeEnabled();
    expect(screen.getByRole('button', { name: 'This table as CSV' })).toBeEnabled();
  });

  it('saves the workbook under the name the server gave it, and is busy while it is built', async () => {
    const user = userEvent.setup();
    fakeSignInServer({ signedIn: true });
    serveWorkbook(sheet);
    render(<App />);
    await openMenu(user);
    await user.click(screen.getByRole('button', { name: 'Workbook (all tables)' }));
    await waitFor(() => expect(screen.getByRole('button', { name: /Workbook \(all tables\)/ })).toHaveAttribute('aria-busy', 'true'));
    expect(screen.getByRole('button', { name: /Workbook \(all tables\)/ })).toBeDisabled();
    expect(workbookCalls).toEqual(['?layout=native']);
    expect(screen.getByText('Building workbook…')).toBeVisible();
    release();
    await waitFor(() => expect(saved).toEqual(['virtlens-lab-cluster-20261120-1405.xlsx']));
    expect(screen.queryByText('Building workbook…')).not.toBeInTheDocument();
    expect(screen.getByRole('button', { name: 'Workbook (all tables)' })).not.toHaveAttribute('aria-busy', 'true');
  });

  it('offers the workbook in the RVTools layout and asks the server for that layout', async () => {
    const user = userEvent.setup();
    fakeSignInServer({ signedIn: true });
    serveWorkbook(sheet);
    render(<App />);
    await openMenu(user);
    await user.click(screen.getByRole('button', { name: 'Workbook (RVTools layout)' }));
    await waitFor(() => expect(workbookCalls).toEqual(['?layout=rvtools']));
    expect(screen.getByRole('button', { name: /Workbook \(RVTools layout\)/ })).toHaveAttribute('aria-busy', 'true');
    release();
    await waitFor(() => expect(saved).toEqual(['virtlens-lab-cluster-20261120-1405.xlsx']));
  });

  it('an ended session goes to the login page and saves nothing', async () => {
    const user = userEvent.setup();
    fakeSignInServer({ signedIn: true });
    serveWorkbook(() => new Response(JSON.stringify({ error: 'Your session has ended. Sign in again.' }), { status: 401, headers: { 'Content-Type': 'application/json' } }));
    render(<App />);
    await openMenu(user);
    await user.click(screen.getByRole('button', { name: 'Workbook (all tables)' }));
    await waitFor(() => expect(workbookCalls).toHaveLength(1));
    release();
    expect(await screen.findByRole('heading', { name: 'Sign in to VirtLens' })).toBeInTheDocument();
    expect(blobs).toHaveLength(0);
    expect(saved).toEqual([]);
  });

  it('shows the server error and saves nothing when the answer is not a workbook', async () => {
    const user = userEvent.setup();
    fakeSignInServer({ signedIn: true });
    serveWorkbook(() => new Response('<html>login</html>', { headers: { 'Content-Type': 'text/html' } }));
    render(<App />);
    await openMenu(user);
    await user.click(screen.getByRole('button', { name: 'Workbook (all tables)' }));
    await waitFor(() => expect(workbookCalls).toHaveLength(1));
    release();
    expect(await screen.findByText(/did not send a workbook/)).toBeInTheDocument();
    expect(saved).toEqual([]);
  });

  it('saves this table as CSV with the search and filters in the URL', async () => {
    const user = userEvent.setup();
    window.history.replaceState(null, '', '/vms?q=web');
    fakeSignInServer({ signedIn: true });
    const inner = globalThis.fetch;
    const csvCalls: string[] = [];
    vi.stubGlobal(
      'fetch',
      vi.fn(async (input: Request | string, init?: RequestInit) => {
        const url = new URL(typeof input === 'string' ? input : input.url, 'http://localhost');
        if (url.pathname === '/api/v1/tables/vms.csv') csvCalls.push(url.search);
        return inner(input, init);
      }),
    );
    render(<App />);
    await screen.findByText('web-01');
    await user.click(screen.getByRole('button', { name: 'Export' }));
    await user.click(screen.getByRole('button', { name: 'This table as CSV' }));
    await waitFor(() => expect(saved).toEqual(['vms.csv']));
    expect(csvCalls[0]).toContain('q=web');
    expect(csvCalls[0]).not.toContain('page=');
  });
});
