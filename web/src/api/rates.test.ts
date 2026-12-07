import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest';
import { forgetUnnamedRates, keepRates, NO_RATES, storedRates } from './reports';

const some = { currency: 'USD', vcpu: '10', memory: '', storage: '' };
const blocked = () => {
  throw new DOMException('blocked', 'SecurityError');
};
// A storage whose every use throws, as a browser with site data blocked does.
const thrower = { getItem: blocked, setItem: blocked, removeItem: blocked, clear: blocked };

beforeEach(() => {
  localStorage.clear();
  sessionStorage.clear();
});
afterEach(() => vi.unstubAllGlobals());

describe('the rates kept in this browser', () => {
  it('are read from session storage for an unnamed user even when local storage throws', () => {
    keepRates('', some);
    vi.stubGlobal('localStorage', thrower);
    expect(storedRates('')).toEqual(some);
  });

  it('are read from local storage for a named user even when session storage throws', () => {
    keepRates('alice', some);
    vi.stubGlobal('sessionStorage', thrower);
    expect(storedRates('alice')).toEqual(some);
  });

  it('are not known, and nothing throws, when the storage they would be in throws', () => {
    vi.stubGlobal('localStorage', thrower);
    vi.stubGlobal('sessionStorage', thrower);
    for (const user of ['', 'alice']) {
      expect(storedRates(user)).toEqual(NO_RATES);
      expect(() => keepRates(user, some)).not.toThrow();
    }
    expect(() => forgetUnnamedRates()).not.toThrow();
  });

  it('of an unnamed user are forgotten on request, and a named user\'s are not', () => {
    keepRates('', some);
    keepRates('alice', some);
    forgetUnnamedRates();
    expect(storedRates('')).toEqual(NO_RATES);
    expect(storedRates('alice')).toEqual(some);
  });
});
