import { useState } from 'react';
import type { FunctionComponent } from 'react';
import { useHistory } from 'react-router-dom';
import { useTranslation } from 'react-i18next';
import { Checkbox, Content, Flex, FlexItem } from '@patternfly/react-core';
import { getVMActivity } from '../api/client';
import type { VMActivity } from '../api/types';
import { formatLocalTime } from '../format';
import { useLoad } from '../useLoad';
import ErrorState from './ErrorState';
import Loading from './Loading';
import RowsTable from './RowsTable';
import TabSection from './TabSection';

/** Where the oldest event read is, and what none being read means: events are all that records a past run. */
const Coverage: FunctionComponent<{ coverage: VMActivity['coverage'] }> = ({ coverage }) => {
  const { t } = useTranslation('plugin__virtlens');
  if (!coverage.eventsSince) return <Content component="p">{t("No events were read, so nothing before the VM's current run is shown from events.")}</Content>;
  const since = formatLocalTime(coverage.eventsSince);
  return (
    <Content component="p">
      {coverage.events === 1 ? t('The only event read is from {{since}}.', { since }) : t('The oldest of {{events}} events read is from {{since}}.', { events: coverage.events, since })}
    </Content>
  );
};

/** What happened to the VM, newest first, as the API's activity table gives it. */
const VMActivitySection: FunctionComponent<{ ns: string; name: string }> = ({ ns, name }) => {
  const { t } = useTranslation('plugin__virtlens');
  const history = useHistory();
  const [podEvents, setPodEvents] = useState(false);
  const activity = useLoad(() => getVMActivity(ns, name, podEvents), [ns, name, podEvents]);
  return (
    <TabSection title={t('Activity')}>
      {activity.state === 'loading' && <Loading />}
      {activity.state === 'error' && <ErrorState error={activity.error} section={t('Activity')} />}
      {activity.state === 'ok' && (
        <>
          <Coverage coverage={activity.value.coverage} />
          <Flex alignItems={{ default: 'alignItemsCenter' }} gap={{ default: 'gapLg' }}>
            <FlexItem>
              <Checkbox id={`virtlens-pod-events-${ns}-${name}`} label={t('Include pod events')} isChecked={podEvents} onChange={(_e, checked) => setPodEvents(checked)} />
            </FlexItem>
            {activity.value.hiddenPodEvents > 0 && (
              <FlexItem>
                <Content component="small" role="status">
                  {activity.value.hiddenPodEvents === 1
                    ? t('{{n}} pod event hidden', { n: activity.value.hiddenPodEvents })
                    : t('{{n}} pod events hidden', { n: activity.value.hiddenPodEvents })}
                </Content>
              </FlexItem>
            )}
          </Flex>
          {activity.value.rows.length === 0 ? (
            <>
              {activity.value.stateMessage && <Content component="p">{activity.value.stateMessage}</Content>}
              <Content component="p">{t('Nothing is recorded for this VM. That is not the same as nothing having happened: see what is left out above.')}</Content>
            </>
          ) : (
            <RowsTable
              title={t('Activity')}
              columns={activity.value.columns}
              rows={activity.value.rows}
              alsoShow={['basis']}
              state={activity.value.state}
              stateMessage={activity.value.stateMessage}
              noteId={`virtlens-activity-note-${ns}-${name}`}
              onOpen={(path) => history.push(path)}
              localTime
            />
          )}
        </>
      )}
    </TabSection>
  );
};

export default VMActivitySection;
