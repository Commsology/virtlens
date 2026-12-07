import { render, screen } from '@testing-library/react';
import { beforeEach, describe, expect, it } from 'vitest';
import { fakeInventoryServer } from '../test-inventory-server';
import InventoryTable from './InventoryTable';

beforeEach(() => {
  window.localStorage.clear();
  window.history.replaceState(null, '', '/vms');
});

// A table that reads several kinds shows the rows of the ones it could read and
// says, in the state's message, which it could not.
describe('a table with a note', () => {
  it('shows the note above the rows it does show', async () => {
    fakeInventoryServer({ tableState: { state: 'ok', message: 'userdefinednetworks.k8s.ovn.org is not installed on this cluster, so none are listed.' } });
    render(<InventoryTable tableId="vms" />);
    expect(await screen.findByText('web-01')).toBeInTheDocument();
    expect(screen.getByText(/userdefinednetworks\.k8s\.ovn\.org is not installed on this cluster, so none are listed\./)).toBeInTheDocument();
  });

  it('shows no note when the table has none', async () => {
    fakeInventoryServer();
    render(<InventoryTable tableId="vms" />);
    await screen.findByText('web-01');
    expect(screen.queryByText('Some of this table is not shown')).not.toBeInTheDocument();
  });
});
