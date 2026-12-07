import { render, screen } from '@testing-library/react';
import userEvent from '@testing-library/user-event';
import { describe, expect, it } from 'vitest';
import PageNotice, { tidy } from './PageNotice';

describe('a page notice', () => {
  it('shows one short sentence and keeps the detail behind a Show details button', async () => {
    const user = userEvent.setup();
    render(<PageNotice title="Some checks could not tell" details={['CT001 could not read the certificates.', 'PL003 could not read the alerts.']} />);
    const button = screen.getByRole('button', { name: 'Show details' });
    expect(screen.queryByText('PL003 could not read the alerts.')).not.toBeVisible();
    await user.click(button);
    expect(screen.getByRole('button', { name: 'Hide details' })).toBeInTheDocument();
    expect(screen.getByText('PL003 could not read the alerts.')).toBeVisible();
    await user.click(screen.getByRole('button', { name: 'Hide details' }));
    expect(screen.getByText('PL003 could not read the alerts.')).not.toBeVisible();
  });

  it('has no button when there is no detail', () => {
    render(<PageNotice title="Showing older data" summary="The last refresh failed." details={[]} />);
    expect(screen.getByText('The last refresh failed.')).toBeVisible();
    expect(screen.queryByRole('button', { name: /details/i })).not.toBeInTheDocument();
  });

  it('shows the same wording once', async () => {
    render(<PageNotice title="Incomplete" details={['OADP cannot be read.', 'OADP cannot be read.', 'Other.']} />);
    expect(screen.getAllByText('OADP cannot be read.')).toHaveLength(1);
  });
});

describe('tidy', () => {
  it('drops empty text, repeats, and a sentence that another one already holds whole', () => {
    expect(tidy(['', ' A b. ', 'A b.', 'x', 'A b. C d.'])).toEqual(['x', 'A b. C d.']);
  });
});
