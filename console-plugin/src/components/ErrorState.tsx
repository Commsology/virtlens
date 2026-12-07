import type { FunctionComponent } from 'react';
import { useTranslation } from 'react-i18next';
import { Button, EmptyState, EmptyStateBody, EmptyStateFooter, EmptyStateActions } from '@patternfly/react-core';

interface Props {
  error: Error;
  /** What a 404 means for the thing the tab shows. */
  notFound?: string;
  /** The part of the tab that failed, named in its heading: Activity: VirtLens did not answer. */
  section?: string;
  /** What to say, for a part that needs data from elsewhere, when VirtLens did not answer or could not read: Metrics are not available. */
  unavailable?: string;
  /** The level of the heading, one below the section's. */
  headingLevel?: 'h3' | 'h4';
}

/**
 * Why the tab, or a part of it, shows nothing: the answer's status names the reason and the body is
 * the back end's own sentence (or a plain one when there was none). It is never shown as no data.
 */
const ErrorState: FunctionComponent<Props> = ({ error, notFound, section, unavailable, headingLevel = 'h3' }) => {
  const { t } = useTranslation('plugin__virtlens');
  const status = (error as { status?: number }).status ?? 0;
  const named: Record<number, string> = {
    0: t('VirtLens did not answer'),
    401: t('Your sign-in ended'),
    403: t('You may not read this'),
    404: notFound ?? t('VirtLens has nothing by that name that you may read'),
    502: t('VirtLens could not read the cluster'),
    503: t('VirtLens has not finished its first read'),
  };
  const noAnswer = status === 0 || status === 502 || status === 503;
  const reason = (noAnswer && unavailable) || named[status] || t('VirtLens could not answer');
  const heading = section ? t('{{section}}: {{reason}}', { section, reason }) : reason;
  return (
    <EmptyState titleText={heading} headingLevel={headingLevel} status="danger" variant="sm">
      <EmptyStateBody>{error.message}</EmptyStateBody>
      {status === 401 && (
        <EmptyStateFooter>
          <EmptyStateActions>
            <Button variant="primary" onClick={() => window.location.reload()}>
              {t('Sign in')}
            </Button>
          </EmptyStateActions>
        </EmptyStateFooter>
      )}
    </EmptyState>
  );
};

export default ErrorState;
