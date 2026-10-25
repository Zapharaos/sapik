import {currencyDecimals} from '@core/config/currencies.config';
import {ShareInput, SplitMode} from '@core/api';

/**
 * Round an amount to the precision of its currency.
 */
export function roundMoney(amount: number, currency: string): number {
  const p = Math.pow(10, currencyDecimals(currency));
  return Math.round((amount + Number.EPSILON) * p) / p;
}

/**
 * Format an amount with its currency symbol, using the currency's own number of decimals.
 */
export function formatMoney(amount: number | null | undefined, currency: string, locale: string, signed = false): string {
  if (amount === null || amount === undefined || !currency) return '';
  const decimals = currencyDecimals(currency);
  try {
    return new Intl.NumberFormat(locale, {
      style: 'currency',
      currency,
      minimumFractionDigits: decimals,
      maximumFractionDigits: decimals,
      signDisplay: signed ? 'exceptZero' : 'auto',
    }).format(amount);
  } catch {
    return `${amount.toFixed(decimals)} ${currency}`;
  }
}

/**
 * Format an exchange rate with enough significant digits to be useful (0.005689, 175.8).
 */
export function formatRate(rate: number, locale: string): string {
  if (!rate) return '';
  return new Intl.NumberFormat(locale, {maximumSignificantDigits: rate >= 1 ? 6 : 4}).format(rate);
}

export interface SplitPreview {
  owed: Map<string, number>;
  /** Sum of the entered values, compared to `expected`. */
  sum: number;
  expected: number | null;
  valid: boolean;
}

/**
 * Preview the split of an expense. Mirrors the backend (largest remainder in
 * currency units) so the amounts shown are the ones that will be saved.
 */
export function previewSplit(mode: SplitMode, total: number, currency: string, shares: ShareInput[]): SplitPreview {
  const selected = shares.filter(s => s.value > 0);
  const owed = new Map<string, number>();
  const sum = selected.reduce((acc, s) => acc + s.value, 0);
  const unit = Math.pow(10, -currencyDecimals(currency));

  if (mode === 'amounts') {
    selected.forEach(s => owed.set(s.participantId, roundMoney(s.value, currency)));
    return {owed, sum: roundMoney(sum, currency), expected: total, valid: selected.length > 0 && Math.abs(sum - total) <= unit / 2};
  }

  const weights = mode === 'equal' ? selected.map(() => 1) : selected.map(s => s.value);
  const weightSum = weights.reduce((a, b) => a + b, 0);
  const valid = selected.length > 0 && total > 0 && (mode !== 'percent' || Math.abs(sum - 100) <= 0.01);

  if (selected.length > 0 && total > 0 && weightSum > 0) {
    const totalUnits = Math.round(total / unit);
    const parts = selected.map((s, i) => {
      const exact = totalUnits * weights[i] / weightSum;
      const floor = Math.floor(exact + 1e-9);
      return {id: s.participantId, units: floor, remainder: exact - floor, index: i};
    });
    let left = totalUnits - parts.reduce((a, p) => a + p.units, 0);
    const order = [...parts].sort((a, b) => b.remainder - a.remainder || a.index - b.index);
    for (let k = 0; left > 0; k++, left--) {
      order[k % order.length].units++;
    }
    parts.forEach(p => owed.set(p.id, roundMoney(p.units * unit, currency)));
  }

  return {owed, sum, expected: mode === 'percent' ? 100 : null, valid};
}
