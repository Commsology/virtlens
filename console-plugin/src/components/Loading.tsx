import type { FunctionComponent } from 'react';
import { useTranslation } from 'react-i18next';
import { Spinner } from '@patternfly/react-core';

const Loading: FunctionComponent = () => {
  const { t } = useTranslation('plugin__virtlens');
  return <Spinner size="lg" aria-label={t('Loading')} />;
};

export default Loading;
