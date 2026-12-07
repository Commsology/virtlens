import { readFileSync } from 'fs';
import { join } from 'path';
import type { CurrencyRule } from './api/types';
import { currencyProblem, keepRates, loadRates, NO_RATES, ratesHeader, ratesKey } from './rates';

beforeEach(() => localStorage.clear());

describe('the rates a person enters for a report that takes them', () => {
  it('keeps them under a key of the signed-in user, so two people of one browser do not share them', () => {
    keepRates('uid-1', { currency: 'USD', vcpu: '10', memory: '2', storage: '' });
    expect(loadRates('uid-1')).toEqual({ currency: 'USD', vcpu: '10', memory: '2', storage: '' });
    expect(loadRates('uid-2')).toEqual(NO_RATES);
    expect(ratesKey('uid-1')).not.toBe(ratesKey('uid-2'));
    expect(ratesKey('uid-1')).toContain('uid-1');
  });

  it('keeps nothing and reads nothing when the user is not known: there is no shared key', () => {
    keepRates(null, { currency: 'USD', vcpu: '10', memory: '', storage: '' });
    expect(localStorage.length).toBe(0);
    localStorage.setItem('virtlens.report-rates.', JSON.stringify({ vcpu: '99' }));
    localStorage.setItem('virtlens.report-rates.null', JSON.stringify({ vcpu: '99' }));
    expect(loadRates(null)).toEqual(NO_RATES);
    keepRates('', { currency: 'USD', vcpu: '10', memory: '', storage: '' });
    expect(localStorage.length).toBe(2);
  });

  it('forgets rates when they are all cleared', () => {
    keepRates('u', { currency: '', vcpu: '1', memory: '', storage: '' });
    keepRates('u', NO_RATES);
    expect(localStorage.length).toBe(0);
  });

  it('ignores stored text that is not rates, and any field that is not text', () => {
    localStorage.setItem(ratesKey('u'), '{not json');
    expect(loadRates('u')).toEqual(NO_RATES);
    localStorage.setItem(ratesKey('u'), JSON.stringify({ currency: 5, vcpu: '3', memory: { a: 1 } }));
    expect(loadRates('u')).toEqual({ currency: '', vcpu: '3', memory: '', storage: '' });
  });

  it('works when storage is blocked', () => {
    jest.spyOn(Storage.prototype, 'getItem').mockImplementation(() => {
      throw new Error('blocked');
    });
    jest.spyOn(Storage.prototype, 'setItem').mockImplementation(() => {
      throw new Error('blocked');
    });
    expect(loadRates('u')).toEqual(NO_RATES);
    expect(() => keepRates('u', { currency: '', vcpu: '1', memory: '', storage: '' })).not.toThrow();
    jest.restoreAllMocks();
  });

  it('makes a header only of the values given, and none when there are none', () => {
    expect(ratesHeader(NO_RATES)).toBeNull();
    expect(JSON.parse(decodeURIComponent(ratesHeader({ currency: '€', vcpu: '', memory: '1.5', storage: '' })!))).toEqual({ currency: '€', memory: '1.5' });
  });
});

describe('the currency label', () => {
  // api/currency-cases.json holds the rule the API publishes (pinned to Go's in internal/reports/currency_test.go) and the cases.
  const file = JSON.parse(readFileSync(join(process.cwd(), '../api/currency-cases.json'), 'utf8')) as { rule: CurrencyRule; cases: { value: string; valid: boolean }[] };

  it('is accepted and refused as the server does, using only the rule the API publishes', () => {
    for (const c of file.cases) expect([c.value, currencyProblem(file.rule, c.value) === '']).toEqual([c.value, c.valid]);
  });

  it("says the API's own sentence for a label that breaks the rule, and nothing when there is no rule yet", () => {
    expect(currencyProblem(file.rule, 'U$D1')).toBe(file.rule.message);
    expect(currencyProblem(undefined, 'U$D1')).toBe('');
  });
});
