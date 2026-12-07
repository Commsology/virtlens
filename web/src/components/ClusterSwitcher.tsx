import { Select, SelectItem } from '@carbon/react';
import { ALL_CLUSTERS } from '../api/cluster';

export interface ClusterChoice {
  name: string;
  signedIn: boolean;
}

/**
 * The cluster the page is looking at, or all of them. A cluster the person is not
 * signed in to is still listed, marked, because choosing it opens its sign-in.
 */
export default function ClusterSwitcher({ clusters, value, onChange }: { clusters: ClusterChoice[]; value: string; onChange: (name: string) => void }) {
  return (
    <div className="vl-cluster-switcher">
      <Select id="cluster-switcher" inline size="sm" labelText="Switch cluster" value={value} onChange={(e) => onChange(e.target.value)}>
        {clusters.map((c) => (
          <SelectItem key={c.name} value={c.name} text={c.signedIn ? c.name : `${c.name} (not signed in)`} />
        ))}
        {clusters.length > 1 && <SelectItem value={ALL_CLUSTERS} text="All clusters" />}
      </Select>
    </div>
  );
}
