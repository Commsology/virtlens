import {
  Button,
  Form,
  InlineNotification,
  PasswordInput,
  RadioButton,
  RadioButtonGroup,
  Select,
  SelectItem,
  Stack,
  TextArea,
  TextInput,
} from '@carbon/react';
import { useState, type FormEvent } from 'react';
import { api } from '../api/client';
import type { Session } from '../api/session';
import type { components } from '../api/schema';

type Contexts = components['schemas']['KubeconfigContexts'];
type Method = 'token' | 'kubeconfig';

const UNREACHABLE = 'VirtLens could not be reached. Check that it is running and try again.';

function errorText(error: unknown, status: number): string {
  if (error && typeof error === 'object' && 'error' in error && typeof error.error === 'string') return error.error;
  return `Sign-in failed (HTTP ${status}).`;
}

/** Every POST needs the CSRF token the server hands out first. */
async function csrfToken(): Promise<string> {
  const res = await api.GET('/api/v1/login');
  if (!res.data) throw new Error(errorText(res.error, res.response.status));
  return res.data.csrfToken;
}

interface LoginProps {
  onSignedIn: (session: Session, cluster?: string) => void;
  /** On a server of several clusters: the names to choose from, and the one to start on. */
  clusters?: string[];
  cluster?: string;
}

export default function LoginPage({ onSignedIn, clusters, cluster: startOn }: LoginProps) {
  const [chosen, setChosen] = useState(startOn ?? clusters?.[0] ?? '');
  const several = clusters !== undefined;
  const [method, setMethod] = useState<Method>('token');
  const [apiUrl, setApiUrl] = useState('');
  const [token, setToken] = useState('');
  const [caCertificate, setCaCertificate] = useState('');
  const [kubeconfig, setKubeconfig] = useState('');
  const [readText, setReadText] = useState('');
  const [contexts, setContexts] = useState<Contexts | null>(null);
  const [context, setContext] = useState('');
  const [error, setError] = useState<string | null>(null);
  const [busy, setBusy] = useState(false);

  const usable = contexts?.contexts.filter((c) => !c.refused) ?? [];
  const refused = contexts?.contexts.filter((c) => c.refused) ?? [];

  const guard = async (work: () => Promise<void>) => {
    setBusy(true);
    setError(null);
    try {
      await work();
    } catch (err) {
      setError(err instanceof TypeError ? UNREACHABLE : err instanceof Error ? err.message : UNREACHABLE);
    } finally {
      setBusy(false);
    }
  };

  const readContexts = () => {
    if (kubeconfig.trim() === '' || kubeconfig === readText) return;
    setReadText(kubeconfig);
    setContexts(null);
    void guard(async () => {
      const csrf = await csrfToken();
      const res = await api.POST('/api/v1/login/contexts', { params: { header: { 'X-CSRF-Token': csrf } }, body: { kubeconfig } });
      if (!res.data) throw new Error(errorText(res.error, res.response.status));
      setContexts(res.data);
      const current = res.data.contexts.find((c) => c.name === res.data.current && !c.refused);
      setContext(current?.name ?? res.data.contexts.find((c) => !c.refused)?.name ?? '');
    });
  };

  const submit = (e: FormEvent) => {
    e.preventDefault();
    void guard(async () => {
      const csrf = await csrfToken();
      const res = await api.POST('/api/v1/login', {
        params: { header: { 'X-CSRF-Token': csrf } },
        body: several
          ? { cluster: chosen, ...(method === 'token' ? { token } : { kubeconfig, context }) }
          : method === 'token'
            ? { apiUrl, token, ...(caCertificate.trim() && { caCertificate }) }
            : { kubeconfig, context },
      });
      if (!res.data) throw new Error(errorText(res.error, res.response.status));
      onSignedIn(res.data, several ? chosen : undefined);
    });
  };

  const ready = method === 'token' ? (several || apiUrl.trim() !== '') && token.trim() !== '' : context !== '';

  return (
    <div className="vl-login">
      <h1>Sign in to VirtLens</h1>
      <p className="vl-login-intro">
        VirtLens reads the cluster with your own rights, so you see what you could see with oc. It never changes anything.
        {several && ' You sign in to each cluster on its own, with your own token for that cluster.'}
      </p>
      <Form onSubmit={submit}>
        <Stack gap={6}>
          {several && (
            <Select id="login-cluster" labelText="Cluster" value={chosen} onChange={(e) => setChosen(e.target.value)}>
              {clusters.map((name) => (
                <SelectItem key={name} value={name} text={name} />
              ))}
            </Select>
          )}
          <RadioButtonGroup
            legendText="Sign in with"
            name="method"
            orientation="horizontal"
            valueSelected={method}
            onChange={(value) => {
              setMethod(value as Method);
              setError(null);
            }}
          >
            <RadioButton id="method-token" labelText="API token" value="token" />
            <RadioButton id="method-kubeconfig" labelText="Kubeconfig" value="kubeconfig" />
          </RadioButtonGroup>

          {method === 'token' ? (
            <>
              {!several && (
                <TextInput
                  id="login-api"
                  labelText="API address"
                  helperText="For example https://api.example.com:6443"
                  autoComplete="off"
                  value={apiUrl}
                  onChange={(e) => setApiUrl(e.target.value)}
                />
              )}
              <PasswordInput
                id="login-token"
                labelText="Token"
                helperText="On a machine signed in with oc, run: oc whoami -t"
                autoComplete="off"
                value={token}
                onChange={(e) => setToken(e.target.value)}
              />
              {!several && (
                <TextArea
                  id="login-ca"
                  labelText="Cluster CA certificate (optional)"
                  helperText="Paste it if the cluster's certificate is not signed by a public authority."
                  rows={4}
                  value={caCertificate}
                  onChange={(e) => setCaCertificate(e.target.value)}
                />
              )}
            </>
          ) : (
            <>
              <TextArea
                id="login-kubeconfig"
                labelText="Paste your kubeconfig"
                helperText="It is read in memory and never saved. Contexts that sign in with a plugin are not accepted; use a token or a client certificate."
                rows={8}
                value={kubeconfig}
                onChange={(e) => setKubeconfig(e.target.value)}
                onBlur={readContexts}
              />
              {usable.length > 0 && (
                <Select id="login-context" labelText="Context" value={context} onChange={(e) => setContext(e.target.value)}>
                  {usable.map((c) => (
                    <SelectItem key={c.name} value={c.name} text={`${c.name} (${c.cluster})`} />
                  ))}
                </Select>
              )}
              {refused.length > 0 && (
                <InlineNotification
                  kind="warning"
                  lowContrast
                  hideCloseButton
                  title={usable.length > 0 ? 'Some contexts are left out' : 'No context can be used'}
                  subtitle=""
                >
                  <ul className="vl-login-refused">
                    {refused.map((c) => (
                      <li key={c.name}>
                        <strong>{c.name}</strong>: {c.refused}
                      </li>
                    ))}
                  </ul>
                </InlineNotification>
              )}
            </>
          )}

          {error && <InlineNotification kind="error" lowContrast hideCloseButton role="alert" title="Could not sign in" subtitle={error} />}
          <Button type="submit" disabled={busy || !ready}>
            Sign in
          </Button>
        </Stack>
      </Form>
    </div>
  );
}
