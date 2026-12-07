import { useEffect, useRef, useState } from 'react';
import type { FunctionComponent, Ref } from 'react';
import { useTranslation } from 'react-i18next';
import { Alert, AlertActionCloseButton, AlertGroup, Divider, Dropdown, DropdownItem, DropdownList, MenuToggle, Spinner } from '@patternfly/react-core';
import type { MenuToggleElement } from '@patternfly/react-core';
import { downloadFile, isDownloadable } from '../api/download';
import ExportReportDialog from './ExportReport';

/** The open table as CSV: the API path for the view on screen and the name to save it as. */
export interface CsvOffer {
  path: string;
  name: string;
}

/**
 * The page's one Export menu: the workbook, the workbook in the RVTools layout, the report export (a dialog) and the
 * open table as CSV. The CSV is offered greyed out, with the reason, when no table is open or its file cannot be
 * fetched. One file at a time; a failure is said in the back end's words, in an alert that stays until closed.
 */
const ExportMenu: FunctionComponent<{ csv: CsvOffer | null }> = ({ csv }) => {
  const { t } = useTranslation('plugin__virtlens');
  const [open, setOpen] = useState(false);
  const [dialog, setDialog] = useState(false);
  const [busy, setBusy] = useState(false);
  const [failure, setFailure] = useState<string | null>(null);
  const live = useRef(true);
  useEffect(
    () => () => {
      live.current = false;
    },
    [],
  );

  const save = (path: string, name: string) => {
    setOpen(false);
    setBusy(true);
    setFailure(null);
    downloadFile(path, name).then(
      () => live.current && setBusy(false),
      (e: Error) => {
        if (!live.current) return;
        setBusy(false);
        setFailure(e.message);
      },
    );
  };

  const csvReady = csv !== null && isDownloadable(csv.path);
  const csvNote = csv === null ? t('Open a table to save it as CSV.') : csvReady ? t('The rows of this view, with its search, filters, sort and columns.') : t('This table cannot be saved as a file.');

  return (
    <>
      <Dropdown
        isOpen={open}
        onOpenChange={setOpen}
        popperProps={{ position: 'right' }}
        toggle={(ref: Ref<MenuToggleElement>) => (
          <MenuToggle ref={ref} onClick={() => setOpen(!open)} isExpanded={open} isDisabled={busy} icon={busy ? <Spinner size="sm" aria-label={t('Exporting')} /> : undefined}>
            {t('Export')}
          </MenuToggle>
        )}
      >
        <DropdownList>
          <DropdownItem value="xlsx" description={t('Every table, one sheet each.')} onClick={() => save('/api/v1/export.xlsx', 'virtlens.xlsx')}>
            {t('Workbook (XLSX)')}
          </DropdownItem>
          <DropdownItem value="rvtools" description={t('The sheets and column names RVTools uses.')} onClick={() => save('/api/v1/export.xlsx?layout=rvtools', 'virtlens-rvtools.xlsx')}>
            {t('Workbook (RVTools layout)')}
          </DropdownItem>
          <DropdownItem
            value="report"
            description={t('HTML, JSON, Ansible inventory or PDF summary.')}
            onClick={() => {
              setOpen(false);
              setDialog(true);
            }}
          >
            {t('Report…')}
          </DropdownItem>
          <Divider component="li" />
          <DropdownItem value="csv" isAriaDisabled={!csvReady} description={csvNote} onClick={() => csv && csvReady && save(csv.path, csv.name)}>
            {t('This table as CSV')}
          </DropdownItem>
        </DropdownList>
      </Dropdown>
      {failure && (
        <AlertGroup isToast isLiveRegion>
          <Alert variant="danger" title={t('Could not download the file')} actionClose={<AlertActionCloseButton onClose={() => setFailure(null)} />}>
            {failure}
          </Alert>
        </AlertGroup>
      )}
      {dialog && <ExportReportDialog onClose={() => setDialog(false)} />}
    </>
  );
};

export default ExportMenu;
