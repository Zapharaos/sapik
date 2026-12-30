import {Component, computed, effect, inject, signal} from '@angular/core';
import {DatePipe} from '@angular/common';
import {FormsModule} from '@angular/forms';
import {RouterLink} from '@angular/router';
import {SelectButtonModule} from 'primeng/selectbutton';
import {SelectModule} from 'primeng/select';
import {DatePickerModule} from 'primeng/datepicker';
import {ButtonModule} from 'primeng/button';
import {TranslateModule, TranslateService} from '@ngx-translate/core';
import {MoneyPipe} from '@shared/pipes/money.pipe';
import {ParticipantAvatarComponent} from '@shared/components/participant-avatar/participant-avatar.component';
import {amountIn, observedAltRate} from '@shared/utils/expense';
import {dayKey, dayToDate, daysBetween, toDayKey} from '@shared/utils/date';
import {roundMoney} from '@shared/utils/money';
import {Expense, Participant} from '@core/api';
import {paymentMethod} from '@core/config/payment-methods.config';
import {StatsSelection, TripContextService} from '../../../services/trip-context.service';

/** Value of the person selector showing my personal expenses only. */
const PERSONAL = 'personal';

/** Remembers whether categories show totals or averages per day. */
const CATEGORY_PER_DAY_KEY = 'sapik.categoryPerDay';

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
  imports: [
    DatePipe, FormsModule, SelectButtonModule, SelectModule, DatePickerModule, ButtonModule, TranslateModule,
    MoneyPipe, ParticipantAvatarComponent, RouterLink,
  ],
  templateUrl: './trip-stats.component.html',
  styleUrl: './trip-stats.component.scss',
})
export class TripStatsComponent {
  protected readonly context = inject(TripContextService);
  private readonly translate = inject(TranslateService);

  /** Selection kept from a previous visit of this trip's stats (opening a category and coming back). */
  private readonly kept: StatsSelection | undefined = this.context.statsSelections.get(this.context.trip()?.id ?? '');

  /** Currency the stats are shown in: the trip currency or its second currency. */
  protected readonly currency = signal<string | null>(this.kept?.currency ?? null);
  /** Participant whose share is shown, PERSONAL for my personal expenses, null for the whole group. */
  protected readonly person = signal<string | null>(this.kept?.person ?? null);
  /** Id of the tag the stats are limited to (a city of a road trip...), null for every expense. */
  protected readonly tag = signal<string | null>(this.kept?.tag ?? null);

  protected readonly tagOptions = computed(() => [
    {label: this.translate.instant('stats.all-tags'), icon: '', value: null as string | null},
    ...(this.context.trip()?.tags ?? []).map(t => ({label: t.name, icon: t.icon, value: t.id as string | null})),
  ]);
  /** Shows each category as an average per day rather than a total. */
  protected readonly categoryPerDay = signal(this.readCategoryPerDay());

  protected readonly categoryModes = [
    {value: false, label: 'stats.category-total'},
    {value: true, label: 'stats.category-per-day'},
  ];

  /** Period shown: first and last day, each optional (open-ended). */
  protected readonly from = signal<Date | null>(this.kept?.from ?? null);
  protected readonly to = signal<Date | null>(this.kept?.to ?? null);

  /** Whether anything differs from the default view (whole group, trip currency, whole trip). */
  protected readonly hasSelection = computed(() =>
    this.person() !== null || this.tag() !== null || this.period() !== null || (this.currency() !== null && this.currency() !== this.context.trip()?.currency));

  constructor() {
    effect(() => {
      const tripId = this.context.trip()?.id;
      if (!tripId) return;
      const selection = {currency: this.currency(), person: this.person(), tag: this.tag(), from: this.from(), to: this.to()};
      this.context.statsSelections.set(tripId, selection);
    });
  }

  /** Back to the whole group, in the trip currency, over the whole trip. */
  resetSelection() {
    this.currency.set(null);
    this.person.set(null);
    this.tag.set(null);
    this.clearPeriod();
  }

