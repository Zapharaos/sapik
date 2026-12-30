import {Expense, Trip} from '@core/api';
import {roundMoney} from '@shared/utils/money';

/**
 * Amount of an expense in a given currency, from what was stored with it:
 * the paid amount, its second amount, or the trip-currency amount. When the
 * currency is none of those, the trip currency amount is converted with the
 * rate observed on another expense of the trip (null when none exists).
 */
export function amountIn(e: Expense, currency: string, trip: Trip, fallbackRate: number | null = null): number | null {
  if (e.currency === currency) return e.amount;
  if (e.altCurrency === currency) return e.altAmount;
  if (trip.currency === currency) return e.baseAmount;
  if (fallbackRate) return roundMoney(e.baseAmount * fallbackRate, currency);
  return null;
}

/**
 * Average rate between the trip currency and its second currency, observed on
 * the expenses that carry both amounts. Used to show totals in the second currency.
 */
export function observedAltRate(expenses: Expense[], trip: Trip): number | null {
  if (!trip.altCurrency) return null;
  let base = 0;
  let alt = 0;
  for (const e of expenses) {
    const inAlt = e.currency === trip.altCurrency ? e.amount : e.altCurrency === trip.altCurrency ? e.altAmount : null;
    if (inAlt !== null && e.baseAmount > 0) {
      base += e.baseAmount;
      alt += inAlt;
    }
  }
  return base > 0 ? alt / base : null;
}

/**
 * Sum of the shared expenses (transfers and personal expenses excluded) in a currency.
 */
export function totalIn(expenses: Expense[], currency: string, trip: Trip): number | null {
  const rate = currency === trip.altCurrency ? observedAltRate(expenses, trip) : null;
  let total = 0;
  for (const e of expenses) {
    if (e.type !== 'expense' || e.personal) continue;
    const value = amountIn(e, currency, trip, rate);
    if (value === null) return null;
    total += value;
  }
  return roundMoney(total, currency);
}

/**
 * Fraction of an expense owed by a participant (0 when they are not in it):
 * multiply any amount of the expense by it to get their share.
 */
export function shareFraction(e: Expense, participantId: string): number {
  const sum = e.shares.reduce((a, s) => a + s.owed, 0);
  const own = e.shares.find(s => s.participantId === participantId)?.owed ?? 0;
  return sum > 0 ? own / sum : 0;
}
