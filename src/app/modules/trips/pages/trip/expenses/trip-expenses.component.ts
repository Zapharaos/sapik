import {Component, computed, inject, signal} from '@angular/core';
import {DatePipe} from '@angular/common';
import {FormsModule} from '@angular/forms';
import {Router, RouterLink} from '@angular/router';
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
  protected readonly categoryFilter = signal<string | null>(null);
  /** Shows only my personal expenses (paid by me, for me alone). */
  protected readonly personalOnly = signal(false);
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
    const personalOnly = this.personalOnly() && this.hasPersonal();
    const groups = new Map<string, DayGroup>();

    for (const e of this.context.expenses()) {
      if (personalOnly && !e.personal) continue;
      if (this.ticketsOnly() && !e.images.some(i => i.kind === 'ticket')) continue;
      if (category && !e.categoryIds.includes(category)) continue;
      if (query && !this.matches(e, query)) continue;

      const day = dayKey(e.date);
      let group = groups.get(day);
      if (!group) {
        group = {day, date: dayToDate(day), total: 0, expenses: []};
        groups.set(day, group);
      }
      group.expenses.push(e);
      // Day totals are the group's spending, or mine when only my personal expenses
      // are shown; with my shares shown, what I consumed that day.
      if (e.type === 'expense') {
        if (this.showMine()) {
          group.total += e.baseAmount * shareFraction(e, this.context.me()!);
        } else if (e.personal === personalOnly) {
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
    return e.categoryIds.some(id => this.context.category(id)?.name.toLowerCase().includes(query));
  }

  toggleCategory(id: string) {
    this.categoryFilter.update(current => current === id ? null : id);
  }

  open(e: Expense) {
    this.router.navigate(['/trips', e.tripId, 'expenses', e.id]);
  }
}