  protected readonly currencyOptions = computed(() => {
    const t = this.context.trip();
    if (!t) return [];
    return [t.currency, ...(t.altCurrency ? [t.altCurrency] : [])].map(c => ({label: c, value: c}));
  });

  protected readonly shownCurrency = computed(() => this.currency() ?? this.context.trip()?.currency ?? 'EUR');

  /** Whether I have personal expenses in this trip (their view is offered then). */
  private readonly hasPersonal = computed(() => {
    const me = this.context.me();
    return !!me && this.context.expenses().some(e => e.personal && e.paidBy === me);
  });

  protected readonly personOptions = computed(() => [
    {id: null as string | null, name: this.translate.instant('stats.whole-group'), participant: undefined as Participant | undefined, personal: false},
    ...(this.hasPersonal() ? [{id: PERSONAL as string | null, name: this.translate.instant('stats.my-personal'), participant: undefined, personal: true}] : []),
    ...(this.context.trip()?.participants ?? []).map(p => ({id: p.id as string | null, name: p.name, participant: p, personal: false})),
  ]);

  /** Shows my personal expenses only. */
  protected readonly personalMode = computed(() => this.person() === PERSONAL && this.hasPersonal());

  protected readonly selectedPerson = computed(() => {
    const id = this.person();
    return id && id !== PERSONAL ? this.context.participant(id) : undefined;
  });

  /** Days of the period as "2026-10-18" (empty when open on that side), null when not limited. */
  protected readonly period = computed(() => {
    const from = toDayKey(this.from());
    const to = toDayKey(this.to());
    if (!from && !to) return null;
    return {from, to};
  });

  private inPeriod(e: Expense): boolean {
    const p = this.period();
    if (!p) return true;
    const day = dayKey(e.date);
    return (!p.from || day >= p.from) && (!p.to || day <= p.to);
  }

  clearPeriod() {
    this.from.set(null);
    this.to.set(null);
  }

  /** Share of an expense owed by a participant, as a fraction of the expense. */
  private shareOf(e: Expense, participantId: string): number {
    const sum = e.shares.reduce((a, s) => a + s.owed, 0);
    const own = e.shares.find(s => s.participantId === participantId)?.owed ?? 0;
    return sum > 0 ? own / sum : 0;
  }

  /**
   * Expenses taken into account: transfers move money and are left out. For
   * the group, personal expenses are left out too; for a person, the expenses
   * they have a share in (their own personal ones when it is "me").
   */
  private readonly spending = computed(() => {
    const person = this.selectedPerson()?.id ?? null;
    const personal = this.personalMode();
    const tag = this.tag();
    return this.context.expenses().filter(e => {
      if (e.type !== 'expense' || !this.inPeriod(e)) return false;
      if (tag && !(e.tagIds ?? []).includes(tag)) return false;
      if (personal) return e.personal && e.paidBy === this.context.me();
      if (!person) return !e.personal;
      return e.shares.some(s => s.participantId === person && s.owed > 0);
    });
  });

  /** Rate used to show amounts in the trip's second currency. */
  private readonly altRate = computed(() => {
    const t = this.context.trip();
    return t && this.shownCurrency() === t.altCurrency ? observedAltRate(this.context.expenses(), t) : null;
  });

  private valueOf(e: Expense): number {
    const t = this.context.trip();
    return t ? amountIn(e, this.shownCurrency(), t, this.altRate()) ?? 0 : 0;
  }

  /** Value of each expense in the shown currency: the whole of it, or the share of the person. */
  private readonly values = computed(() => {
    const person = this.selectedPerson()?.id ?? null;
    return new Map(this.spending().map(e => [e.id, this.valueOf(e) * (person ? this.shareOf(e, person) : 1)]));
  });

  protected readonly total = computed(() => {
    let sum = 0;
    this.values().forEach(v => sum += v);
    return roundMoney(sum, this.shownCurrency());
  });

