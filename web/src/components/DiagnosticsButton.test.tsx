import { render, screen, waitFor } from '@testing-library/react';
import userEvent from '@testing-library/user-event';
import { beforeEach, describe, expect, it, vi } from 'vitest';
import DiagnosticsButton, { DiagnosticsNote, DIAGNOSTICS_WARNING } from './DiagnosticsButton';

const download = vi.fn();
vi.mock('../api/export', () => ({ downloadDiagnostics: (...a: unknown[]) => download(...a) }));

beforeEach(() => {
  download.mockReset();
});

describe('the diagnostics button', () => {
  it('asks for the bundle of the object it is for and shows it is busy until the bundle arrives', async () => {
    let finish: () => void = () => {};
    download.mockImplementation(() => new Promise<void>((r) => (finish = r)));
    render(<DiagnosticsButton url="/api/v1/vms/prod/web-01/diagnostics" fileName="web-01.tar.gz" label="Download diagnostics of web-01" />);
    const button = screen.getByRole('button', { name: 'Download diagnostics of web-01' });
    await userEvent.click(button);
    expect(download).toHaveBeenCalledWith('/api/v1/vms/prod/web-01/diagnostics', 'web-01.tar.gz');
    expect(button).toBeDisabled();
    expect(button).toHaveAttribute('aria-busy', 'true');
    finish();
    await waitFor(() => expect(button).toBeEnabled());
    expect(screen.queryByRole('alert')).toBeNull();
  });

  it('says in words why a bundle could not be saved, and lets the user try again', async () => {
    download.mockRejectedValueOnce(new Error('No such VM.'));
    render(<DiagnosticsButton url="/u" fileName="f.tar.gz" label="Download diagnostics" />);
    await userEvent.click(screen.getByRole('button', { name: 'Download diagnostics' }));
    expect(await screen.findByRole('alert')).toHaveTextContent('No such VM.');
    expect(screen.getByRole('button', { name: 'Download diagnostics' })).toBeEnabled();
  });

  it('can be an icon with the label as its name', () => {
    render(<DiagnosticsButton url="/u" fileName="f.tar.gz" label="Download diagnostics of node-1" iconOnly />);
    expect(screen.getByRole('button', { name: 'Download diagnostics of node-1' })).toBeInTheDocument();
  });

  it('warns, next to the button, that logs and events can hold sensitive data', () => {
    render(<DiagnosticsButton url="/u" fileName="f.tar.gz" label="Download diagnostics" />);
    expect(DIAGNOSTICS_WARNING).toBe('Logs and events can hold sensitive data. Read the bundle before you send it on.');
    expect(screen.getByText(DIAGNOSTICS_WARNING)).toBeInTheDocument();
    expect(screen.getByRole('button', { name: 'Download diagnostics' })).toHaveAccessibleDescription(DIAGNOSTICS_WARNING);
  });

  it('describes an icon button by the page-wide note, which the table shows once', () => {
    render(
      <>
        <DiagnosticsButton url="/u" fileName="f.tar.gz" label="Download diagnostics of node-1" iconOnly />
        <DiagnosticsNote />
      </>,
    );
    expect(screen.getByRole('button', { name: 'Download diagnostics of node-1' })).toHaveAccessibleDescription(DIAGNOSTICS_WARNING);
    expect(screen.getAllByText(DIAGNOSTICS_WARNING)).toHaveLength(1);
  });
});
