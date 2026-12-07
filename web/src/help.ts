import type { NavItem } from './nav';

/** What decides which manual page the Help link of the page on screen opens. */
export interface HelpPageState {
  /** The sign-in page is what shows: nobody is signed in, or the cluster on screen has no session. */
  signedOut: boolean;
  /** A page of one VM is open. */
  vm: boolean;
  /** The page of one node or storage class is open; it is helped by the page of its table. */
  object?: boolean;
  /** All clusters are on screen (a server of several). */
  allClusters: boolean;
  /** A session exists (on a server of several, at least one cluster is signed in). */
  hasSession: boolean;
  /** The side navigation item the address names. */
  item: Pick<NavItem, 'id' | 'table' | 'health' | 'report'>;
}

/**
 * The id of the page on screen in the list the back end publishes (api/v1/help, "pages"). It follows the same
 * choices App makes between its views, so it names the view that shows. Which manual page an id has is the
 * back end's to say; this only says which page it is.
 */
export function helpPageId(s: HelpPageState): string {
  if (s.signedOut || (s.allClusters && !s.hasSession)) return 'sign-in';
  if (s.allClusters && (s.vm || s.object || !(s.item.table || s.item.health || s.item.report))) return 'cluster-overview';
  if (s.vm) return 'vm-page';
  if (s.object) return 'object-page';
  return s.item.id;
}
