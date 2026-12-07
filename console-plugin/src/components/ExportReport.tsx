import { useState } from 'react';
import type { FunctionComponent } from 'react';
import { useTranslation } from 'react-i18next';
import { Alert, Button, Checkbox, Form, FormGroup, FormHelperText, HelperText, HelperTextItem, Modal, ModalBody, ModalFooter, ModalHeader, Radio, Spinner, TextInput } from '@patternfly/react-core';
import { listTables } from '../api/client';
import { downloadFile } from '../api/download';
import { exportPath } from '../api/exportQuery';
import type { ReportFormat } from '../api/exportQuery';
import { useLoad } from '../useLoad';

const FALLBACK_NAME: Record<ReportFormat, string> = { html: 'virtlens.html', json: 'virtlens.json', ansible: 'virtlens-inventory.yml', pdf: 'virtlens-summary.pdf' };

/** Values typed with commas between them; the back end checks each one. */
const words = (text: string) =>
  text
    .split(',')
    .map((w) => w.trim())
    .filter((w) => w !== '');

/** The dialog that exports a report: the format, the VMs and, for HTML and JSON, the tables. The back end builds it and checks every value. */
const Dialog: FunctionComponent<{ onClose: () => void }> = ({ onClose }) => {
  const { t } = useTranslation('plugin__virtlens');
  const tables = useLoad(listTables, []);
  const [format, setFormat] = useState<ReportFormat>('html');
  const [off, setOff] = useState<Set<string>>(new Set());
  const [namespaces, setNamespaces] = useState('');
  const [nodes, setNodes] = useState('');
  const [labels, setLabels] = useState('');
  const [busy, setBusy] = useState(false);
  const [failure, setFailure] = useState<string | null>(null);

  const formats: { id: ReportFormat; label: string }[] = [
    { id: 'html', label: t('HTML report') },
    { id: 'json', label: t('JSON') },
    { id: 'ansible', label: t('Ansible inventory') },
    { id: 'pdf', label: t('PDF summary') },
  ];
  const aboutTables = format === 'html' || format === 'json';
  const list = tables.state === 'ok' ? tables.value : null;
  const chosen = list?.filter((x) => !off.has(x.id)) ?? [];
  const noSection = aboutTables && list !== null && chosen.length === 0;

  const run = () => {
    const sections = aboutTables && list && chosen.length < list.length ? chosen.map((x) => x.id) : null;
    setBusy(true);
    setFailure(null);
    downloadFile(exportPath(format, { namespaces: words(namespaces), nodes: words(nodes), labels: words(labels), sections }), FALLBACK_NAME[format]).then(
      () => onClose(),
      (e: Error) => {
        setBusy(false);
        setFailure(e.message);
      },
    );
  };

  const toggle = (id: string, checked: boolean) =>
    setOff((prev) => {
      const next = new Set(prev);
      if (checked) next.delete(id);
      else next.add(id);
      return next;
    });

  return (
    <Modal isOpen onClose={onClose} variant="medium" aria-label={t('Export a report')}>
      <ModalHeader title={t('Export a report')} />
      <ModalBody>
        <Form
          onSubmit={(e) => {
            e.preventDefault();
          }}
        >
          <FormGroup role="radiogroup" isInline={false} label={t('Format')} fieldId="virtlens-export-format">
            {formats.map((f) => (
              <Radio key={f.id} id={`virtlens-export-format-${f.id}`} name="virtlens-export-format" label={f.label} isChecked={format === f.id} onChange={() => setFormat(f.id)} />
            ))}
          </FormGroup>
          <FormGroup label={t('Namespaces')} fieldId="virtlens-export-namespaces">
            <TextInput id="virtlens-export-namespaces" value={namespaces} onChange={(_e, v) => setNamespaces(v)} />
            <FormHelperText>
              <HelperText>
                <HelperTextItem>{t('Only virtual machines in these namespaces. Separate with commas. Empty means all.')}</HelperTextItem>
              </HelperText>
            </FormHelperText>
          </FormGroup>
          <FormGroup label={t('Nodes (VMs running on)')} fieldId="virtlens-export-nodes">
            <TextInput id="virtlens-export-nodes" value={nodes} onChange={(_e, v) => setNodes(v)} />
            <FormHelperText>
              <HelperText>
                <HelperTextItem>{t('Only virtual machines running on these nodes. Empty means all.')}</HelperTextItem>
              </HelperText>
            </FormHelperText>
          </FormGroup>
          <FormGroup label={t('Labels')} fieldId="virtlens-export-labels">
            <TextInput id="virtlens-export-labels" value={labels} onChange={(_e, v) => setLabels(v)} />
            <FormHelperText>
              <HelperText>
                <HelperTextItem>{t('key or key=value; a VM needs every label listed. Empty means all.')}</HelperTextItem>
              </HelperText>
            </FormHelperText>
          </FormGroup>
          {aboutTables ? (
            <>
              {tables.state === 'loading' && <Spinner size="md" aria-label={t('Loading')} />}
              {tables.state === 'error' && (
                <Alert component="h2" variant="danger" isInline title={t('Could not read the list of tables')}>
                  {tables.error.message}
                </Alert>
              )}
              {list && (
                <FormGroup role="group" isInline={false} label={t('Sections')} fieldId="virtlens-export-sections">
                  {list.map((x) => (
                    <Checkbox key={x.id} id={`virtlens-export-section-${x.id}`} label={x.title} isChecked={!off.has(x.id)} onChange={(_e, checked) => toggle(x.id, checked)} />
                  ))}
                  <FormHelperText>
                    <HelperText>
                      <HelperTextItem variant={noSection ? 'error' : 'default'}>
                        {noSection ? t('Choose at least one section.') : t('A table that belongs to a VM keeps only the rows of the selected VMs.')}
                      </HelperTextItem>
                    </HelperText>
                  </FormHelperText>
                </FormGroup>
              )}
              <Alert component="h2" variant="warning" isInline title={t('Annotations')}>
                {t('Annotations are included and can hold secrets. Check the file before you share it.')}
              </Alert>
            </>
          ) : (
            <p>
              {format === 'ansible'
                ? t('The inventory lists the selected virtual machines, grouped by namespace, label and OS. It holds no credential, user name or annotation.')
                : t('The summary is one page for the selected virtual machines.')}
            </p>
          )}
          {failure && (
            <Alert component="h2" variant="danger" isInline title={t('Could not export')}>
              {failure}
            </Alert>
          )}
        </Form>
      </ModalBody>
      <ModalFooter>
        <Button variant="primary" isDisabled={busy || noSection} isLoading={busy} onClick={run}>
          {t('Export report')}
        </Button>
        <Button variant="link" onClick={onClose}>
          {t('Cancel')}
        </Button>
      </ModalFooter>
    </Modal>
  );
};

export default Dialog;
