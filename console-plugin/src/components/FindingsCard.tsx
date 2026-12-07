import type { CSSProperties, FunctionComponent } from 'react';
import { useTranslation } from 'react-i18next';
import { Link } from 'react-router-dom';
import {
  Alert,
  Card,
  CardBody,
  CardFooter,
  CardTitle,
  Content,
  Flex,
  FlexItem,
  Grid,
  GridItem,
  Icon,
  Label,
  List,
  ListItem,
  Spinner,
  Tooltip,
} from '@patternfly/react-core';
import ArrowRightIcon from '@patternfly/react-icons/dist/js/icons/arrow-right-icon';
import ExclamationCircleIcon from '@patternfly/react-icons/dist/js/icons/exclamation-circle-icon';
import ExclamationTriangleIcon from '@patternfly/react-icons/dist/js/icons/exclamation-triangle-icon';
import InfoCircleIcon from '@patternfly/react-icons/dist/js/icons/info-circle-icon';
import type { Finding, Severity } from '../api/types';
import { findingPath, findingTitle } from '../findingsView';
import type { FindingsView } from '../findingsView';
import { useFindingsView } from '../useFindingsView';
import FigureTile from './FigureTile';
import RouterLink from './RouterLink';

const STATUS: Record<Severity, 'danger' | 'warning' | 'info'> = { error: 'danger', warning: 'warning', info: 'info' };
const ICONS: Record<Severity, typeof InfoCircleIcon> = { error: ExclamationCircleIcon, warning: ExclamationTriangleIcon, info: InfoCircleIcon };
const SEVERITIES: Severity[] = ['error', 'warning', 'info'];

// A finding's title stays on one line, and is cut after two when the card is too narrow for it; the sentence is in its tooltip.
const CLAMP: CSSProperties = { display: '-webkit-box', WebkitLineClamp: 2, WebkitBoxOrient: 'vertical', overflow: 'hidden', overflowWrap: 'anywhere' };

const FindingItem: FunctionComponent<{ finding: Finding }> = ({ finding }) => {
  const { t } = useTranslation('plugin__virtlens');
  const names: Record<Severity, string> = { error: t('Error'), warning: t('Warning'), info: t('Info') };
  const path = findingPath(finding);
  const title = findingTitle(finding);
  return (
    <ListItem>
      <Flex alignItems={{ default: 'alignItemsFlexStart' }} gap={{ default: 'gapSm' }} flexWrap={{ default: 'nowrap' }}>
        <FlexItem>
          <Label isCompact status={STATUS[finding.severity]}>
            {names[finding.severity]}
          </Label>
        </FlexItem>
        <FlexItem flex={{ default: 'flex_1' }} style={{ minWidth: 0 }}>
          <Tooltip content={finding.message}>
            {path ? (
              <Link to={path} data-clamp style={CLAMP}>
                {title}
              </Link>
            ) : (
              <span data-clamp tabIndex={0} style={CLAMP}>
                {title}
              </span>
            )}
          </Tooltip>
        </FlexItem>
      </Flex>
    </ListItem>
  );
};

const Ready: FunctionComponent<{ view: Extract<FindingsView, { kind: 'ready' }> }> = ({ view }) => {
  const { t } = useTranslation('plugin__virtlens');
  const plural: Record<Severity, string> = { error: t('Errors'), warning: t('Warnings'), info: t('Info') };
  return (
    <>
      <CardBody>
        <Grid hasGutter role="group" aria-label={t('Findings by severity')}>
          {SEVERITIES.map((s) => {
            const SeverityIcon = ICONS[s];
            return (
              <GridItem key={s} span={4}>
                <FigureTile
                  label={plural[s]}
                  value={String(view.counts[s])}
                  isFullHeight
                  to={`/virtlens-health?severity=${s}`}
                  icon={
                    <Icon status={STATUS[s]} size="lg">
                      <SeverityIcon />
                    </Icon>
                  }
                />
              </GridItem>
            );
          })}
        </Grid>
      </CardBody>
      <CardBody>
        {view.top.length > 0 ? (
          <List isPlain aria-label={t('Most urgent findings')}>
            {view.top.map((f) => (
              <FindingItem key={f.id} finding={f} />
            ))}
          </List>
        ) : (
          <Content component="p">{view.notices === 0 ? t('No findings. Every check ran.') : t('No findings among the checks that ran.')}</Content>
        )}
      </CardBody>
      <CardFooter>
        <Flex justifyContent={{ default: 'justifyContentSpaceBetween' }} gap={{ default: 'gapMd' }}>
          <FlexItem>
            {view.notices > 0 && <RouterLink to="/virtlens-health">{t('Checks that could not run: {{number}}', { number: view.notices })}</RouterLink>}
          </FlexItem>
          <FlexItem>
            <RouterLink to="/virtlens" icon={<ArrowRightIcon />}>
              {t('Open VirtLens')}
            </RouterLink>
          </FlexItem>
        </Flex>
      </CardFooter>
    </>
  );
};

/** The findings card of the VirtLens tab of the console's overview. Not drawn at all for a user who may read no findings. */
const FindingsCard: FunctionComponent = () => {
  const { t } = useTranslation('plugin__virtlens');
  const view = useFindingsView();
  if (view?.kind === 'hidden') return null;
  return (
    <Card isCompact>
      <CardTitle component="h2">{t('VirtLens findings')}</CardTitle>
      {view === null && (
        <CardBody>
          <Spinner size="lg" aria-label={t('Loading')} />
        </CardBody>
      )}
      {view?.kind === 'ready' && <Ready view={view} />}
      {view?.kind === 'notKnown' && (
        <CardBody>
          <Alert variant="info" isInline isPlain component="h3" title={t('Findings are not known')}>
            {view.reason}
          </Alert>
        </CardBody>
      )}
      {view?.kind === 'unreachable' && (
        <CardBody>
          <Alert variant="info" isInline isPlain component="h3" title={t('VirtLens is not reachable')}>
            {t('Findings are not known until it answers.')}
          </Alert>
        </CardBody>
      )}
    </Card>
  );
};

export default FindingsCard;
