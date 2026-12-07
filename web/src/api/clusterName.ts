import type { components } from './schema';

type Session = components['schemas']['Session'];
type Status = components['schemas']['Status'];

/** Shown where a cluster's name goes when the cluster gave none. An address is never put in its place. */
export const NAME_NOT_KNOWN = 'Cluster name not known';

/** Shown where the name goes while the first read of the cluster is still to come, when it may yet give one. */
export const NAME_LOADING = 'Loading';

export interface ClusterShown {
  name: string;
  /** Secondary text: the API address, when the server gave one. */
  address?: string;
}

/**
 * How the one cluster of a single-cluster server is shown: by the name the session gives, or else the name the
 * status gives once the cluster has been read, or else the words that the name is not known. While the status
 * has not answered (statusAnswered is false) or says nothing has been read yet, the name may still come, so the
 * words are that it is loading, never that it is not known. The address, when the server gives one, is kept
 * apart as secondary text.
 */
export function clusterShown(
  cluster: Session['cluster'],
  status: Partial<Pick<Status, 'cluster' | 'state'>> | null,
  statusAnswered: boolean,
): ClusterShown {
  const waiting = !statusAnswered || status?.state === 'loading';
  const name = cluster.name || status?.cluster?.name || (waiting ? NAME_LOADING : NAME_NOT_KNOWN);
  return cluster.address ? { name, address: cluster.address } : { name };
}
