import {computed, inject, Injectable, signal} from '@angular/core';
import {forkJoin, Observable, tap} from 'rxjs';
import {Balances, Category, Expense, ExpenseService, Participant, Trip, TripService} from '@core/api';

/**
 * Holds the trip being viewed, its expenses and balances, shared by the trip
 * pages so that switching tabs or opening an expense needs no new request.
 */
@Injectable({
  providedIn: 'root'
})
export class TripContextService {
  private readonly tripService = inject(TripService);
  private readonly expenseService = inject(ExpenseService);

  readonly trip = signal<Trip | null>(null);
  readonly expenses = signal<Expense[]>([]);
  readonly balances = signal<Balances | null>(null);
  readonly loading = signal(false);

  private readonly participantsById = computed(() => new Map((this.trip()?.participants ?? []).map(p => [p.id, p])));
  private readonly categoriesById = computed(() => new Map((this.trip()?.categories ?? []).map(c => [c.id, c])));

  /** Loads a trip, unless it is already the current one (pass force to reload). */
  load(tripId: string, force = false): Observable<unknown> {
    if (!force && this.trip()?.id === tripId) {
      return new Observable(sub => { sub.next(null); sub.complete(); });
    }
    if (this.trip()?.id !== tripId) {
      this.trip.set(null);
      this.expenses.set([]);
      this.balances.set(null);
    }
    this.loading.set(true);
    return forkJoin({
      trip: this.tripService.getTrip(tripId),
      expenses: this.expenseService.listExpenses(tripId),
      balances: this.tripService.getBalances(tripId),
    }).pipe(tap({
      next: ({trip, expenses, balances}) => {
        this.trip.set(trip);
        this.expenses.set(expenses);
        this.balances.set(balances);
        this.loading.set(false);
      },
      error: () => this.loading.set(false),
    }));
  }

  /** Reloads the current trip (after an expense or a setting changed). */
  refresh(): Observable<unknown> {
    const id = this.trip()?.id;
    if (!id) return new Observable(sub => sub.complete());
    return this.load(id, true);
  }

  participant(id: string): Participant | undefined {
    return this.participantsById().get(id);
  }

  category(id: string): Category | undefined {
    return this.categoriesById().get(id);
  }
}