  /** What the selected person paid during the period (for anyone, personal expenses aside). */
  protected readonly paidByPerson = computed(() => {
    const person = this.selectedPerson()?.id ?? null;
    if (!person) return 0;
    const sum = this.context.expenses()
      .filter(e => e.type === 'expense' && e.paidBy === person && this.inPeriod(e) && (!e.personal || e.paidBy === this.context.me()))
      .reduce((a, e) => a + this.valueOf(e), 0);
    return roundMoney(sum, this.shownCurrency());
  });

  /** Number of expenses shown. */
  protected readonly expenseCount = computed(() => this.spending().length);

  /**
   * Days to average over: the days on site. That is the chosen period, its
   * open ends taken from the trip dates; without trip dates nor a closed
   * period, the days with expenses. Expenses paid before leaving (bookings)
   * count in the totals but add no day.
   */
  protected readonly days = computed(() => {
    const t = this.context.trip();
    const p = this.period();
    const days = daysBetween(p?.from || t?.startDate || '', p?.to || t?.endDate || '');
    if (days) return days;
    return new Set(this.spending().map(e => dayKey(e.date))).size;
  });

  /** Whether the days come from dates (trip or period) rather than from the expenses. */
  protected readonly daysFromDates = computed(() => {
    const t = this.context.trip();
    const p = this.period();
    return daysBetween(p?.from || t?.startDate || '', p?.to || t?.endDate || '') > 0;
  });

  /** Spending per category: an expense counts in full in its category. */
  protected readonly byCategory = computed<Bar[]>(() => {
    const t = this.context.trip();
    if (!t) return [];
    const sums = new Map<string, number>();
    for (const e of this.spending()) {
      const value = this.values().get(e.id) ?? 0;
      const id = e.categoryIds[0] ?? '';
      sums.set(id, (sums.get(id) ?? 0) + value);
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

  /**
   * Spending per tag: an expense counts in full in each of its tags, so the
   * bars do not add up; each is a share of the total.
   */
  protected readonly byTag = computed<Bar[]>(() => {
    const sums = new Map<string, number>();
    for (const e of this.spending()) {
      const value = this.values().get(e.id) ?? 0;
      (e.tagIds ?? []).forEach(id => sums.set(id, (sums.get(id) ?? 0) + value));
    }
    const total = this.total();
    return [...sums.entries()]
      .filter(([id]) => !!this.context.tag(id))
      .map(([id, value]) => ({
        key: id, label: this.context.tag(id)!.name, icon: this.context.tag(id)!.icon,
        color: this.context.tag(id)!.color || 'var(--p-primary-color)', value,
        percent: total ? Math.min(100, Math.round(value / total * 1000) / 10) : 0,
      }))
      .sort((a, b) => b.value - a.value);
  });

  /** What each participant consumed (their shares). */
  protected readonly byConsumer = computed<Bar[]>(() => {
    const sums = new Map<string, number>();
    for (const e of this.spending()) {
      const value = this.values().get(e.id) ?? 0;
      e.shares.forEach(s => sums.set(s.participantId, (sums.get(s.participantId) ?? 0) + value * this.shareOf(e, s.participantId)));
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

  setCategoryPerDay(perDay: boolean) {
    this.categoryPerDay.set(perDay);
    try {
      localStorage.setItem(CATEGORY_PER_DAY_KEY, perDay ? '1' : '0');
    } catch {
      // Without storage the choice lasts for this page only.
    }
  }

  private readCategoryPerDay(): boolean {
    try {
      return localStorage.getItem(CATEGORY_PER_DAY_KEY) === '1';
    } catch {
      return false;
    }
  }

  private withPercent(bars: Bar[]): Bar[] {
    const total = bars.reduce((a, b) => a + b.value, 0);
    return bars
      .map(b => ({...b, percent: total ? Math.round(b.value / total * 1000) / 10 : 0}))
      .sort((a, b) => b.value - a.value);
  }
}
