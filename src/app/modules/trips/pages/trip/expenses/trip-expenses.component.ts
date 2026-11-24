import {Component, computed, inject, signal} from '@angular/core';
import {DatePipe} from '@angular/common';
import {FormsModule} from '@angular/forms';
import {ActivatedRoute, Router, RouterLink} from '@angular/router';
import {ButtonModule} from 'primeng/button';
import {SelectButtonModule} from 'primeng/selectbutton';
import {InputTextModule} from 'primeng/inputtext';
import {IconFieldModule} from 'primeng/iconfield';
import {InputIconModule} from 'primeng/inputicon';
import {TranslateModule} from '@ngx-translate/core';
import {Expense} from '@core/api';
import {MoneyPipe} from '@shared/pipes/money.pipe';
import {dayKey, dayToDate} from '@shared/utils/date';
import {shareFraction} from '@shared/utils/expense';
import {TripContextService} from '../../../services/trip-context.service';
import {ExpenseRowComponent} from '../../../components/expense-row/expense-row.component';

/** Narrows the list to the expenses I paid, those paid for me by someone else, or my personal ones. */
type MineFilter = 'paid' | 'paid-for-me' | 'personal';

const HIDE_PERSONAL_KEY = 'sapik.hidePersonal';

interface DayGroup {
  day: string;
  date: Date;
  total: number;
  expenses: Expense[];
}

@Component({
  selector: 'app-trip-expenses',
  standalone: true,
  imports: [DatePipe, FormsModule, RouterLink, ButtonModule, SelectButtonModule, InputTextModule, IconFieldModule, InputIconModule, TranslateModule, MoneyPipe, ExpenseRowComponent],
  templateUrl: './trip-expenses.component.html',
  styleUrl: './trip-expenses.component.scss',
})
export class TripExpensesComponent {
  protected readonly context = inject(TripContextService);
  private readonly router = inject(Router);

  protected readonly search = signal('');
  /** A category id, or "none" for the expenses without one; set from ?category= (stats, budget). */
  protected readonly categoryFilter = signal<string | null>(this.queryParam('category'));
  /** A tag id; set from ?tag= (stats, an expense). */
  protected readonly tagFilter = signal<string | null>(this.queryParam('tag'));
  /** Whether some expenses have no category (the "none" filter is offered then). */
  protected readonly hasUncategorized = computed(() => this.context.expenses().some(e => !e.categoryIds.length));
  protected readonly mineFilter = signal<MineFilter | null>(null);
  /** Leaves my personal expenses out of the list (remembered on this device). */
  protected readonly hidePersonal = signal(readHidePersonal());
  /** Shows only the expenses with a ticket attached. */
  protected readonly ticketsOnly = signal(false);

  /** Whether any expense has a ticket attached (the filter is offered then). */
  protected readonly hasTickets = computed(() => this.context.expenses().some(e => e.images.some(i => i.kind === 'ticket')));

  /** Shows my share of each expense rather than its whole amount (only once I said who I am). */
  protected readonly showMine = computed(() => !!this.context.me() && this.context.amountMode() === 'mine');

  protected readonly amountOptions = [
    {value: 'total', label: 'expense.list.amount-total'},
    {value: 'mine', label: 'expense.list.amount-mine'},
  ];

  /** Whether I have personal expenses in this trip (the "Perso" filter is offered then). */
  protected readonly hasPersonal = computed(() => {
    const me = this.context.me();
    return !!me && this.context.expenses().some(e => e.personal && e.paidBy === me);
  });

  protected readonly groups = computed<DayGroup[]>(() => {
    const query = this.search().trim().toLowerCase();
    const category = this.categoryFilter();
    const tag = this.tagFilter();
    const me = this.context.me();
    const mine = me ? this.mineFilter() : null;
    const personalOnly = mine === 'personal' && this.hasPersonal();
    const hidePersonal = !personalOnly && this.hidePersonal() && this.hasPersonal();
    const groups = new Map<string, DayGroup>();

    for (const e of this.context.expenses()) {
      if (personalOnly && !e.personal) continue;
      if (hidePersonal && e.personal) continue;
      if (mine === 'paid' && e.paidBy !== me) continue;
      if (mine === 'paid-for-me' && (e.paidBy === me || !e.shares.some(s => s.participantId === me))) continue;
      if (this.ticketsOnly() && !e.images.some(i => i.kind === 'ticket')) continue;
      if (category === 'none' ? e.categoryIds.length > 0 : category && !e.categoryIds.includes(category)) continue;
      if (tag && !(e.tagIds ?? []).includes(tag)) continue;
      if (query && !this.matches(e, query)) continue;

      const day = dayKey(e.date);
      let group = groups.get(day);
      if (!group) {
        group = {day, date: dayToDate(day), total: 0, expenses: []};
        groups.set(day, group);
      }
      group.expenses.push(e);
      // Day totals are the group's spending, or what the "mine" filter shows
      // (what I paid, what was paid for me, my personal spending); with my shares
      // shown, what I consumed that day.
      if (e.type === 'expense') {
        if (this.showMine()) {
          group.total += e.baseAmount * shareFraction(e, me!);
        } else if (mine || !e.personal) {
          group.total += e.baseAmount;
        }
      }
    }

    // Expenses come sorted by instant; days are sorted by their local date.
    return [...groups.values()].sort((a, b) => b.day.localeCompare(a.day));
  });

  private matches(e: Expense, query: string): boolean {
    if (e.title.toLowerCase().includes(query) || e.notes.toLowerCase().includes(query)) return true;
    if (this.context.participant(e.paidBy)?.name.toLowerCase().includes(query)) return true;
    if ((e.tagIds ?? []).some(id => this.context.tag(id)?.name.toLowerCase().includes(query))) return true;
    return e.categoryIds.some(id => this.context.category(id)?.name.toLowerCase().includes(query));
  }

  toggleMine(filter: MineFilter) {
    this.mineFilter.update(current => current === filter ? null : filter);
  }

  toggleHidePersonal() {
    const hide = !this.hidePersonal();
    this.hidePersonal.set(hide);
    if (hide && this.mineFilter() === 'personal') this.mineFilter.set(null);
    try {
      localStorage.setItem(HIDE_PERSONAL_KEY, String(hide));
    } catch {
      // Without storage the choice lasts for this page only.
    }
  }

  toggleCategory(id: string) {
    this.categoryFilter.update(current => current === id ? null : id);
  }

  toggleTag(id: string) {
    this.tagFilter.update(current => current === id ? null : id);
  }

  private queryParam(name: string): string | null {
    return inject(ActivatedRoute).snapshot.queryParamMap.get(name);
  }

  open(e: Expense) {
    this.router.navigate(['/trips', e.tripId, 'expenses', e.id]);
  }
}

function readHidePersonal(): boolean {
  try {
    return localStorage.getItem(HIDE_PERSONAL_KEY) === 'true';
  } catch {
    return false;
  }
}
