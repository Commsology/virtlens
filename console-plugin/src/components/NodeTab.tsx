import type { FunctionComponent } from 'react';
import { useHistory } from 'react-router-dom';
import { useTranslation } from 'react-i18next';
import { Alert, Content, EmptyState, EmptyStateBody, Flex, FlexItem, PageSection, Stack, StackItem, Title } from '@patternfly/react-core';
import { getDrainReport, getNodeFindings, getNodeRows, listTables } from '../api/client';
import { nodeDiagnosticsPath, nodeTableId, nodeVMsPage } from '../api/routes';
import type { NodeTable } from '../api/routes';
import type { TableDef } from '../api/types';
import { useLoad } from '../useLoad';
import DiagnosticsButton from './DiagnosticsButton';
import ErrorState from './ErrorState';
import { FindingsTable, Notices } from './FindingsView';
import HelpLink from './HelpLink';
import Loading from './Loading';
import RowsTable from './RowsTable';
import RouterLink from './RouterLink';
import TabSection from './TabSection';

const Findings: FunctionComponent<{ node: string }> = ({ node }) => {
  const { t } = useTranslation('plugin__virtlens');
  const health = useLoad(() => getNodeFindings(node), [node]);
  return (
    <TabSection title={t('Findings')}>
      {health.state === 'loading' && <Loading />}
      {health.state === 'error' && <ErrorState error={health.error} section={t('Findings')} />}
      {health.state === 'ok' && (
        <>
          <Notices notices={health.value.notices} />
          {health.value.findings.length === 0 ? <Content component="p">{t('VirtLens raised no finding for this node.')}</Content> : <FindingsTable findings={health.value.findings} label={t('Findings about node {{node}}', { node })} />}
        </>
      )}
    </TabSection>
  );
};

interface RowsProps {
  which: NodeTable;
  node: string;
  tables: TableDef[];
  /** What the rows are, for the sentence that says how many were not shown. */
  noun: string;
  /** A link to the inventory table of the rows, when there is one. */
  openAll?: boolean;
  /** The level of the headings inside, one below the section's. */
  level: 'h3' | 'h4';
}

/** The rows of the node in one of the API's tables. */
const NodeRows: FunctionComponent<RowsProps> = ({ which, node, tables, noun, openAll, level }) => {
  const { t } = useTranslation('plugin__virtlens');
  const history = useHistory();
  const def = tables.find((x) => x.id === nodeTableId(which));
  const rows = useLoad(() => getNodeRows(which, node), [which, node]);
  if (!def) return <Alert variant="warning" isInline title={t('This VirtLens has no such table.')} />;
  if (rows.state === 'loading') return <Loading />;
  if (rows.state === 'error') return <ErrorState error={rows.error} section={def.title} headingLevel={level} />;
  const data = rows.value;
  if (data.state === 'refused' || data.state === 'not_installed') {
    return (
      <EmptyState titleText={data.state === 'refused' ? t('You may not read this table') : t('This cluster does not have this table')} headingLevel={level} variant="sm">
        <EmptyStateBody>{data.stateMessage}</EmptyStateBody>
      </EmptyState>
    );
  }
  return (
    <Stack hasGutter>
      {data.rows.length === 0 ? (
        <>
          {data.stateMessage && <Content component="p">{data.stateMessage}</Content>}
          <Content component="p">{t('VirtLens has no rows for this node.')}</Content>
        </>
      ) : (
        <RowsTable
          title={def.title}
          columns={def.columns}
          rows={data.rows}
          state={data.state}
          stateMessage={data.stateMessage}
          noteId={`virtlens-note-${which}`}
          alertLevel={level}
          onOpen={(path) => history.push(path)}
          localTime
        />
      )}
      {data.total > data.rows.length && (
        <Flex alignItems={{ default: 'alignItemsCenter' }} gap={{ default: 'gapMd' }}>
          <FlexItem>
            <Content component="p">{t('Showing {{shown}} of {{total}} {{noun}} on this node.', { shown: data.rows.length, total: data.total, noun })}</Content>
          </FlexItem>
          {openAll && (
            <FlexItem>
              <RouterLink to={nodeVMsPage(node)}>{t('Open all of them in the inventory tables')}</RouterLink>
            </FlexItem>
          )}
        </Flex>
      )}
    </Stack>
  );
};

const Drain: FunctionComponent<{ node: string; tables: TableDef[] }> = ({ node, tables }) => {
  const { t } = useTranslation('plugin__virtlens');
  const report = useLoad(getDrainReport, []);
  const title = (which: NodeTable) => tables.find((x) => x.id === nodeTableId(which))?.title;
  return (
    <TabSection title={t('Drain readiness')}>
      {report.state === 'error' && (
        <Alert variant="warning" isInline title={t('The note on what the drain check does not look at could not be read')}>
          {report.error.message}
        </Alert>
      )}
      {report.state === 'ok' &&
        report.value.notes.map((n) => (
          <Content key={n} component="p">
            {n}
          </Content>
        ))}
      <Title headingLevel="h3" size="md" className="pf-v6-u-mt-md">{title('readiness')}</Title>
      <NodeRows which="readiness" node={node} tables={tables} noun={t('rows')} level="h4" />
      <Title headingLevel="h3" size="md" className="pf-v6-u-mt-md">{title('perVM')}</Title>
      <NodeRows which="perVM" node={node} tables={tables} noun={t('VMs')} level="h4" />
    </TabSection>
  );
};

interface Props {
  /** The node the console's page shows. It is absent until the console has read it. */
  obj?: { metadata?: { name?: string } };
}

const NodeTabFor: FunctionComponent<{ node: string }> = ({ node }) => {
  const { t } = useTranslation('plugin__virtlens');
  // The list of tables is asked first: when the back end does not answer, or the person's sign-in is
  // not accepted, that is said once for the whole tab and nothing else is asked.
  const tables = useLoad(listTables, []);
  return (
    <PageSection>
      <Stack hasGutter>
        <StackItem>
          <Flex justifyContent={{ default: 'justifyContentSpaceBetween' }} alignItems={{ default: 'alignItemsCenter' }} gap={{ default: 'gapMd' }}>
            <FlexItem>{tables.state === 'ok' && <DiagnosticsButton path={nodeDiagnosticsPath(node)} fallbackName={`virtlens-diagnostics-node-${node}.tar.gz`} />}</FlexItem>
            <FlexItem>
              <HelpLink page="node-tab" />
            </FlexItem>
          </Flex>
        </StackItem>
        {tables.state === 'loading' && (
          <StackItem>
            <Loading />
          </StackItem>
        )}
        {tables.state === 'error' && (
          <StackItem>
            <ErrorState error={tables.error} />
          </StackItem>
        )}
        {tables.state === 'ok' && (
          <>
            <StackItem>
              <Findings node={node} />
            </StackItem>
            <StackItem>
              <Drain node={node} tables={tables.value} />
            </StackItem>
            <StackItem>
              <TabSection title={t('Virtual machines on this node')}>
                <NodeRows which="onNode" node={node} tables={tables.value} noun={t('VMs')} openAll level="h3" />
              </TabSection>
            </StackItem>
          </>
        )}
      </Stack>
    </PageSection>
  );
};

/** VirtLens's view of one node, as a tab on the console's Node page. */
const NodeTab: FunctionComponent<Props> = ({ obj }) => {
  const node = obj?.metadata?.name;
  return node ? <NodeTabFor node={node} /> : <Loading />;
};

export default NodeTab;
