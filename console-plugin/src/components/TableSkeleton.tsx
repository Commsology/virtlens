import type { FunctionComponent } from 'react';
import { useTranslation } from 'react-i18next';
import { Flex, FlexItem, Skeleton, Stack } from '@patternfly/react-core';

/** The shape of a table while its rows are read: a toolbar and rows of grey bars, so the page does not jump when they arrive. */
const TableSkeleton: FunctionComponent<{ rows?: number }> = ({ rows = 8 }) => {
  const { t } = useTranslation('plugin__virtlens');
  return (
    <Stack hasGutter aria-busy="true">
      <Flex columnGap={{ default: 'columnGapMd' }}>
        <FlexItem style={{ flex: '0 0 16rem' }}>
          <Skeleton height="2.25rem" screenreaderText={t('Loading')} />
        </FlexItem>
        <FlexItem style={{ flex: '0 0 8rem' }}>
          <Skeleton height="2.25rem" />
        </FlexItem>
        <FlexItem style={{ flex: '0 0 8rem' }}>
          <Skeleton height="2.25rem" />
        </FlexItem>
      </Flex>
      {Array.from({ length: rows }, (_x, i) => (
        <Skeleton key={i} height="1.5rem" />
      ))}
    </Stack>
  );
};

export default TableSkeleton;
