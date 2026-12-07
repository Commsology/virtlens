import type { FunctionComponent, ReactNode } from 'react';
import { useTranslation } from 'react-i18next';
import { Alert, Content, Flex, FlexItem, PageSection, Skeleton, Stack, Title } from '@patternfly/react-core';
import type { ChooserGroup } from '../catalogue';
import { useNarrow } from '../useNarrow';
import ExportMenu from './ExportMenu';
import type { CsvOffer } from './ExportMenu';
import HelpLink from './HelpLink';
import type { HelpLinkProps } from './HelpLink';
import SearchBox from './SearchBox';
import { ChooserNav, ChooserSelect } from './TableChooser';

export interface PageFrameProps {
  /** The Help link's page, and the table or report it should open. */
  help: HelpLinkProps;
  /** The open table as CSV, or null when the page shows none. */
  csv: CsvOffer | null;
  /** The chooser's groups; null while the list of tables is read. */
  groups: ChooserGroup[] | null;
  /** Why the list of tables could not be read, if it could not. */
  groupsError?: string;
  /** The path of the page on screen, which the chooser marks. */
  current: string | null;
  /** The name of what is on screen (a table, a report, Health), the heading of the content; none when nothing is. */
  title?: string;
  children: ReactNode;
}

const CONTENT_TITLE = 'virtlens-content-title';

// The chooser stays in view while the page scrolls and scrolls on its own when it is taller than the window.
const CHOOSER_WIDTH = '220px';

/**
 * What every VirtLens page has: the header (title, what VirtLens is, Help), one row with the search across every
 * table and the Export menu, and the table chooser beside the page's own content (above it in a narrow window).
 */
const PageFrame: FunctionComponent<PageFrameProps> = ({ help, csv, groups, groupsError, current, title, children }) => {
  const { t } = useTranslation('plugin__virtlens');
  const narrow = useNarrow();

  const chooser = groupsError ? (
    <Alert component="h2" variant="danger" isInline isPlain title={t('Could not read the list of tables')}>
      {groupsError}
    </Alert>
  ) : groups === null ? (
    <Stack hasGutter aria-label={t('Loading')}>
      {[60, 80, 70, 85, 50].map((w) => (
        <Skeleton key={w} width={`${w}%`} screenreaderText={t('Loading')} />
      ))}
    </Stack>
  ) : narrow ? (
    <ChooserSelect groups={groups} current={current} />
  ) : (
    <ChooserNav groups={groups} current={current} />
  );

  // What is on screen, under its own heading, as a region a screen reader can jump to.
  const content = title ? (
    <section aria-labelledby={CONTENT_TITLE}>
      <Title headingLevel="h2" id={CONTENT_TITLE} style={{ marginBlockEnd: 'var(--pf-t--global--spacer--md)' }}>
        {title}
      </Title>
      {children}
    </section>
  ) : (
    children
  );

  return (
    <>
      <PageSection>
        <Stack hasGutter>
          <Flex justifyContent={{ default: 'justifyContentSpaceBetween' }} alignItems={{ default: 'alignItemsBaseline' }} flexWrap={{ default: 'nowrap' }}>
            <FlexItem>
              <Title headingLevel="h1">{t('VirtLens')}</Title>
              <Content component="p" style={{ color: 'var(--pf-t--global--text--color--subtle)' }}>
                {t('Read-only inventory, health and reports for OpenShift Virtualization.')}
              </Content>
            </FlexItem>
            <FlexItem>
              <HelpLink {...help} />
            </FlexItem>
          </Flex>
          <SearchBox actions={<ExportMenu csv={csv} />} />
        </Stack>
      </PageSection>
      <PageSection isFilled>
        {narrow ? (
          <Stack hasGutter>
            {chooser}
            <div>{content}</div>
          </Stack>
        ) : (
          <Flex flexWrap={{ default: 'nowrap' }} alignItems={{ default: 'alignItemsFlexStart' }} columnGap={{ default: 'columnGapXl' }}>
            <FlexItem
              style={{ flex: `0 0 ${CHOOSER_WIDTH}`, width: CHOOSER_WIDTH, position: 'sticky', top: 0, maxHeight: 'calc(100vh - 5rem)', overflowY: 'auto' }}
            >
              {chooser}
            </FlexItem>
            <FlexItem style={{ flex: '1 1 0', minWidth: 0 }}>{content}</FlexItem>
          </Flex>
        )}
      </PageSection>
    </>
  );
};

export default PageFrame;
