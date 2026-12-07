import { render, screen } from '@testing-library/react';
import userEvent from '@testing-library/user-event';
import { describe, expect, it } from 'vitest';
import type { Help } from '../api/help';
import HelpLink from './HelpLink';

const contents = { path: '/docs/', title: 'Manual contents' };
const help: Help = {
  contents,
  tables: {},
  reports: {},
  pages: { vms: { path: '/docs/table-vms', title: 'Virtual machines' }, fleet: contents },
  pluginPages: {},
};

describe('the Help link', () => {
  it('opens the manual page of the page in a new tab, and its name says what it opens', () => {
    render(<HelpLink state={{ status: 'ready', help }} page="vms" />);
    const link = screen.getByRole('link', { name: 'Help: Virtual machines, in the manual (opens in a new tab)' });
    expect(link).toHaveAttribute('href', '/docs/table-vms');
    expect(link).toHaveAttribute('target', '_blank');
    expect(link).toHaveAttribute('rel', 'noopener noreferrer');
    expect(link).toHaveTextContent('Help');
  });

  it('goes to the contents, and says so, for a page the manual does not explain', () => {
    render(<HelpLink state={{ status: 'ready', help }} page="fleet" />);
    const link = screen.getByRole('link', { name: 'Help: the manual contents (opens in a new tab)' });
    expect(link).toHaveAttribute('href', '/docs/');
  });

  it('goes to the contents for a page the map does not know, rather than to a made-up address', () => {
    render(<HelpLink state={{ status: 'ready', help }} page="no-such-page" />);
    expect(screen.getByRole('link', { name: /manual contents/ })).toHaveAttribute('href', '/docs/');
  });

  it('goes to the contents when the map could not be read, and shows nothing while it loads', () => {
    const { rerender } = render(<HelpLink state={{ status: 'loading' }} page="vms" />);
    expect(screen.queryByRole('link')).not.toBeInTheDocument();
    rerender(<HelpLink state={{ status: 'failed' }} page="vms" />);
    expect(screen.getByRole('link', { name: /manual contents/ })).toHaveAttribute('href', '/docs/');
  });

  it('is reached by the keyboard in one Tab and shows the focus', async () => {
    render(<HelpLink state={{ status: 'ready', help }} page="vms" />);
    await userEvent.tab();
    expect(screen.getByRole('link', { name: /Help/ })).toHaveFocus();
  });
});
