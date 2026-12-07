import { consoleFetchJSON } from '@openshift-console/dynamic-plugin-sdk';
import extensions from '../console-extensions.json';
import pkg from '../package.json';
import { act, render } from '@testing-library/react';
import { FINDINGS_FLAG, useFindingsFlag } from './findingsFlag';
import { POLL_MS } from './findingsStore';
import { noFindings, recordedHealth } from './testHealth';

const fetchJSON = jest.mocked(consoleFetchJSON);

type Extension = { type: string; properties: Record<string, unknown>; flags?: { required?: string[]; disallowed?: string[] } };
const list = extensions as Extension[];

describe('the findings card in console-extensions.json', () => {
  const tab = list.find((e) => e.type === 'console.dashboards/tab');
  const card = list.find((e) => e.type === 'console.dashboards/card' && (e.properties.component as { $codeRef: string }).$codeRef === 'FindingsCard');
  const flag = list.find((e) => e.type === 'console.flag/hookProvider');

  it('adds a VirtLens tab to the Home overview and puts the card on it: the 4.21 Cluster tab takes no plugin cards', () => {
    expect(tab?.properties.navSection).toBe('home');
    expect(String(tab?.properties.title)).toMatch(/^%plugin__virtlens~.+%$/);
    expect(card?.properties.tab).toBe(tab?.properties.id);
    expect(['LEFT', 'RIGHT', 'MAIN']).toContain(card?.properties.position);
  });

  it('points the card at an exposed module', () => {
    const ref = (card?.properties.component as { $codeRef: string }).$codeRef;
    expect(Object.keys(pkg.consolePlugin.exposedModules)).toContain(ref.split('.')[0]);
  });

  it('shows the tab and the card only while the findings flag is set', () => {
    expect(tab?.flags?.required).toEqual([FINDINGS_FLAG]);
    expect(card?.flags?.required).toEqual([FINDINGS_FLAG]);
  });

  it('puts the estate card on the left, the findings in the middle and the reports on the right, as the Cluster tab lays out its cards', () => {
    const cards = list.filter((e) => e.type === 'console.dashboards/card');
    const at = Object.fromEntries(cards.map((c) => [(c.properties.component as { $codeRef: string }).$codeRef, c.properties.position]));
    expect(at).toEqual({ EstateCard: 'LEFT', FindingsCard: 'MAIN', ReportsCard: 'RIGHT' });
    for (const c of cards) {
      expect(c.properties.tab).toBe(tab?.properties.id);
      expect(c.flags?.required).toEqual([FINDINGS_FLAG]);
      expect(Object.keys(pkg.consolePlugin.exposedModules)).toContain((c.properties.component as { $codeRef: string }).$codeRef);
    }
  });

  it('sets the flag from a hook in an exposed module, which the console runs again and again', () => {
    const ref = (flag?.properties.handler as { $codeRef: string }).$codeRef;
    expect(Object.keys(pkg.consolePlugin.exposedModules)).toContain(ref.split('.')[0]);
  });
});

describe('the findings flag', () => {
  const Probe = ({ set }: { set: (flag: string, on: boolean) => void }) => {
    useFindingsFlag(set);
    return null;
  };
  const flagCalls = (set: jest.Mock) => set.mock.calls.map(([, on]) => on);

  beforeEach(() => {
    jest.useFakeTimers();
    Object.defineProperty(document, 'hidden', { configurable: true, value: false });
  });
  afterEach(() => {
    jest.useRealTimers();
    Reflect.deleteProperty(document, 'hidden');
  });

  function mount(answers: (() => Promise<unknown>)[]) {
    let n = 0;
    fetchJSON.mockReset();
    fetchJSON.mockImplementation(((url: string) => {
      if (String(url).endsWith('/api/v1/status')) return Promise.resolve({ scope: { fullRead: true, namespaces: [] } });
      return answers[Math.min(n++, answers.length - 1)]();
    }) as never);
    const set = jest.fn();
    const view = render(<Probe set={set} />);
    return { set, ...view };
  }
  const advance = (ms: number) => act(async () => void (await jest.advanceTimersByTimeAsync(ms)));
  const refused = () => Promise.reject({ response: { status: 403 }, json: { error: 'no' } });

  it('sets nothing before there is an answer', () => {
    const { set } = mount([() => new Promise(() => undefined)]);
    expect(set).not.toHaveBeenCalled();
  });

  it('is set when findings can be read', async () => {
    const { set } = mount([() => Promise.resolve(recordedHealth)]);
    await advance(0);
    expect(set).toHaveBeenLastCalledWith(FINDINGS_FLAG, true);
  });

  it('is set when the back end cannot be reached, so the card can say so instead of the tab vanishing', async () => {
    const { set } = mount([() => Promise.reject(new TypeError('Failed to fetch'))]);
    await advance(0);
    expect(set).toHaveBeenLastCalledWith(FINDINGS_FLAG, true);
  });

  it('is not set when the user may not read findings', async () => {
    const { set } = mount([refused]);
    await advance(0);
    expect(set).toHaveBeenLastCalledWith(FINDINGS_FLAG, false);
  });

  it('is not set when there is nothing the user can read', async () => {
    fetchJSON.mockReset();
    fetchJSON.mockImplementation(((url: string) =>
      Promise.resolve(String(url).endsWith('/api/v1/status') ? { scope: { fullRead: false, namespaces: [] } } : noFindings())) as never);
    const set = jest.fn();
    render(<Probe set={set} />);
    await advance(0);
    expect(set).toHaveBeenLastCalledWith(FINDINGS_FLAG, false);
  });

  it('turns on when the right is given after the console loaded, and off when it is taken away, without a reload', async () => {
    const { set } = mount([refused, () => Promise.resolve(recordedHealth), () => Promise.resolve(recordedHealth), refused]);
    await advance(0);
    await advance(POLL_MS);
    await advance(POLL_MS);
    await advance(POLL_MS);
    expect(flagCalls(set).filter((on, i, all) => i === 0 || on !== all[i - 1])).toEqual([false, true, false]);
  });

  it('asks no more often than the card does', async () => {
    mount([() => Promise.resolve(recordedHealth)]);
    await advance(POLL_MS * 2);
    const calls = fetchJSON.mock.calls.filter(([u]) => String(u).endsWith('/api/v1/health')).length;
    expect(calls).toBe(3);
  });
});
