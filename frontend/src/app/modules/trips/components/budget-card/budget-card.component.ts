import {Component, computed, inject, signal} from '@angular/core';
import {RouterLink} from '@angular/router';
import {ButtonModule} from 'primeng/button';
import {TranslateModule} from '@ngx-translate/core';
import {BudgetLine, BudgetScope, Category} from '@core/api';
import {MoneyPipe} from '@shared/pipes/money.pipe';
import {daysBetween, todayKey} from '@shared/utils/date';
import {TripContextService} from '../../services/trip-context.service';
import {BudgetDialogComponent} from '../budget-dialog/budget-dialog.component';

export type BudgetScopeName = 'group' | 'mine';

/** Where spending stands against a budget: share used, and its color. */
export function budgetLevel(line: BudgetLine): {percent: number, level: 'ok' | 'warn' | 'over'} {
  const percent = line.budget > 0 ? Math.round(line.spent / line.budget * 100) : 0;
  return {percent, level: percent > 100 ? 'over' : percent >= 80 ? 'warn' : 'ok'};
}

interface Pace {
  /** What can still be spent each day until the end of the trip. */
  perDay: number;
  /** What the budget allowed per day over the whole trip. */
  planned: number;
  daysLeft: number;
}

/**
 * The group's budget and my own, against what was spent: a bar for the total
 * and each budgeted category, and the pace per day while the trip lasts.
 */
@Component({
  selector: 'app-budget-card',
  standalone: true,
  imports: [RouterLink, ButtonModule, TranslateModule, MoneyPipe, BudgetDialogComponent],
  templateUrl: './budget-card.component.html',
  styleUrl: './budget-card.component.scss',
})
export class BudgetCardComponent {
  protected readonly context = inject(TripContextService);

  protected readonly scopes = computed(() => {
    const report = this.context.budget();
    if (!report) return [];
    const list: {name: BudgetScopeName, scope: BudgetScope, editable: boolean}[] = [
      {name: 'group', scope: report.group, editable: this.context.isOwner()},
    ];
    if (report.mine) list.push({name: 'mine', scope: report.mine, editable: true});
    return list;
  });

  protected readonly editing = signal<BudgetScopeName | null>(null);
  protected readonly level = budgetLevel;

  category(line: BudgetLine): Category | undefined {
    return line.categoryId ? this.context.category(line.categoryId) : undefined;
  }

  hasBudget(scope: BudgetScope): boolean {
    return scope.total.budget > 0 || scope.categories.length > 0;
  }

  /** Pace per day, from today to the last day of the trip (none without dates or once over). */
  pace(line: BudgetLine): Pace | null {
    const trip = this.context.trip();
    if (!trip?.startDate || !trip.endDate || line.budget <= 0) return null;
    const today = todayKey();
    if (today > trip.endDate) return null;
    const total = daysBetween(trip.startDate, trip.endDate);
    const daysLeft = today < trip.startDate ? total : daysBetween(today, trip.endDate);
    if (!total || !daysLeft) return null;
    return {perDay: Math.max(0, line.budget - line.spent) / daysLeft, planned: line.budget / total, daysLeft};
  }
}
