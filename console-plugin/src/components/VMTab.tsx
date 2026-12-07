import type { FunctionComponent } from 'react';
import { useTranslation } from 'react-i18next';
import { Content, Flex, FlexItem, PageSection, Stack, StackItem, Title } from '@patternfly/react-core';
import { getVMFindings } from '../api/client';
import { vmDiagnosticsPath } from '../api/routes';
import type { VMFindings } from '../api/types';
import { useLoad } from '../useLoad';
import ErrorState from './ErrorState';
import { FindingsTable, Notices } from './FindingsView';
import DiagnosticsButton from './DiagnosticsButton';
import HelpLink from './HelpLink';
import Loading from './Loading';
import TabSection from './TabSection';
import VMActivitySection from './VMActivity';
import VMDials from './VMDials';
import VMGuestSection from './VMGuest';

/**
 * The findings that concern the VM, and those of the node it runs on. No findings is said as that,
 * with what the checks could not tell: it is never said to be healthy.
 */
const Findings: FunctionComponent<{ findings: VMFindings }> = ({ findings }) => {
  const { t } = useTranslation('plugin__virtlens');
  const none = findings.findings.length === 0 && findings.nodeFindings.length === 0;
  return (
    <TabSection title={t('Findings')}>
      <Notices notices={findings.notices} />
      {none && <Content component="p">{t('VirtLens raised no finding for this VM.')}</Content>}
      {findings.findings.length > 0 && <FindingsTable findings={findings.findings} label={t('Findings about this VM')} setNote={t('A line about a set of VMs; this VM is one of them.')} />}
      {findings.node && findings.nodeFindings.length > 0 && (
        <Title headingLevel="h3" size="md" className="pf-v6-u-mt-md">{t('Findings about its node {{node}}', { node: findings.node })}</Title>
      )}
      {findings.node && findings.nodeFindings.length > 0 && (
        <FindingsTable findings={findings.nodeFindings} label={t('Findings about node {{node}}', { node: findings.node })} />
      )}
    </TabSection>
  );
};

interface Props {
  /** The VM the console's page shows. It is absent until the console has read it. */
  obj?: { metadata?: { name?: string; namespace?: string } };
  /** How long to wait before asking for the dials again while they are being read [2000]. */
  pollMs?: number;
}

/** VirtLens's view of one VM, as a tab on the console's VirtualMachine page. */
const VMTab: FunctionComponent<Props> = ({ obj, pollMs = 2000 }) => {
  const ns = obj?.metadata?.namespace;
  const name = obj?.metadata?.name;
  if (!ns || !name) return <Loading />;
  return <VMTabFor ns={ns} name={name} pollMs={pollMs} />;
};

const VMTabFor: FunctionComponent<{ ns: string; name: string; pollMs: number }> = ({ ns, name, pollMs }) => {
  const { t } = useTranslation('plugin__virtlens');
  // The findings are asked first: when the back end does not answer, or the person may not read this VM,
  // that is said once for the whole tab and nothing else is asked.
  const findings = useLoad(() => getVMFindings(ns, name), [ns, name]);
  return (
    <PageSection>
      <Stack hasGutter>
        <StackItem>
          <Flex justifyContent={{ default: 'justifyContentSpaceBetween' }} alignItems={{ default: 'alignItemsCenter' }} gap={{ default: 'gapMd' }}>
            <FlexItem>{findings.state === 'ok' && <DiagnosticsButton path={vmDiagnosticsPath(ns, name)} fallbackName={`virtlens-diagnostics-vm-${ns}-${name}.tar.gz`} />}</FlexItem>
            <FlexItem>
              <HelpLink page="virtualmachine-tab" />
            </FlexItem>
          </Flex>
        </StackItem>
        {findings.state === 'loading' && (
          <StackItem>
            <Loading />
          </StackItem>
        )}
        {findings.state === 'error' && (
          <StackItem>
            <ErrorState error={findings.error} notFound={t('VirtLens cannot show this VM')} />
          </StackItem>
        )}
        {findings.state === 'ok' && (
          <>
            <StackItem>
              <Findings findings={findings.value} />
            </StackItem>
            <StackItem>
              <VMDials ns={ns} name={name} pollMs={pollMs} />
            </StackItem>
            <StackItem>
              <VMActivitySection ns={ns} name={name} />
            </StackItem>
            <StackItem>
              <VMGuestSection ns={ns} name={name} />
            </StackItem>
          </>
        )}
      </Stack>
    </PageSection>
  );
};

export default VMTab;
