import {Component, computed, inject, signal} from '@angular/core';
import {DatePipe} from '@angular/common';
import {FormsModule} from '@angular/forms';
import {Router, RouterLink} from '@angular/router';
import {ButtonModule} from 'primeng/button';
import {InputTextModule} from 'primeng/inputtext';
import {IconFieldModule} from 'primeng/iconfield';
import {InputIconModule} from 'primeng/inputicon';
import {TranslateModule} from '@ngx-translate/core';
import {Expense} from '@core/api';
import {MoneyPipe} from '@shared/pipes/money.pipe';
import {dayKey, dayToDate} from '@shared/utils/date';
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
  imports: [DatePipe, FormsModule, RouterLink, ButtonModule, InputTextModule, IconFieldModule, InputIconModule, TranslateModule, MoneyPipe, ExpenseRowComponent],
  templateUrl: './trip-expenses.component.html',
  styleUrl: './trip-expenses.component.scss',
})
export class TripExpensesComponent {
  protected readonly context = inject(TripContextService);
  private readonly router = inject(Router);

  protected readonly search = signal('');
  protected readonly categoryFilter = signal<string | null>(null);

  protected readonly groups = computed<DayGroup[]>(() => {
    const query = this.search().trim().toLowerCase();
    const category = this.categoryFilter();
    const groups = new Map<string, DayGroup>();

    for (const e of this.context.expenses()) {
      if (category && !e.categoryIds.includes(category)) continue;
      if (query && !this.matches(e, query)) continue;

      const day = dayKey(e.date);
      let group = groups.get(day);
      if (!group) {
        group = {day, date: dayToDate(day), total: 0, expenses: []};
        groups.set(day, group);
      }
      group.expenses.push(e);
      if (e.type === 'expense' && !e.personal) group.total += e.baseAmount;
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
