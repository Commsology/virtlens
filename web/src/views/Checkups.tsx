import { Button, ComposedModal, InlineNotification, ModalBody, ModalFooter, ModalHeader, Select, SelectItem } from '@carbon/react';
import { useEffect, useState } from 'react';
import { deleteCheckupRun } from '../api/checkups';
import { refreshNow } from '../api/status';
import CheckupDialog from '../components/CheckupDialog';
import InventoryTable from '../components/InventoryTable';

interface Props {
  /** Whether the server was started with --enable-checkups. */
  enabled: boolean;
  csrfToken: string;
  version: number;
  user?: string;
}

interface Run {
  ns: string;
  runId: string;
  name: string;
  state: string;
}

/**
 * The checkups page: the results table, which anyone can read, and, only when the server runs with --enable-checkups,
 * the buttons that run a checkup and delete a run VirtLens started.
 */
export default function Checkups({ enabled, csrfToken, version, user }: Props) {
  const [running, setRunning] = useState(false);
  const [deleting, setDeleting] = useState(false);
  const [bump, setBump] = useState(0);

  const changed = async () => {
    try {
      await refreshNow(csrfToken);
    } catch {
      // The page reads again by itself; the table shows what it has.
    }
    setBump((n) => n + 1);
  };

  return (
    <>
      {enabled ? (
        <div className="vl-checkup-actions">
          <Button kind="primary" onClick={() => setRunning(true)}>
            Run a checkup
          </Button>
          <Button kind="tertiary" onClick={() => setDeleting(true)}>
            Delete a run
          </Button>
        </div>
      ) : (
        <p className="cds--type-body-compact-01 vl-checkup-off">
          Running a checkup is off on this VirtLens, which only reads results. An administrator turns it on with the flag <code>--enable-checkups</code> (the chart value <code>checkups.enabled</code>).
        </p>
      )}
      <InventoryTable key="checkups" tableId="checkups" version={version + bump} user={user} />
      <CheckupDialog open={running} csrfToken={csrfToken} onClose={() => setRunning(false)} onStarted={() => void changed()} />
      <DeleteRun open={deleting} csrfToken={csrfToken} onClose={() => setDeleting(false)} onDeleted={() => void changed()} />
    </>
  );
}

function DeleteRun({ open, ...rest }: { open: boolean; csrfToken: string; onClose: () => void; onDeleted: () => void }) {
  if (!open) return null;
  return <DeleteDialog {...rest} />;
}

function DeleteDialog({ csrfToken, onClose, onDeleted }: { csrfToken: string; onClose: () => void; onDeleted: () => void }) {
  const [runs, setRuns] = useState<Run[] | null>(null);
  const [chosen, setChosen] = useState('');
  const [error, setError] = useState<string | null>(null);
  const [busy, setBusy] = useState(false);
  const [done, setDone] = useState<string[] | null>(null);

  useEffect(() => {
    const ctl = new AbortController();
    fetch('/api/v1/tables/checkups?filter=madeBy:eq:VirtLens&pageSize=100', { signal: ctl.signal, headers: { Accept: 'application/json' } })
      .then((r) => r.json())
      .then((body: { rows?: { cells: Record<string, string | null> }[] }) =>
        setRuns(
          (body.rows ?? [])
            .filter((r) => r.cells.runId)
            .map((r) => ({ ns: String(r.cells.namespace), runId: String(r.cells.runId), name: String(r.cells.name), state: String(r.cells.state) })),
        ),
      )
      .catch(() => {
        if (!ctl.signal.aborted) setError('The runs could not be listed.');
      });
    return () => ctl.abort();
  }, []);

  const run = runs?.find((r) => `${r.ns}/${r.name}` === chosen);
  const remove = async () => {
    if (!run || busy) return;
    setBusy(true);
    setError(null);
    try {
      setDone(await deleteCheckupRun(run.ns, run.runId, csrfToken));
      onDeleted();
    } catch (err) {
      setError(err instanceof Error ? err.message : 'The run could not be deleted.');
    } finally {
      setBusy(false);
    }
  };

  return (
    <ComposedModal open onClose={onClose} size="sm" aria-label="Delete a run" preventCloseOnClickOutside>
      <ModalHeader title="Delete a run" label="Checkups" />
      <ModalBody hasForm>
        <p className="cds--type-body-01">Deletes the ConfigMap that holds the result and the Job of one run VirtLens started, and nothing else. A run that is still running cannot be deleted.</p>
        <Select id="checkup-delete-choice" labelText="Run to delete" value={chosen} onChange={(e) => setChosen(e.target.value)} disabled={runs === null || done !== null}>
          <SelectItem value="" text={runs === null ? 'Reading the runs' : runs.length === 0 ? 'VirtLens started no run you can see' : 'Choose a run'} />
          {(runs ?? []).map((r) => (
            <SelectItem key={`${r.ns}/${r.name}`} value={`${r.ns}/${r.name}`} text={`${r.ns}/${r.name} (${r.state})`} />
          ))}
        </Select>
        {done && <InlineNotification kind="success" lowContrast hideCloseButton title="Deleted." subtitle={done.join(', ')} />}
        {error && <InlineNotification kind="error" lowContrast hideCloseButton title="Not done." subtitle={error} />}
      </ModalBody>
      <ModalFooter>
        <Button kind="secondary" onClick={onClose}>
          {done ? 'Close' : 'Cancel'}
        </Button>
        {!done && (
          <Button kind="danger" disabled={!run || busy} onClick={remove}>
            Delete run
          </Button>
        )}
      </ModalFooter>
    </ComposedModal>
  );
}
