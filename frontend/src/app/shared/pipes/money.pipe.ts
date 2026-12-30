import {inject, LOCALE_ID, Pipe, PipeTransform} from '@angular/core';
import {formatMoney} from '@shared/utils/money';

/**
 * Formats an amount in a currency: {{ 4500 | money:'JPY' }} → "4 500 ¥".
 * Pass `true` as second argument to always show the sign, and as third one to
 * show one more decimal when needed (exact shares of an even split).
 */
@Pipe({
  name: 'money',
  standalone: true,
})
export class MoneyPipe implements PipeTransform {
  private readonly locale = inject(LOCALE_ID);

  transform(amount: number | null | undefined, currency: string, signed = false, precise = false): string {
    return formatMoney(amount, currency, this.locale, signed, precise);
  }
}
