export interface CurrencyOption {
  code: string;
  flag: string;
}

/**
 * Currencies offered in the pickers. Names are resolved at runtime with
 * Intl.DisplayNames so they follow the UI language.
 */
export const CURRENCIES: CurrencyOption[] = [
  {code: 'EUR', flag: '🇪🇺'},
  {code: 'USD', flag: '🇺🇸'},
  {code: 'GBP', flag: '🇬🇧'},
  {code: 'CHF', flag: '🇨🇭'},
  {code: 'JPY', flag: '🇯🇵'},
  {code: 'CAD', flag: '🇨🇦'},
  {code: 'AUD', flag: '🇦🇺'},
  {code: 'NZD', flag: '🇳🇿'},
  {code: 'CNY', flag: '🇨🇳'},
  {code: 'HKD', flag: '🇭🇰'},
  {code: 'KRW', flag: '🇰🇷'},
  {code: 'TWD', flag: '🇹🇼'},
  {code: 'SGD', flag: '🇸🇬'},
  {code: 'THB', flag: '🇹🇭'},
  {code: 'VND', flag: '🇻🇳'},
  {code: 'IDR', flag: '🇮🇩'},
  {code: 'MYR', flag: '🇲🇾'},
  {code: 'PHP', flag: '🇵🇭'},
  {code: 'INR', flag: '🇮🇳'},
  {code: 'LKR', flag: '🇱🇰'},
  {code: 'NPR', flag: '🇳🇵'},
  {code: 'AED', flag: '🇦🇪'},
  {code: 'ILS', flag: '🇮🇱'},
  {code: 'TRY', flag: '🇹🇷'},
  {code: 'EGP', flag: '🇪🇬'},
  {code: 'MAD', flag: '🇲🇦'},
  {code: 'TND', flag: '🇹🇳'},
  {code: 'ZAR', flag: '🇿🇦'},
  {code: 'KES', flag: '🇰🇪'},
  {code: 'TZS', flag: '🇹🇿'},
  {code: 'XOF', flag: '🇸🇳'},
  {code: 'MXN', flag: '🇲🇽'},
  {code: 'BRL', flag: '🇧🇷'},
  {code: 'ARS', flag: '🇦🇷'},
  {code: 'CLP', flag: '🇨🇱'},
  {code: 'COP', flag: '🇨🇴'},
  {code: 'PEN', flag: '🇵🇪'},
  {code: 'CRC', flag: '🇨🇷'},
  {code: 'SEK', flag: '🇸🇪'},
  {code: 'NOK', flag: '🇳🇴'},
  {code: 'DKK', flag: '🇩🇰'},
  {code: 'ISK', flag: '🇮🇸'},
  {code: 'PLN', flag: '🇵🇱'},
  {code: 'CZK', flag: '🇨🇿'},
  {code: 'HUF', flag: '🇭🇺'},
  {code: 'RON', flag: '🇷🇴'},
  {code: 'BGN', flag: '🇧🇬'},
  {code: 'RSD', flag: '🇷🇸'},
  {code: 'GEL', flag: '🇬🇪'},
];

/** Currency codes with no minor unit in practice (mirrors the backend). */
const ZERO_DECIMAL = new Set([
  'BIF', 'CLP', 'DJF', 'GNF', 'ISK', 'JPY', 'KMF', 'KRW', 'PYG', 'RWF', 'UGX', 'VND', 'VUV', 'XAF', 'XOF', 'XPF',
]);

export function currencyDecimals(code: string): number {
  return ZERO_DECIMAL.has(code?.toUpperCase()) ? 0 : 2;
}

export function currencyFlag(code: string): string {
  return CURRENCIES.find(c => c.code === code)?.flag ?? '💱';
}
