import {inject, LOCALE_ID, Pipe, PipeTransform} from '@angular/core';
import {formatMoney} from '@shared/utils/money';

/**
 * Formats an amount in a currency: {{ 4500 | money:'JPY' }} → "4 500 ¥".
 * Pass `true` as second argument to always show the sign.
 */
@Pipe({
  name: 'money',
  standalone: true,
})
export class MoneyPipe implements PipeTransform {
  private readonly locale = inject(LOCALE_ID);

  transform(amount: number | null | undefined, currency: string, signed = false): string {
    return formatMoney(amount, currency, this.locale, signed);
  }
}
