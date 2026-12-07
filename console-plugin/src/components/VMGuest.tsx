import type { FunctionComponent } from 'react';
import { useTranslation } from 'react-i18next';
import { Alert, Content, DescriptionList, DescriptionListDescription, DescriptionListGroup, DescriptionListTerm, Stack, Title } from '@patternfly/react-core';
import { Table, Tbody, Td, Th, Thead, Tr } from '@patternfly/react-table';
import { getVMGuest } from '../api/client';
import type { VMGuest } from '../api/types';
import { formatCell, formatLocalTime, formatPercent } from '../format';
import { useLoad } from '../useLoad';
import { NotKnown } from './CellView';
import ErrorState from './ErrorState';
import Loading from './Loading';
import TabSection from './TabSection';

const Text: FunctionComponent<{ value: string | number | null | undefined; type?: string }> = ({ value, type = 'string' }) =>
  value === null || value === undefined || value === '' ? <NotKnown /> : <>{formatCell(value, type)}</>;

/** A part the agent was asked for and did not answer: the reason, in words, never an empty table. */
const NotShown: FunctionComponent<{ title: string; reason?: string; level: 'h3' | 'h4' }> = ({ title, reason, level }) => (
  <Alert variant="warning" component={level} isInline isPlain title={title}>
    {reason}
  </Alert>
);

const GuestBody: FunctionComponent<{ guest: VMGuest }> = ({ guest }) => {
  const { t } = useTranslation('plugin__virtlens');
  const { info, users, fileSystems: fs } = guest;
  const facts: [string, string | undefined][] = [
    [t('Operating system'), info.os.prettyName ?? info.os.name],
    [t('Kernel'), info.os.kernelRelease],
    [t('Architecture'), info.os.machine],
    [t('Agent version'), info.agentVersion],
    [t('Hostname'), info.hostname],
    [t('Time zone'), info.timezone],
  ];
  return (
    <>
      {info.state === 'ok' ? (
        <DescriptionList isHorizontal isCompact>
          {facts.map(([label, value]) => (
            <DescriptionListGroup key={label}>
              <DescriptionListTerm>{label}</DescriptionListTerm>
              <DescriptionListDescription>
                <Text value={value} />
              </DescriptionListDescription>
            </DescriptionListGroup>
          ))}
        </DescriptionList>
      ) : (
        <NotShown title={t('Guest OS not shown.')} reason={info.reason} level="h3" />
      )}

      <Stack hasGutter>
      <Title headingLevel="h3" size="md" className="pf-v6-u-mt-md">{t('Logged-in users')}</Title>
      {users.state !== 'ok' ? (
        <NotShown title={t('Users not shown.')} reason={users.reason} level="h4" />
      ) : users.items.length === 0 ? (
        <Content component="p">{t('No user is logged in.')}</Content>
      ) : (
        <Table aria-label={t('Logged-in users')} variant="compact">
          <Thead>
            <Tr>
              <Th modifier="wrap">{t('User')}</Th>
              <Th modifier="wrap">{t('Domain')}</Th>
              <Th modifier="wrap">{t('Logged in since')}</Th>
            </Tr>
          </Thead>
          <Tbody>
            {users.items.map((u, i) => (
              <Tr key={`${u.name}-${i}`}>
                <Td dataLabel={t('User')}>{u.name}</Td>
                <Td dataLabel={t('Domain')}>
                  <Text value={u.domain} />
                </Td>
                <Td dataLabel={t('Logged in since')}>
                  {u.loginTime ? formatLocalTime(u.loginTime) : <NotKnown />}
                </Td>
              </Tr>
            ))}
          </Tbody>
        </Table>
      )}
      </Stack>

      <Stack hasGutter>
      <Title headingLevel="h3" size="md" className="pf-v6-u-mt-md">{t('Guest file systems')}</Title>
      {fs.state !== 'ok' && <NotShown title={fs.source === 'metrics' ? t('The guest agent was not read.') : t('File systems not shown.')} reason={fs.reason} level="h4" />}
      {fs.items.length === 0 ? (
        fs.state === 'ok' && <Content component="p">{fs.reason ?? t('The guest agent listed no file systems.')}</Content>
      ) : (
        <>
          <Content component="small">{fs.source === 'metrics' ? t("From the metrics virt-handler publishes, as old as the last scrape.") : t('From the guest agent.')}</Content>
          <Table aria-label={t('Guest file systems')} variant="compact">
            <Thead>
              <Tr>
                <Th modifier="wrap">{t('Mount point')}</Th>
                <Th modifier="wrap">{t('Type')}</Th>
                <Th modifier="wrap">{t('Disk')}</Th>
                <Th modifier="wrap">{t('Capacity')}</Th>
                <Th modifier="wrap">{t('Used')}</Th>
                <Th modifier="wrap">{t('Free')}</Th>
                <Th modifier="wrap">{t('Free %')}</Th>
              </Tr>
            </Thead>
            <Tbody>
              {fs.items.map((f, i) => (
                <Tr key={`${f.mountPoint}-${i}`}>
                  <Td dataLabel={t('Mount point')}>
                    <Text value={f.mountPoint} />
                  </Td>
                  <Td dataLabel={t('Type')}>
                    <Text value={f.fsType} />
                  </Td>
                  <Td dataLabel={t('Disk')}>
                    <Text value={f.diskName} />
                  </Td>
                  <Td dataLabel={t('Capacity')}>
                    <Text value={f.capacityBytes} type="bytes" />
                  </Td>
                  <Td dataLabel={t('Used')}>
                    <Text value={f.usedBytes} type="bytes" />
                  </Td>
                  <Td dataLabel={t('Free')}>
                    <Text value={f.freeBytes} type="bytes" />
                  </Td>
                  <Td dataLabel={t('Free %')}>{f.freePercent === null ? <NotKnown /> : formatPercent(f.freePercent)}</Td>
                </Tr>
              ))}
            </Tbody>
          </Table>
        </>
      )}
      </Stack>
    </>
  );
};

/** What the VM's guest agent reports: operating system, logged-in users and file systems. */
const VMGuestSection: FunctionComponent<{ ns: string; name: string }> = ({ ns, name }) => {
  const { t } = useTranslation('plugin__virtlens');
  const guest = useLoad(() => getVMGuest(ns, name), [ns, name]);
  return (
    <TabSection title={t('Guest details')}>
      {guest.state === 'loading' && <Loading />}
      {guest.state === 'error' && <ErrorState error={guest.error} section={t('Guest details')} />}
      {guest.state === 'ok' && (guest.value.state === 'ok' ? <GuestBody guest={guest.value} /> : <Content component="p">{guest.value.reason}</Content>)}
    </TabSection>
  );
};

export default VMGuestSection;
