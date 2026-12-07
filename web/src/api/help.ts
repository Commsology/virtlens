import { useEffect, useState } from 'react';
import type { components } from './schema';

export type Help = components['schemas']['Help'];
export type HelpEntry = components['schemas']['HelpEntry'];

/** The help map, as far as it has been read. A map that could not be read is not an error to show: the link goes to the contents. */
export type HelpState = { status: 'loading' } | { status: 'ready'; help: Help } | { status: 'failed' };

/** The address of the manual's contents, for when the help map cannot be read. */
export const MANUAL_CONTENTS: HelpEntry = { path: '/docs/', title: 'Manual contents' };

const isEntry = (e: unknown): e is HelpEntry => typeof (e as HelpEntry | null)?.path === 'string' && typeof (e as HelpEntry).title === 'string';
const isGroup = (g: unknown): boolean => typeof g === 'object' && g !== null && !Array.isArray(g) && Object.values(g).every(isEntry);

/** An answer that is not a help map (a proxy's page, another program's JSON) must not be taken for one. */
function isHelp(body: unknown): body is Help {
  const h = body as Help | null;
  return !!h && isEntry(h.contents) && isGroup(h.pages) && isGroup(h.tables) && isGroup(h.reports) && isGroup(h.pluginPages);
}

/** Reads the help map once. It needs no sign-in, so the sign-in page can use it. */
export function useHelp(): HelpState {
  const [state, setState] = useState<HelpState>({ status: 'loading' });
  useEffect(() => {
    const ctl = new AbortController();
    fetch('/api/v1/help', { signal: ctl.signal, headers: { Accept: 'application/json' } })
      .then((res) => {
        if (!res.ok) throw new Error(`help: HTTP ${res.status}`);
        return res.json() as Promise<unknown>;
      })
      .then((body) => {
        if (!isHelp(body)) throw new Error('help: not a help map');
        if (!ctl.signal.aborted) setState({ status: 'ready', help: body });
      })
      .catch(() => !ctl.signal.aborted && setState({ status: 'failed' }));
    return () => ctl.abort();
  }, []);
  return state;
}
