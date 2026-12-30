import {PaymentMethod} from '@core/api';

export interface PaymentMethodOption {
  value: Exclude<PaymentMethod, ''>;
  icon: string;
  /** Translation key of the label. */
  label: string;
}

/** Payment methods offered in the expense form, in display order. */
export const PAYMENT_METHODS: PaymentMethodOption[] = [
  {value: 'card', icon: 'pi pi-credit-card', label: 'payment.card'},
  {value: 'cash', icon: 'pi pi-money-bill', label: 'payment.cash'},
  {value: 'apple_pay', icon: 'pi pi-apple', label: 'payment.apple_pay'},
  {value: 'google_pay', icon: 'pi pi-google', label: 'payment.google_pay'},
  {value: 'mobile_app', icon: 'pi pi-mobile', label: 'payment.mobile_app'},
  {value: 'bank_transfer', icon: 'pi pi-building-columns', label: 'payment.bank_transfer'},
  {value: 'other', icon: 'pi pi-ellipsis-h', label: 'payment.other'},
];

export function paymentMethod(value: PaymentMethod | null | undefined): PaymentMethodOption | undefined {
  return PAYMENT_METHODS.find(m => m.value === value);
}
