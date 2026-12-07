import {
  Button,
  CodeSnippet,
  ComposedModal,
  InlineLoading,
  InlineNotification,
  ModalBody,
  ModalFooter,
  ModalHeader,
  RadioButton,
  RadioButtonGroup,
  TextInput,
} from '@carbon/react';
import { useState } from 'react';
import { CheckupProblems, preflightCheckup, runCheckup, type CheckupPreflight, type CheckupRequest } from '../api/checkups';

interface Props {
  open: boolean;
  csrfToken: string;
  onClose: () => void;
  onStarted: (runId: string) => void;
}

type Kind = 'network-latency' | 'storage';
type Fields = Record<string, string>;

const NUMBERS = ['timeoutMinutes', 'sampleDurationSeconds', 'maxDesiredLatencyMilliseconds'];

const INPUTS: { key: string; label: string; help: string; kinds: Kind[] }[] = [
  { key: 'namespace', label: 'Namespace', help: 'Where the checkup runs. It must be a namespace you can read, and not a platform namespace.', kinds: ['network-latency', 'storage'] },
  { key: 'networkAttachmentDefinition', label: 'Network attachment definition', help: 'The network the two VMs are attached to. It must be in the namespace.', kinds: ['network-latency'] },
  { key: 'sampleDurationSeconds', label: 'Sample duration (seconds)', help: 'How long to measure, up to 300. Empty: 5.', kinds: ['network-latency'] },
  { key: 'maxDesiredLatencyMilliseconds', label: 'Greatest latency to accept (milliseconds)', help: 'The checkup fails when the greatest latency is above this. Empty: no limit.', kinds: ['network-latency'] },
  { key: 'sourceNode', label: 'Source node', help: 'Name both nodes or neither. Empty: the checkup picks two different nodes.', kinds: ['network-latency'] },
  { key: 'targetNode', label: 'Target node', help: 'The other end of the measurement.', kinds: ['network-latency'] },
  { key: 'storageClass', label: 'Storage class', help: 'A storage class you can read. Empty: the cluster default.', kinds: ['storage'] },
  { key: 'timeoutMinutes', label: 'Timeout (minutes)', help: 'How long the checkup may run. Empty: 5 for network latency, 10 for storage.', kinds: ['network-latency', 'storage'] },
];

/** The form's text as the request: only what was filled in, numbers as numbers. The server checks every value. */
function requestOf(kind: Kind, f: Fields): { req: CheckupRequest; bad: Record<string, string> } {
  const req: Record<string, unknown> = { kind };
  const bad: Record<string, string> = {};
  for (const i of INPUTS.filter((i) => i.kinds.includes(kind))) {
    const v = (f[i.key] ?? '').trim();
    if (v === '') continue;
    if (NUMBERS.includes(i.key)) {
      if (!/^\d+$/.test(v)) bad[i.key] = 'Use a whole number.';
      else req[i.key] = Number(v);
    } else req[i.key] = v;
  }
  return { req: req as unknown as CheckupRequest, bad };
}

/**
 * Run a checkup in two steps: the form, which the server checks and answers with what would be made and a
 * confirmation; then the confirmation, which a person gives by typing the namespace. Nothing is made until the second
 * step, and the server checks everything again. Shown only when the server was started with --enable-checkups.
 */
export default function CheckupDialog({ open, ...rest }: Props) {
  // Closed, nothing is rendered: a hidden dialog would still answer page queries.
  if (!open) return null;
  return <Dialog {...rest} />;
}

