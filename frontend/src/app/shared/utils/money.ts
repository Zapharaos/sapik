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
 * With `precise`, one more decimal is shown when needed: a share of an even
 * split that cannot be paid to the cent reads "1,235 €" rather than a rounded value.
 */
export function formatMoney(amount: number | null | undefined, currency: string, locale: string, signed = false, precise = false): string {
  if (amount === null || amount === undefined || !currency) return '';
  const decimals = currencyDecimals(currency);
  try {
    return new Intl.NumberFormat(locale, {
      style: 'currency',
      currency,
      minimumFractionDigits: decimals,
      // Currencies without cents (won, yen...) never get a fraction.
      maximumFractionDigits: precise && decimals > 0 ? decimals + 1 : decimals,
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
 * Preview the split of an expense. Mirrors the backend: shares are exact (2,47
 * for two is 1,235 each), rounding to the cent only happens on balances.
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
    selected.forEach((s, i) => owed.set(s.participantId, Math.round(total * weights[i] / weightSum * 1e6) / 1e6));
  }

  return {owed, sum, expected: mode === 'percent' ? 100 : null, valid};
}

/**
 * Splits a total equally into amounts that can actually be paid (cents): the
 * leftover cents go to the first ones. Used to pre-fill the "amounts" mode.
 */
export function splitInCents(total: number, currency: string, count: number): number[] {
  if (count <= 0) return [];
  const unit = Math.pow(10, -currencyDecimals(currency));
  const units = Math.round(total / unit);
  const base = Math.floor(units / count);
  return Array.from({length: count}, (_, i) => roundMoney((base + (i < units - base * count ? 1 : 0)) * unit, currency));
}
