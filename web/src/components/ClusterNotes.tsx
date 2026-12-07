import { Button, InlineNotification } from '@carbon/react';
import type { TableRows } from '../api/client';

type Note = NonNullable<TableRows['clusters']>[number];

const WHY: Record<string, string> = {
  not_signed_in: 'not signed in',
  slow: 'did not answer in time',
  unreachable: 'could not be read',
  refused: 'your rights do not allow this table',
  not_installed: 'does not have this table',
};

/**
 * Which clusters are not in an all-clusters table, and why, so a table that is missing
 * a cluster never reads as complete. A cluster that is not signed in offers its sign-in.
 */
export default function ClusterNotes({ clusters, onSignIn }: { clusters: Note[]; onSignIn: (name: string) => void }) {
  const left = clusters.filter((c) => c.state !== 'ok');
  if (left.length === 0) return null;
  const signIn = left.filter((c) => c.state === 'not_signed_in');
  return (
    <div className="vl-cluster-notes">
      <InlineNotification kind="warning" lowContrast hideCloseButton title="Not every cluster is in this table" subtitle="">
        <ul>
          {left.map((c) => (
            <li key={c.name}>{`${c.name}: ${WHY[c.state] ?? c.state}. ${c.message ?? ''}`}</li>
          ))}
        </ul>
      </InlineNotification>
      {signIn.length > 0 && (
        <div className="vl-cluster-notes-actions">
          {signIn.map((c) => (
            <Button key={c.name} kind="tertiary" size="sm" onClick={() => onSignIn(c.name)}>
              {`Sign in to ${c.name}`}
            </Button>
          ))}
        </div>
      )}
    </div>
  );
}