function Dialog({ csrfToken, onClose, onStarted }: Omit<Props, 'open'>) {
  const [kind, setKind] = useState<Kind>('network-latency');
  const [fields, setFields] = useState<Fields>({});
  const [problems, setProblems] = useState<Record<string, string>>({});
  const [error, setError] = useState<string | null>(null);
  const [busy, setBusy] = useState(false);
  const [plan, setPlan] = useState<{ pre: CheckupPreflight; req: CheckupRequest } | null>(null);
  const [typed, setTyped] = useState('');
  const [started, setStarted] = useState<string | null>(null);

  const review = async () => {
    if (busy) return;
    const { req, bad } = requestOf(kind, fields);
    setProblems(bad);
    setError(null);
    if (Object.keys(bad).length > 0) return;
    setBusy(true);
    try {
      setPlan({ pre: await preflightCheckup(req, csrfToken), req });
      setTyped('');
    } catch (err) {
      if (err instanceof CheckupProblems && err.problems.length > 0) {
        const byField: Record<string, string> = {};
        for (const p of err.problems) byField[p.field] = byField[p.field] ? `${byField[p.field]} ${p.message}` : p.message;
        setProblems(byField);
      } else setError(err instanceof Error ? err.message : 'The checkup could not be checked.');
    } finally {
      setBusy(false);
    }
  };

  const confirmed = plan !== null && typed === plan.pre.confirmNamespace;
  const missing = plan?.pre.permissions.anyMissing ?? false;

  const run = async () => {
    if (busy || !plan || !confirmed || missing) return;
    setBusy(true);
    setError(null);
    try {
      const out = await runCheckup(plan.req, typed, plan.pre.confirmToken, csrfToken);
      setStarted(out.runId);
      onStarted(out.runId);
    } catch (err) {
      setError(err instanceof Error ? err.message : 'The checkup could not be started.');
    } finally {
      setBusy(false);
    }
  };

  const enter = (action: () => void) => (e: React.KeyboardEvent) => {
    if (e.key === 'Enter' && (e.target as HTMLElement).tagName === 'INPUT' && (e.target as HTMLInputElement).type !== 'radio') {
      e.preventDefault();
      action();
    }
  };

  return (
    <ComposedModal open onClose={onClose} size="md" aria-label="Run a checkup" preventCloseOnClickOutside selectorPrimaryFocus={plan ? '#checkup-confirm' : '#checkup-namespace'}>
      <ModalHeader title={started ? 'Checkup started' : plan ? 'Confirm the checkup' : 'Run a checkup'} label="Checkups" />
      <ModalBody hasForm>
        {started ? (
          <InlineNotification
            kind="success"
            lowContrast
            hideCloseButton
            title="Started."
            subtitle={`Run ${started} is starting in ${plan?.pre.plan.namespace}. Its result appears in the Checkups table; it shows Starting, then Running, and is Succeeded or Failed only when the checkup itself says so.`}
          />
        ) : plan ? (
          <div onKeyDown={enter(run)}>
            <p className="cds--type-body-02">
              Namespace <strong>{plan.pre.plan.namespace}</strong>: the {plan.pre.plan.title.toLowerCase()} checkup, for up to {plan.pre.plan.timeoutMinutes} minutes.
            </p>
            <ul className="vl-checkup-list" aria-label="What this does">
              {plan.pre.plan.notes.map((n) => (
                <li key={n}>{n}</li>
              ))}
            </ul>
            <h3 className="cds--type-productive-heading-02">Objects VirtLens will make</h3>
            <ul className="vl-checkup-list">
              {plan.pre.plan.objects.map((o) => (
                <li key={o.kind}>
                  <strong>{o.kind}</strong> <code>{o.name}</code>, which {o.purpose}.
                </li>
              ))}
            </ul>
            <p className="cds--type-body-01">
              The Job runs this image: <code>{plan.pre.plan.image}</code>
            </p>
            <h3 className="cds--type-productive-heading-02">What the checkup runs with</h3>
            <ul className="vl-checkup-list">
              {plan.pre.permissions.objects.map((o) => (
                <li key={`${o.kind}/${o.name}`}>
                  {o.kind} <code>{o.name}</code>: {o.state}
                  {o.detail ? ` (${o.detail})` : ''}
                </li>
              ))}
            </ul>
            {missing ? (
              <>
                <InlineNotification
                  kind="warning"
                  lowContrast
                  hideCloseButton
                  title="The checkup cannot run here yet."
                  subtitle="The namespace lacks what it runs with. VirtLens never makes a service account, roles or role bindings, because that would give rights your own account may not hold. Apply this, or ask an administrator to, then review again."
                />
                <CodeSnippet type="multi" feedback="Copied" wrapText>
                  {plan.pre.permissions.yaml}
                </CodeSnippet>
              </>
            ) : (
              <TextInput
                id="checkup-confirm"
                labelText="Type the namespace name to confirm"
                helperText={`Type ${plan.pre.confirmNamespace} exactly.`}
                value={typed}
                autoComplete="off"
                onChange={(e) => setTyped(e.target.value)}
              />
            )}
          </div>
        ) : (
          <div onKeyDown={enter(review)}>
            <RadioButtonGroup legendText="Checkup" name="checkup-kind" orientation="vertical" valueSelected={kind} onChange={(v) => { setKind(v as Kind); setProblems({}); }}>
              <RadioButton id="checkup-kind-network-latency" labelText="Network latency" value="network-latency" />
              <RadioButton id="checkup-kind-storage" labelText="Storage" value="storage" />
            </RadioButtonGroup>
            {INPUTS.filter((i) => i.kinds.includes(kind)).map((i) => (
              <TextInput
                key={i.key}
                id={i.key === 'namespace' ? 'checkup-namespace' : `checkup-${i.key}`}
                labelText={i.label}
                helperText={i.help}
                value={fields[i.key] ?? ''}
                invalid={Boolean(problems[i.key])}
                invalidText={problems[i.key]}
                autoComplete="off"
                onChange={(e) => setFields({ ...fields, [i.key]: e.target.value })}
              />
            ))}
          </div>
        )}
        {error && <InlineNotification kind="error" lowContrast hideCloseButton title="Not done." subtitle={error} />}
      </ModalBody>
      <ModalFooter>
        {started ? (
          <Button kind="primary" onClick={onClose}>
            Close
          </Button>
        ) : (
          <>
            <Button kind="secondary" onClick={plan ? () => setPlan(null) : onClose}>
              {plan ? 'Back' : 'Cancel'}
            </Button>
            {busy ? (
              <InlineLoading description={plan ? 'Starting' : 'Checking'} />
            ) : plan ? (
              !missing && (
                <Button kind="primary" disabled={!confirmed} onClick={run}>
                  Run checkup
                </Button>
              )
            ) : (
              <Button kind="primary" onClick={review}>
                Review the checkup
              </Button>
            )}
          </>
        )}
      </ModalFooter>
    </ComposedModal>
  );
}
