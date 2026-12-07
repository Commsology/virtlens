import { Tag } from '@carbon/react';
import { CheckmarkFilled, ErrorFilled, WarningAltFilled } from '@carbon/icons-react';
import type { Status } from '../api/status';

const LOOK = {
  connected: { words: 'connected', type: 'green', icon: CheckmarkFilled },
  no_data: { words: 'no data', type: 'cool-gray', icon: WarningAltFilled },
  unreachable: { words: 'unreachable', type: 'red', icon: ErrorFilled },
} as const;

/**
 * The header's indicator for Prometheus: connected, no data or unreachable. The
 * state is in words as well as colour, and the reason follows when there is one.
 * Nothing is shown when the server reads no metrics (demo mode).
 */
export default function PrometheusStatus({ metrics }: { metrics: Status['metrics'] }) {
  if (!metrics) return null;
  const look = LOOK[metrics.state];
  return (
    <span className="vl-cluster" data-testid="prometheus-status">
      <Tag size="sm" type={look.type} renderIcon={look.icon} title={metrics.reason}>
        Metrics<span className="vl-header-words">: {look.words}</span>
      </Tag>
      {metrics.reason && <span className="cds--visually-hidden"> {metrics.reason}</span>}
    </span>
  );
}
