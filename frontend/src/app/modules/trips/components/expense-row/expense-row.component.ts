import {Component, computed, inject, input} from '@angular/core';
import {TranslateModule} from '@ngx-translate/core';
import {Category, Expense, Trip} from '@core/api';
import {MoneyPipe} from '@shared/pipes/money.pipe';
import {BrandLogoComponent} from '@shared/components/brand-logo/brand-logo.component';
import {timeLabel} from '@shared/utils/date';
import {shareFraction} from '@shared/utils/expense';
import {paymentMethod} from '@core/config/payment-methods.config';
import {TripContextService} from '../../services/trip-context.service';

/**
 * One line of the expense list: category, title, payer and both amounts.
 */
@Component({
  selector: 'app-expense-row',
  standalone: true,
  imports: [TranslateModule, MoneyPipe, BrandLogoComponent],
  host: {role: 'link', tabindex: '0'},
  templateUrl: './expense-row.component.html',
  styleUrl: './expense-row.component.scss',
})
export class ExpenseRowComponent {
  readonly expense = input.required<Expense>();
  readonly trip = input.required<Trip>();
  /** Shows my share of the expense instead of its whole amount. */
  readonly showMine = input(false);

  private readonly context = inject(TripContextService);

  protected readonly categories = computed<Category[]>(() =>
    this.expense().categoryIds.map(id => this.context.category(id)).filter((c): c is Category => !!c));

  protected readonly payer = computed(() => this.context.participant(this.expense().paidBy));

  /** Recipient of a transfer (its only share). */
  protected readonly recipient = computed(() => {
    const e = this.expense();
    return e.type === 'transfer' && e.shares.length === 1 ? this.context.participant(e.shares[0].participantId) : undefined;
  });

  /**
   * My share, as a fraction of the expense, when it is shown: null to show the
   * whole amount (transfers, or no "me" chosen), 0 when I am not in the expense.
   */
  protected readonly mine = computed(() => {
    const e = this.expense();
    const me = this.context.me();
    if (!this.showMine() || !me || e.type !== 'expense') return null;
    return shareFraction(e, me);
  });

  protected readonly time = computed(() => timeLabel(this.expense().date));
  protected readonly payment = computed(() => paymentMethod(this.expense().paymentMethod));

  protected readonly icon = computed(() => {
    if (this.expense().type === 'transfer') return '💸';
    return this.categories()[0]?.icon || '🧾';
  });

  protected readonly iconColor = computed(() => {
    if (this.expense().type === 'transfer') return '#22c55e';
    return this.categories()[0]?.color || '#57534e';
  });
}
