import { renderHook, waitFor } from '@testing-library/react';
import { afterEach, describe, expect, it, vi } from 'vitest';
import { HELP } from '../test-help';
import { useHelp } from './help';

afterEach(() => vi.unstubAllGlobals());

const answer = (status: number, body: unknown) => vi.stubGlobal('fetch', vi.fn(async () => new Response(JSON.stringify(body), { status })));

describe('reading the help map', () => {
  it('is ready with the map the program answers', async () => {
    answer(200, HELP);
    const { result } = renderHook(() => useHelp());
    expect(result.current.status).toBe('loading');
    await waitFor(() => expect(result.current.status).toBe('ready'));
  });

  it.each([
    ['an error status', 503, {}],
    ['an answer that is not a help map', 200, { dashboard: 1 }],
    ['a map with no contents', 200, { pages: {} }],
    ['a map whose entry has no path', 200, { contents: { title: 'x' }, pages: {} }],
    ['a map whose pages is not an object', 200, { contents: { path: '/docs/', title: 'x' }, pages: [] }],
  ])('has failed for %s, so the link goes to the contents', async (_name, status, body) => {
    answer(status, body);
    const { result } = renderHook(() => useHelp());
    await waitFor(() => expect(result.current.status).toBe('failed'));
  });

  it('has failed when the request itself fails', async () => {
    vi.stubGlobal('fetch', vi.fn(async () => Promise.reject(new TypeError('network'))));
    const { result } = renderHook(() => useHelp());
    await waitFor(() => expect(result.current.status).toBe('failed'));
  });
});
