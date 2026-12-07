import type { FunctionComponent } from 'react';
import { useTranslation } from 'react-i18next';
import { Alert, Content, Label, List, ListItem } from '@patternfly/react-core';
import { Table, Tbody, Td, Th, Thead, Tr } from '@patternfly/react-table';
import type { Finding, Severity } from '../api/types';
import { webAddress } from '../format';
import { NotKnown } from './CellView';

const COLORS: Record<Severity, 'red' | 'orange' | 'blue'> = { error: 'red', warning: 'orange', info: 'blue' };

/** The finding's own object first, then lines about sets of objects; the API's order (worst first) is kept within each. */
const ownFirst = (findings: Finding[]) => [...findings.filter((f) => f.object), ...findings.filter((f) => !f.object)];

export const FindingsTable: FunctionComponent<{ findings: Finding[]; label: string; setNote?: string }> = ({ findings, label, setNote }) => {
  const { t } = useTranslation('plugin__virtlens');
  const words: Record<Severity, string> = { error: t('Error'), warning: t('Warning'), info: t('Info') };
  return (
    <Table aria-label={label} variant="compact">
      <Thead>
        <Tr>
          <Th>{t('Severity')}</Th>
          <Th>{t('Check')}</Th>
          <Th>{t('What')}</Th>
          <Th>{t('Fix')}</Th>
          <Th>{t('Read more')}</Th>
        </Tr>
      </Thead>
      <Tbody>
        {ownFirst(findings).map((f) => {
          const doc = webAddress(f.docUrl);
          return (
            <Tr key={f.id}>
              <Td dataLabel={t('Severity')}>
                <Label color={COLORS[f.severity]} isCompact>
                  {words[f.severity]}
                </Label>
              </Td>
              <Td dataLabel={t('Check')}>{f.check}</Td>
              <Td dataLabel={t('What')}>
                {f.message}
                {!f.object && (f.related?.length ?? 0) > 0 && setNote && <Content component="p" className="pf-v6-u-mt-xs pf-v6-u-text-color-subtle">{setNote}</Content>}
              </Td>
              <Td dataLabel={t('Fix')}>{f.fix}</Td>
              <Td dataLabel={t('Read more')}>
                {doc ? (
                  <a href={doc} target="_blank" rel="noopener noreferrer">
                    {t('Documentation')}
                  </a>
                ) : (
                  <NotKnown />
                )}
              </Td>
            </Tr>
          );
        })}
      </Tbody>
    </Table>
  );
};

/** What the checks could not tell. An empty list of findings is not good news unless this is empty too. */
export const Notices: FunctionComponent<{ notices: string[] }> = ({ notices }) => {
  const { t } = useTranslation('plugin__virtlens');
  return notices.length === 0 ? null : (
    <Alert variant="warning" component="h3" isInline title={t('This list may be incomplete')}>
      <List>
        {notices.map((n) => (
          <ListItem key={n}>{n}</ListItem>
        ))}
      </List>
    </Alert>
  );
};
