import { describe, expect, it } from 'vitest';
import { isClusterSignIn, sessionRefused } from './signedOut';

const html = (status: number) => new Response('<html>Permission Denied</html>', { status, headers: { 'Content-Type': 'text/html' } });
const json = (status: number) => new Response('{"error":"x"}', { status, headers: { 'Content-Type': 'application/json' } });

describe('sessionRefused', () => {
  it('is true for a 401 from VirtLens', () => {
    expect(sessionRefused(json(401))).toBe(true);
  });

  it("is true for the sign-in proxy's own 403, which is not VirtLens's JSON, and then the cluster signs people in", () => {
    expect(sessionRefused(html(403))).toBe(true);
    expect(isClusterSignIn()).toBe(true);
  });

  it("is false for VirtLens's own 403, which is a refusal of one request and not an ended session", () => {
    expect(sessionRefused(json(403))).toBe(false);
  });

  it('is false for other failures and for success', () => {
    expect(sessionRefused(html(500))).toBe(false);
    expect(sessionRefused(json(200))).toBe(false);
  });
});
