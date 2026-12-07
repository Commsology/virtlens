import { Tag } from '@carbon/react';

const LABELS: Record<string, { text: string; type: 'green' | 'gray' | 'warm-gray' | 'red' }> = {
  ok: { text: 'Read', type: 'green' },
  not_signed_in: { text: 'Not signed in', type: 'gray' },
  slow: { text: 'Did not answer', type: 'warm-gray' },
  unreachable: { text: 'Unreachable', type: 'red' },
};

/** The state of one cluster in a view of several, with the reason when it is not read. */
export default function ClusterStateTag({ state, message }: { state: string; message?: string }) {
  const label = LABELS[state] ?? { text: state, type: 'gray' as const };
  return (
    <>
      <Tag type={label.type} size="md">
        {label.text}
      </Tag>
      {message && <span className="vl-across-reason">{message}</span>}
    </>
  );
}
