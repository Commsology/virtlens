import { useEffect } from 'react';
import type { SetFeatureFlag } from '@openshift-console/dynamic-plugin-sdk';
import { findingsStore } from './findingsStore';

/** The console feature flag that shows the VirtLens tab of the overview and the card on it. */
export const FINDINGS_FLAG = 'VIRTLENS_FINDINGS';

/**
 * A flag provider the console runs as a hook for as long as it is open. It sets the flag on unless
 * the caller may read no findings, from the same shared read the card uses, so the tab appears when
 * findings become readable and goes when they stop being. An unreachable back end leaves it on, so
 * the card can say so rather than the tab vanishing.
 */
export function useFindingsFlag(setFlag: SetFeatureFlag): void {
  useEffect(
    () =>
      findingsStore.subscribe((view) => {
        setFlag(FINDINGS_FLAG, view.kind !== 'hidden');
      }),
    [setFlag],
  );
}
