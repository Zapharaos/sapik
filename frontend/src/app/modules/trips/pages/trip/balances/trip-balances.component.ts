import {Component, computed, inject, LOCALE_ID} from '@angular/core';
import {ButtonModule} from 'primeng/button';
import {TranslateModule, TranslateService} from '@ngx-translate/core';
import {ExpenseService, Settlement} from '@core/api';
import {MoneyPipe} from '@shared/pipes/money.pipe';
import {ParticipantAvatarComponent} from '@shared/components/participant-avatar/participant-avatar.component';
import {NotificationUtilsService} from '@shared/services/notification-utils.service';
import {deviceOffsetMinutes, joinDate} from '@shared/utils/date';
import {observedAltRate} from '@shared/utils/expense';
import {formatMoney, roundMoney} from '@shared/utils/money';
import {TripContextService} from '../../../services/trip-context.service';

@Component({
  selector: 'app-trip-balances',
  standalone: true,
  imports: [ButtonModule, TranslateModule, MoneyPipe, ParticipantAvatarComponent],
  templateUrl: './trip-balances.component.html',
  styleUrl: './trip-balances.component.scss',
})
export class TripBalancesComponent {
  protected readonly context = inject(TripContextService);
  private readonly expenseService = inject(ExpenseService);
  private readonly notify = inject(NotificationUtilsService);
  private readonly translate = inject(TranslateService);
  private readonly locale = inject(LOCALE_ID);

  protected settling: Settlement | null = null;

  /** Largest absolute balance, to scale the bars. */
  protected readonly maxBalance = computed(() =>
    Math.max(1, ...(this.context.balances()?.balances ?? []).map(b => Math.abs(b.balance))));

  protected readonly altRate = computed(() => {
    const trip = this.context.trip();
    return trip ? observedAltRate(this.context.expenses(), trip) : null;
  });

  protected toAlt(amount: number): number | null {
    const trip = this.context.trip();
    const rate = this.altRate();
    return trip?.altCurrency && rate ? roundMoney(amount * rate, trip.altCurrency) : null;
  }

  protected barWidth(balance: number): number {
    return Math.round(Math.abs(balance) / this.maxBalance() * 100);
  }

  /**
   * Records a settlement as a transfer from the debtor to the creditor, in the
   * trip currency, dated now.
   */
  settle(s: Settlement) {
    const trip = this.context.trip();
    if (!trip) return;
    const from = this.context.participant(s.from)?.name ?? '';
    const to = this.context.participant(s.to)?.name ?? '';

    this.notify.showYesNoConfirmationDialog(
      this.translate.instant('balance.settle-confirm', {from, to, amount: formatMoney(s.amount, trip.currency, this.locale)}),
      this.translate.instant('balance.settle-title'),
      () => {
        this.settling = s;
        this.expenseService.createExpense(trip.id, {
          type: 'transfer',
          title: this.translate.instant('balance.settle-expense-title', {from, to}),
          notes: '',
          brand: '',
          date: joinDate(new Date(), deviceOffsetMinutes()),
          paidBy: s.from,
          paymentMethod: '',
          currency: trip.currency,
          amount: s.amount,
          altCurrency: trip.altCurrency,
          altAmount: null,
          splitMode: 'equal',
          shares: [{participantId: s.to, value: 1}],
          categoryIds: [],
          tagIds: [],
        }).subscribe({
          next: () => {
            this.context.refresh().subscribe(() => this.settling = null);
            this.notify.showToastSuccessWithTranslate('balance.settled');
          },
          error: err => {
            this.settling = null;
            this.notify.showToastErrorWithTranslate('balance.settle-error', err);
          }
        });
      });
  }
}
