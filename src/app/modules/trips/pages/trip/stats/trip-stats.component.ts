import {Component, computed, inject, signal} from '@angular/core';
import {DatePipe} from '@angular/common';
import {FormsModule} from '@angular/forms';
import {SelectButtonModule} from 'primeng/selectbutton';
import {TranslateModule, TranslateService} from '@ngx-translate/core';
import {MoneyPipe} from '@shared/pipes/money.pipe';
import {ParticipantAvatarComponent} from '@shared/components/participant-avatar/participant-avatar.component';
import {amountIn, observedAltRate} from '@shared/utils/expense';
import {dayKey, dayToDate} from '@shared/utils/date';
import {roundMoney} from '@shared/utils/money';
import {Participant} from '@core/api';
import {paymentMethod} from '@core/config/payment-methods.config';
import {TripContextService} from '../../../services/trip-context.service';

interface Bar {
  key: string;
  label: string;
  icon?: string;
  color: string;
  value: number;
  percent: number;
  participant?: Participant;
}

@Component({
  selector: 'app-trip-stats',
  standalone: true,
  imports: [DatePipe, FormsModule, SelectButtonModule, TranslateModule, MoneyPipe, ParticipantAvatarComponent],
  templateUrl: './trip-stats.component.html',
  styleUrl: './trip-stats.component.scss',
})
export class TripStatsComponent {
  protected readonly context = inject(TripContextService);
  private readonly translate = inject(TranslateService);

  /** Currency the stats are shown in: the trip currency or its second currency. */
  protected readonly currency = signal<string | null>(null);

  protected readonly currencyOptions = computed(() => {
    const t = this.context.trip();
    if (!t) return [];
    return [t.currency, ...(t.altCurrency ? [t.altCurrency] : [])].map(c => ({label: c, value: c}));
  });

  protected readonly shownCurrency = computed(() => this.currency() ?? this.context.trip()?.currency ?? 'EUR');

  /** Shared expenses only (transfers move money; personal expenses are nobody else's business). */
  private readonly spending = computed(() => this.context.sharedExpenses().filter(e => e.type === 'expense'));

  /** Value of each expense in the shown currency. */
  private readonly values = computed(() => {
    const t = this.context.trip();
    const currency = this.shownCurrency();
    if (!t) return new Map<string, number>();
    const rate = currency === t.altCurrency ? observedAltRate(this.context.expenses(), t) : null;
    return new Map(this.spending().map(e => [e.id, amountIn(e, currency, t, rate) ?? 0]));
  });

  protected readonly total = computed(() => {
    let sum = 0;
    this.values().forEach(v => sum += v);
    return roundMoney(sum, this.shownCurrency());
  });

  protected readonly days = computed(() => new Set(this.spending().map(e => dayKey(e.date))).size);

  /**
   * Spending per category. An expense with several categories is shared
   * equally between them so that the bars add up to the total.
   */
  protected readonly byCategory = computed<Bar[]>(() => {
    const t = this.context.trip();
    if (!t) return [];
    const sums = new Map<string, number>();
    for (const e of this.spending()) {
      const value = this.values().get(e.id) ?? 0;
      const ids = e.categoryIds.length ? e.categoryIds : [''];
      ids.forEach(id => sums.set(id, (sums.get(id) ?? 0) + value / ids.length));
    }
    const bars = [...sums.entries()].map(([id, value]) => {
      const c = this.context.category(id);
      return {
        key: id || 'none',
        label: c?.name ?? this.translate.instant('stats.uncategorized'),
        icon: c?.icon ?? '❔',
        color: c?.color || '#57534e',
        value, percent: 0,
      };
    });
    return this.withPercent(bars);
  });

  /** What each participant consumed (their shares). */
  protected readonly byConsumer = computed<Bar[]>(() => {
    const sums = new Map<string, number>();
    for (const e of this.spending()) {
      if (!e.amount) continue;
      const ratio = (this.values().get(e.id) ?? 0) / e.amount;
      e.shares.forEach(s => sums.set(s.participantId, (sums.get(s.participantId) ?? 0) + s.owed * ratio));
    }
    return this.participantBars(sums);
  });

  /** What each participant paid. */
  protected readonly byPayer = computed<Bar[]>(() => {
    const sums = new Map<string, number>();
    for (const e of this.spending()) {
      sums.set(e.paidBy, (sums.get(e.paidBy) ?? 0) + (this.values().get(e.id) ?? 0));
    }
    return this.participantBars(sums);
  });

  /** Spending per payment method (expenses without one grouped apart). */
  protected readonly byPayment = computed<Bar[]>(() => {
    const sums = new Map<string, number>();
    for (const e of this.spending()) {
      sums.set(e.paymentMethod ?? '', (sums.get(e.paymentMethod ?? '') ?? 0) + (this.values().get(e.id) ?? 0));
    }
    const bars = [...sums.entries()].map(([value, sum]) => {
      const m = paymentMethod(value as never);
      return {
        key: value || 'none',
        label: this.translate.instant(m?.label ?? 'payment.unknown'),
        icon: m?.icon ?? 'pi pi-question',
        color: m ? 'var(--p-primary-color)' : '#57534e',
        value: sum, percent: 0,
      };
    });
    return this.withPercent(bars);
  });

  /** Spending per day, in chronological order. */
  protected readonly byDay = computed(() => {
    const sums = new Map<string, number>();
    for (const e of this.spending()) {
      const day = dayKey(e.date);
      sums.set(day, (sums.get(day) ?? 0) + (this.values().get(e.id) ?? 0));
    }
    const entries = [...sums.entries()].sort(([a], [b]) => a.localeCompare(b));
    const max = Math.max(1, ...entries.map(([, v]) => v));
    return entries.map(([day, value]) => ({day, date: dayToDate(day), value, height: Math.max(4, Math.round(value / max * 100))}));
  });

  private participantBars(sums: Map<string, number>): Bar[] {
    const bars = (this.context.trip()?.participants ?? []).map(p => ({
      key: p.id, label: p.name, color: p.color, value: sums.get(p.id) ?? 0, percent: 0, participant: p,
    }));
    return this.withPercent(bars);
  }

  private withPercent(bars: Bar[]): Bar[] {
    const total = bars.reduce((a, b) => a + b.value, 0);
    return bars
      .map(b => ({...b, percent: total ? Math.round(b.value / total * 1000) / 10 : 0}))
      .sort((a, b) => b.value - a.value);
  }
}
