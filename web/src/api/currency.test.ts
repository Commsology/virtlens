import { readFileSync } from 'node:fs';
import { join } from 'node:path';
import { expect, it } from 'vitest';
import { currencyProblem, type CurrencyRule } from './reports';

// api/currency-cases.json holds the rule the API publishes (checked against Go in internal/reports/currency_test.go)
// and the cases it must answer. The page has no rule of its own: it checks with the rule it is given.
const file = JSON.parse(readFileSync(join(process.cwd(), '../api/currency-cases.json'), 'utf8')) as { rule: CurrencyRule; cases: { value: string; valid: boolean }[] };

it('accepts and refuses the same currency labels as the server, using only the rule the API publishes', () => {
  for (const c of file.cases) expect([c.value, currencyProblem(file.rule, c.value) === '']).toEqual([c.value, c.valid]);
});

it('says the API\'s own sentence for a label that breaks the rule, and nothing when there is no rule yet', () => {
  expect(currencyProblem(file.rule, 'U$D1')).toBe(file.rule.message);
  expect(currencyProblem(undefined, 'U$D1')).toBe('');
});
