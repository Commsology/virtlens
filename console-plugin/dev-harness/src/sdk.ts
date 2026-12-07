// The console's SDK as the harness provides it: the two fetch functions the plugin uses, over the browser's
// own fetch. The harness's server forwards the console proxy's path to `virtlens serve`, so a call travels
// the same path it does in a console. A failed answer is thrown in the shape the console's own throws.

type Init = { headers?: Record<string, string> };

async function failed(res: Response): Promise<never> {
  const json = await res.json().catch(() => null);
  throw { response: { status: res.status }, json };
}

export async function consoleFetch(url: string, options?: RequestInit): Promise<Response> {
  return fetch(url, options);
}

export async function consoleFetchJSON(url: string, method = 'GET', options: Init = {}): Promise<unknown> {
  const res = await fetch(url, { method, headers: options.headers });
  if (!res.ok) return failed(res);
  return res.json();
}

export default {};
