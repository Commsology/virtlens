import { MAX_BACKOFF_MS, POLL_MS, createFindingsStore } from './findingsStore';
import type { FindingsView } from './findingsView';

const ready: FindingsView = { kind: 'ready', counts: { error: 1, warning: 0, info: 0 }, total: 1, notices: 0, top: [] };
const down: FindingsView = { kind: 'unreachable' };
const unknown: FindingsView = { kind: 'notKnown', reason: 'x' };

function setup(replies: (FindingsView | 'wait')[]) {
  let n = 0;
  const releases: ((v: FindingsView) => void)[] = [];
  const load = jest.fn(() => {
    const r = replies[Math.min(n++, replies.length - 1)];
    return r === 'wait' ? new Promise<FindingsView>((res) => releases.push(res)) : Promise.resolve(r);
  });
  return { load, releases, store: createFindingsStore(load) };
}

const advance = (ms: number) => jest.advanceTimersByTimeAsync(ms);
const setHidden = async (hidden: boolean) => {
  Object.defineProperty(document, 'hidden', { configurable: true, value: hidden });
  document.dispatchEvent(new Event('visibilitychange'));
  await advance(0);
};

beforeEach(() => {
  jest.useFakeTimers();
  Object.defineProperty(document, 'hidden', { configurable: true, value: false });
});
afterEach(() => {
  jest.useRealTimers();
  Reflect.deleteProperty(document, 'hidden');
});

describe('the findings store', () => {
  it('reads once for any number of subscribers and tells each of them the answer', async () => {
    const { store, load } = setup([ready]);
    const a = jest.fn();
    const b = jest.fn();
    store.subscribe(a);
    store.subscribe(b);
    await advance(0);
    expect(load).toHaveBeenCalledTimes(1);
    expect(a).toHaveBeenCalledWith(ready);
    expect(b).toHaveBeenCalledWith(ready);
    expect(store.current()).toBe(ready);
  });

  it('asks again a minute after each answer', async () => {
    const { store, load } = setup([ready]);
    store.subscribe(jest.fn());
    await advance(POLL_MS - 1);
    expect(load).toHaveBeenCalledTimes(1);
    await advance(1);
    expect(load).toHaveBeenCalledTimes(2);
  });

  it('doubles the wait while the back end keeps failing, up to five minutes, and starts again after a success', async () => {
    const { store, load } = setup([down, unknown, down, down, down, ready, ready]);
    store.subscribe(jest.fn());
    await advance(0);
    expect(load).toHaveBeenCalledTimes(1);
    const waits: number[] = [];
    for (let expected = 2; expected <= 6; expected++) {
      let waited = 0;
      while (load.mock.calls.length < expected) {
        await advance(1_000);
        waited += 1_000;
      }
      waits.push(waited);
    }
    expect(waits).toEqual([120_000, 240_000, 300_000, 300_000, 300_000]);
    expect(MAX_BACKOFF_MS).toBe(300_000);
    let after = 0;
    while (load.mock.calls.length < 7) {
      await advance(1_000);
      after += 1_000;
    }
    expect(after).toBe(POLL_MS);
  });

  it('does not slow down for a user the API refuses: that is an answer, not a failure', async () => {
    const hidden: FindingsView = { kind: 'hidden' };
    const { store, load } = setup([hidden]);
    store.subscribe(jest.fn());
    await advance(POLL_MS * 3);
    expect(load).toHaveBeenCalledTimes(4);
  });

  it('asks nothing while the tab is hidden, and once when it shows again after a minute', async () => {
    const { store, load } = setup([ready]);
    store.subscribe(jest.fn());
    await advance(0);
    await setHidden(true);
    await advance(POLL_MS * 5);
    expect(load).toHaveBeenCalledTimes(1);
    await setHidden(false);
    expect(load).toHaveBeenCalledTimes(2);
  });

  it('never has two reads in flight', async () => {
    const { store, load, releases } = setup(['wait', ready]);
    store.subscribe(jest.fn());
    await advance(POLL_MS * 3);
    expect(load).toHaveBeenCalledTimes(1);
    releases[0](ready);
    await advance(POLL_MS);
    expect(load).toHaveBeenCalledTimes(2);
  });

  it('stops, forgets the answer and leaves no timer when the last subscriber goes', async () => {
    const { store, load } = setup([ready]);
    const off = store.subscribe(jest.fn());
    await advance(0);
    off();
    expect(store.current()).toBeNull();
    expect(jest.getTimerCount()).toBe(0);
    await advance(POLL_MS * 3);
    expect(load).toHaveBeenCalledTimes(1);
  });

  it('keeps reading while one subscriber is left', async () => {
    const { store, load } = setup([ready]);
    const off = store.subscribe(jest.fn());
    store.subscribe(jest.fn());
    await advance(0);
    off();
    await advance(POLL_MS);
    expect(load).toHaveBeenCalledTimes(2);
  });

  it('tells nobody and sets no timer when the last subscriber goes during a read', async () => {
    const { store, releases } = setup(['wait']);
    const listener = jest.fn();
    const off = store.subscribe(listener);
    await advance(0);
    off();
    releases[0](ready);
    await advance(0);
    expect(listener).not.toHaveBeenCalled();
    expect(store.current()).toBeNull();
    expect(jest.getTimerCount()).toBe(0);
  });

  it('starts afresh for a subscriber who comes after the last one went during a read', async () => {
    const { store, load, releases } = setup(['wait', ready]);
    const off = store.subscribe(jest.fn());
    await advance(0);
    off();
    const listener = jest.fn();
    store.subscribe(listener);
    await advance(0);
    releases[0](down);
    await advance(0);
    expect(load).toHaveBeenCalledTimes(2);
    expect(listener).toHaveBeenCalledTimes(1);
    expect(listener).toHaveBeenCalledWith(ready);
  });
});
