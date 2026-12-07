import {
  Button,
  Checkbox,
  CheckboxGroup,
  ComposedModal,
  InlineLoading,
  InlineNotification,
  ModalBody,
  ModalFooter,
  ModalHeader,
  RadioButton,
  RadioButtonGroup,
  TextInput,
} from '@carbon/react';
import { useEffect, useState } from 'react';
import { api } from '../api/client';
import { downloadReport, type ReportFormat } from '../api/export';

interface Props {
  open: boolean;
  onClose: () => void;
}

interface TableRef {
  id: string;
  title: string;
}

const FORMATS: { id: ReportFormat; label: string }[] = [
  { id: 'html', label: 'HTML report' },
  { id: 'json', label: 'JSON' },
  { id: 'ansible', label: 'Ansible inventory' },
  { id: 'pdf', label: 'PDF summary' },
];

/** Values typed with commas between them; the server checks each one. */
const words = (text: string) =>
  text
    .split(',')
    .map((w) => w.trim())
    .filter((w) => w !== '');

/**
 * Export a report: the format, the tables (sections) and the VMs (by namespace,
 * node and label). The choices only become a request; the server checks the names,
 * builds the file from the signed-in user's own view and says what was wrong.
 */
export default function ExportDialog({ open, onClose }: Props) {
  // Closed, nothing is rendered: a hidden dialog would still answer page queries and animate its loader.
  if (!open) return null;
  return <Dialog onClose={onClose} />;
}

function Dialog({ onClose }: Omit<Props, 'open'>) {
  const [format, setFormat] = useState<ReportFormat>('html');
  const [tables, setTables] = useState<TableRef[] | null>(null);
  const [tablesError, setTablesError] = useState(false);
  const [off, setOff] = useState<Set<string>>(new Set());
  const [namespaces, setNamespaces] = useState('');
  const [nodes, setNodes] = useState('');
  const [labels, setLabels] = useState('');
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState<string | null>(null);

  useEffect(() => {
    if (tables) return;
    const ctl = new AbortController();
    api
      .GET('/api/v1/tables', { signal: ctl.signal })
      .then(({ data }) => {
        if (data) setTables(data.tables.map((t) => ({ id: t.id, title: t.title })));
        else setTablesError(true);
      })
      .catch(() => {
        if (!ctl.signal.aborted) setTablesError(true);
      });
    return () => ctl.abort();
  }, [tables]);

  const aboutTables = format === 'html' || format === 'json';
  const chosen = tables?.filter((t) => !off.has(t.id)) ?? [];
  const noSection = aboutTables && tables !== null && chosen.length === 0;

  const run = async () => {
    const q = new URLSearchParams({ format });
    if (aboutTables && tables && chosen.length < tables.length) chosen.forEach((t) => q.append('section', t.id));
    words(namespaces).forEach((w) => q.append('namespace', w));
    words(nodes).forEach((w) => q.append('node', w));
    words(labels).forEach((w) => q.append('label', w));
    setBusy(true);
    setError(null);
    try {
      await downloadReport(format, q);
      onClose();
    } catch (err) {
      setError(err instanceof Error ? err.message : 'The export failed.');
    } finally {
      setBusy(false);
    }
  };

  return (
    <ComposedModal open onClose={onClose} size="md" aria-label="Export a report" preventCloseOnClickOutside>
      <ModalHeader title="Export a report" label="Export" />
      <ModalBody hasForm>
        <RadioButtonGroup
          legendText="Format"
          name="export-format"
          orientation="vertical"
          valueSelected={format}
          onChange={(value) => setFormat(value as ReportFormat)}
        >
          {FORMATS.map((f) => (
            <RadioButton key={f.id} id={`export-format-${f.id}`} labelText={f.label} value={f.id} />
          ))}
        </RadioButtonGroup>

        <div className="vl-export-block">
          <TextInput
            id="export-namespaces"
            labelText="Namespaces"
            helperText="Only virtual machines in these namespaces. Separate with commas. Empty means all."
            value={namespaces}
            onChange={(e) => setNamespaces(e.target.value)}
          />
          <TextInput
            id="export-nodes"
            labelText="Nodes (VMs running on)"
            helperText="Only virtual machines running on these nodes. Empty means all."
            value={nodes}
            onChange={(e) => setNodes(e.target.value)}
          />
          <TextInput
            id="export-labels"
            labelText="Labels"
            helperText="key or key=value; a VM needs every label listed. Empty means all."
            value={labels}
            onChange={(e) => setLabels(e.target.value)}
          />
        </div>

        {aboutTables ? (
          <div className="vl-export-block">
            {tablesError && (
              <InlineNotification
                kind="error"
                lowContrast
                hideCloseButton
                title="Could not read the list of tables"
                subtitle="Try again in a moment."
              />
            )}
            {!tables && !tablesError && <InlineLoading status="active" description="Reading the list of tables…" />}
            {tables && (
              <CheckboxGroup
                legendText="Sections"
                helperText="A table that belongs to a VM keeps only the rows of the selected VMs."
                invalid={noSection}
                invalidText="Choose at least one section."
              >
                {tables.map((t) => (
                  <Checkbox
                    key={t.id}
                    id={`export-section-${t.id}`}
                    labelText={t.title}
                    checked={!off.has(t.id)}
                    onChange={(_, { checked }) =>
                      setOff((prev) => {
                        const next = new Set(prev);
                        if (checked) next.delete(t.id);
                        else next.add(t.id);
                        return next;
                      })
                    }
                  />
                ))}
              </CheckboxGroup>
            )}
          </div>
        ) : (
          <p className="vl-export-block">
            {format === 'ansible'
              ? 'The inventory lists the selected virtual machines, grouped by namespace, label and OS. It holds no credential, user name or annotation.'
              : 'The summary is one page for the selected virtual machines.'}
          </p>
        )}

        {aboutTables && (
          <InlineNotification
            kind="warning"
            lowContrast
            hideCloseButton
            title="Annotations"
            subtitle="Annotations are included and can hold secrets. Check the file before you share it."
          />
        )}

        {error && (
          <InlineNotification
            kind="error"
            lowContrast
            title="Could not export"
            subtitle={error}
            onCloseButtonClick={() => setError(null)}
          />
        )}
      </ModalBody>
      <ModalFooter>
        <Button kind="secondary" onClick={onClose}>
          Cancel
        </Button>
        <Button kind="primary" disabled={busy || noSection} onClick={() => void run()}>
          {busy ? 'Building…' : 'Export report'}
        </Button>
      </ModalFooter>
    </ComposedModal>
  );
}
