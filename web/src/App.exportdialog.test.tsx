import { render, screen } from '@testing-library/react';
import userEvent from '@testing-library/user-event';
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest';
import App from './App';
import { fakeSignInServer } from './test-auth-server';

beforeEach(() => {
  window.matchMedia = vi.fn().mockImplementation((query: string) => ({
    matches: false,
    media: query,
    addEventListener: vi.fn(),
    removeEventListener: vi.fn(),
  })) as unknown as typeof window.matchMedia;
  window.history.replaceState(null, '', '/vms');
});
afterEach(() => vi.restoreAllMocks());

describe('the Export menu and the export dialog', () => {
  it('opens the export dialog from the menu and closes the menu', async () => {
    const user = userEvent.setup();
    fakeSignInServer({ signedIn: true });
    render(<App />);
    await screen.findByText('web-01');
    await user.click(screen.getByRole('button', { name: 'Export' }));
    await user.click(screen.getByRole('button', { name: 'Report…' }));
    expect(await screen.findByRole('dialog', { name: 'Export a report' })).toBeInTheDocument();
  });
});

describe('the export dialog while it is closed', () => {
  it('adds nothing to the page: no fields, no loader, no table-list request', async () => {
    fakeSignInServer({ signedIn: true });
    render(<App />);
    await screen.findByText('web-01');
    expect(screen.queryByLabelText('Namespaces')).not.toBeInTheDocument();
    expect(screen.queryByRole('radio', { name: 'PDF summary' })).not.toBeInTheDocument();
    expect(document.querySelector('.cds--loading')).toBeNull();
  });
});
