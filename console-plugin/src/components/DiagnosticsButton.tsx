import type { FunctionComponent } from 'react';
import { useTranslation } from 'react-i18next';
import { Content, Flex, FlexItem } from '@patternfly/react-core';
import DownloadButton from './DownloadButton';

/** The button that saves the diagnostics bundle of one VM or node, with the warning that goes with it. */
const DiagnosticsButton: FunctionComponent<{ path: string; fallbackName: string }> = ({ path, fallbackName }) => {
  const { t } = useTranslation('plugin__virtlens');
  return (
    <Flex alignItems={{ default: 'alignItemsCenter' }} gap={{ default: 'gapMd' }}>
      <FlexItem>
        <DownloadButton path={path} fallbackName={fallbackName} label={t('Download diagnostics bundle')} />
      </FlexItem>
      <FlexItem>
        <Content component="small">{t('Logs and events can hold sensitive data. Read the bundle before you send it on.')}</Content>
      </FlexItem>
    </Flex>
  );
};

export default DiagnosticsButton;
