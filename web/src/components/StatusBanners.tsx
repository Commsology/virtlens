import { ActionableNotification, InlineNotification } from '@carbon/react';
import { useState } from 'react';
import type { Status } from '../api/status';
import PageNotice from './PageNotice';

const dismissKey = (cluster: string) => `virtlens.dismiss.kubevirt.${cluster}`;

function wasDismissed(cluster: string): boolean {
  try {
    return localStorage.getItem(dismissKey(cluster)) !== null;
  } catch {
    return false;
  }
}

function remember(cluster: string): void {
  try {
    localStorage.setItem(dismissKey(cluster), '1');
  } catch {
    // Storage can be blocked; the notice is gone until the page is reloaded.
  }
}

/**
 * What the status says about the data: older than it should be, KubeVirt
 * missing (dismissible, remembered per cluster), and every read the cluster
 * refused with the one role that would allow it. Mount with key={cluster}.
 */
export default function StatusBanners({ status, cluster }: { status: Status | null; cluster: string }) {
  const [dismissed, setDismissed] = useState(() => wasDismissed(cluster));
  if (!status) return null;
  const noKubeVirt = status.kubevirtInstalled === false && !dismissed;
  return (
    <div className="vl-banners">
      {status.stale && (
        <InlineNotification
          kind="warning"
          lowContrast
          hideCloseButton
          title="Showing older data"
          subtitle={status.error ?? 'The last refresh failed.'}
        />
      )}
      {status.update?.state === 'available' && (
        <ActionableNotification
          kind="info"
          lowContrast
          hideCloseButton
          inline
          title="A newer VirtLens is available"
          subtitle={`${status.update.latest} is out; this is ${status.update.current}.`}
          actionButtonLabel="Open the release page"
          onActionButtonClick={() => window.open(status.update.url, '_blank', 'noopener,noreferrer')}
        />
      )}
      {noKubeVirt && (
        <InlineNotification
          kind="info"
          lowContrast
          title="KubeVirt is not installed on this cluster"
          subtitle="VirtLens found no virtual machine resources, so the VM tables are empty for that reason. It does not mean the cluster has no workloads."
          onCloseButtonClick={() => {
            remember(cluster);
            setDismissed(true);
          }}
        />
      )}
      {status.refusals.length > 0 && (
        <PageNotice
          title="Some of the cluster could not be read"
          summary={`${status.refusals.length} ${status.refusals.length === 1 ? 'read was' : 'reads were'} refused, so some figures may be incomplete.`}
          details={status.refusals.map((r) => `Cannot ${r.verb} ${r.resource}${r.namespace ? ` in namespace ${r.namespace}` : ''}. ${r.role}`)}
        />
      )}
    </div>
  );
}
