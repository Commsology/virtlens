const SEPARATORS = '-._';

const commonPrefix = (labels: string[]): number => {
  const first = labels[0] ?? '';
  let n = first.length;
  for (const l of labels) {
    let i = 0;
    while (i < n && i < l.length && l[i] === first[i]) i++;
    n = i;
  }
  return n;
};

/**
 * Each label with the beginning and the end that all of them share cut off, at a separator only, so that
 * "kube-x7f2-ibm-worker-001" and "kube-x7f2-ibm-worker-002" read "worker-001" and "worker-002". The map is from the full label, which
 * stays the chart's key and its tooltip text. Labels that share nothing, a single label, one that is the start of
 * another, and a cut that would leave a label empty or equal to another all leave the labels as they are.
 */
export function shortLabels(labels: string[]): Map<string, string> {
  const same = new Map(labels.map((l) => [l, l]));
  const distinct = [...new Set(labels)];
  if (distinct.length < 2) return same;
  const n = commonPrefix(distinct);
  if (distinct.some((l) => l.length === n)) return same;
  // Cut at the second-to-last separator of the shared start, so one shared word stays: "worker-001", not "001".
  let start = 0;
  let seen = 0;
  for (let i = n - 1; i >= 0; i--) {
    if (SEPARATORS.includes(distinct[0]![i]!) && ++seen === 2) {
      start = i + 1;
      break;
    }
  }
  const reversed = distinct.map((l) => [...l].reverse().join(''));
  const m = commonPrefix(reversed);
  let tail = 0;
  for (let i = m - 1; i >= 0; i--) {
    if (SEPARATORS.includes(reversed[0]![i]!)) {
      tail = i + 1;
      break;
    }
  }
  if (!distinct.every((l) => start < l.length - tail)) return same;
  const result = new Map(distinct.map((l) => [l, l.slice(start, l.length - tail)]));
  if (new Set(result.values()).size !== distinct.length) return same;
  return result;
}

const TICK_TARGET = 5;

/**
 * The tick values of an axis that counts things: whole numbers only, from 0 up to the largest value, about five of
 * them, with a step of 1, 2, 5, 10, 20, 50 and so on. Carbon Charts' own ticks for a small maximum fall on halves
 * (0.5, 1.5), which no count can be; these are given to the axis as `ticks.values`, which also places its grid lines.
 */
export function wholeNumberTicks(max: number): number[] {
  const top = Math.max(1, Math.ceil(max));
  const raw = Math.ceil(top / TICK_TARGET);
  const magnitude = 10 ** Math.floor(Math.log10(raw));
  const step = ([1, 2, 5, 10].find((m) => m * magnitude >= raw) ?? 10) * magnitude;
  const ticks: number[] = [];
  for (let v = 0; v <= top; v += step) ticks.push(v);
  return ticks;
}

/**
 * How many grid lines to ask Carbon for on a count axis: never more than the largest value, so that its step is at
 * least 1 and so a whole number (the grid takes a count, not values, for a horizontal bar chart).
 */
export function wholeNumberGridLines(max: number): number {
  return Math.min(TICK_TARGET, Math.max(1, Math.ceil(max)));
}
