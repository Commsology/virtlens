import { Button, InlineNotification } from '@carbon/react';
import { Download } from '@carbon/icons-react';
import { useState } from 'react';
import { downloadDiagnostics } from '../api/export';

export const DIAGNOSTICS_WARNING = 'Logs and events can hold sensitive data. Read the bundle before you send it on.';
const NOTE_ID = 'vl-diagnostics-note';

/** The warning a page shows once for its diagnostics buttons; an icon button is described by it. */
export function DiagnosticsNote() {
  return (
    <p id={NOTE_ID} className="vl-card-note" data-testid="diagnostics-note">
      {DIAGNOSTICS_WARNING}
    </p>
  );
}

interface Props {
  url: string;
  fileName: string;
  /** The button's accessible name, which says what it is for. */
  label: string;
  /** Show the icon alone, for a table row; the label is its name and its title, and adds no text to the cell, as the VMs table's quick view button. */
  iconOnly?: boolean;
}

/** Saves the diagnostics bundle of one VM or node, and says why when it cannot. */
export default function DiagnosticsButton({ url, fileName, label, iconOnly }: Props) {
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState<string | null>(null);
  const save = (e: React.MouseEvent) => {
    e.stopPropagation();
    setBusy(true);
    setError(null);
    downloadDiagnostics(url, fileName)
      .catch((err: unknown) => setError(err instanceof Error ? err.message : 'The diagnostics bundle could not be saved.'))
      .finally(() => setBusy(false));
  };
  return (
    <>
      {iconOnly ? (
        <Button kind="ghost" size="sm" renderIcon={Download} iconDescription="" aria-label={label} title={label} aria-describedby={NOTE_ID} aria-busy={busy} disabled={busy} onClick={save} />
      ) : (
        <>
          <Button kind="tertiary" size="sm" renderIcon={Download} aria-describedby={NOTE_ID} aria-busy={busy} disabled={busy} onClick={save}>
            {label}
          </Button>
          <DiagnosticsNote />
        </>
      )}
      {error && <InlineNotification kind="error" lowContrast role="alert" title="Could not save the bundle" subtitle={error} onCloseButtonClick={() => setError(null)} />}
    </>
  );
}
