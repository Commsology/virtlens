import { useEffect, useRef, useState } from 'react';
import type { FunctionComponent } from 'react';
import { useTranslation } from 'react-i18next';
import { Alert, Button } from '@patternfly/react-core';
import { downloadFile } from '../api/download';

export interface DownloadButtonProps {
  /** The API path of the file, for example a table as CSV. */
  path: string;
  /** The name to save as when the back end gives none. */
  fallbackName: string;
  label: string;
}

/** A button that fetches a file of the API through the console and saves it. One fetch at a time; a failure is said in the back end's words. */
const DownloadButton: FunctionComponent<DownloadButtonProps> = ({ path, fallbackName, label }) => {
  const { t } = useTranslation('plugin__virtlens');
  const [busy, setBusy] = useState(false);
  const [failure, setFailure] = useState<string | null>(null);
  const live = useRef(true);

  useEffect(
    () => () => {
      live.current = false;
    },
    [],
  );

  const start = () => {
    setBusy(true);
    setFailure(null);
    downloadFile(path, fallbackName).then(
      () => live.current && setBusy(false),
      (e: Error) => {
        if (!live.current) return;
        setBusy(false);
        setFailure(e.message);
      },
    );
  };

  return (
    <>
      <Button variant="secondary" isDisabled={busy} isLoading={busy} onClick={start}>
        {label}
      </Button>
      {failure && (
        <Alert component="h2" variant="danger" isInline title={t('Could not download the file')}>
          {failure}
        </Alert>
      )}
    </>
  );
};

export default DownloadButton;
