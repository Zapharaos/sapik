import {computed, inject, Injectable, signal} from '@angular/core';
import {forkJoin, map, Observable, of, tap} from 'rxjs';
import {Balances, Category, Expense, ExpenseService, Participant, Trip, TripService} from '@core/api';

const ME_KEY = 'sapik.me.';
const AMOUNT_MODE_KEY = 'sapik.amountMode';

/** What the expense list shows: the whole amount, or my share of it. */
export type AmountMode = 'total' | 'mine';

/**
 * Holds the trip being viewed, its expenses and balances, shared by the trip
 * pages so that switching tabs or opening an expense needs no new request.
 *
 * It also remembers, per trip and on this device, which participant is using
 * the app ("me"): personal expenses are only shown to the one who paid them.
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

  /** Participant using the app on this device for the current trip (null when not chosen). */
  readonly me = signal<string | null>(null);

  /** Amounts shown in the expense list, remembered on the device. */
  readonly amountMode = signal<AmountMode>(this.readAmountMode());

  /** Trips for which "who are you?" was already asked since the app opened. */
  readonly askedWhoAmI = new Set<string>();

  /** Expenses shared by the group, personal ones left out. */
  readonly sharedExpenses = computed(() => this.expenses().filter(e => !e.personal));

  private readonly participantsById = computed(() => new Map((this.trip()?.participants ?? []).map(p => [p.id, p])));
  private readonly categoriesById = computed(() => new Map((this.trip()?.categories ?? []).map(c => [c.id, c])));

  /** Loads a trip, unless it is already the current one (pass force to reload). */
  load(tripId: string, force = false): Observable<unknown> {
    if (!force && this.trip()?.id === tripId) {
      return of(null);
    }
    if (this.trip()?.id !== tripId) {
      this.trip.set(null);
      this.expenses.set([]);
      this.balances.set(null);
      this.me.set(this.readMe(tripId));
    }
    this.loading.set(true);
    return forkJoin({
      trip: this.tripService.getTrip(tripId),
      expenses: this.expenseService.listExpenses(tripId, this.me()),
      balances: this.tripService.getBalances(tripId),
    }).pipe(tap({
      next: ({trip, expenses, balances}) => {
        // Forget a participant that was removed from the trip.
        if (this.me() && !trip.participants.some(p => p.id === this.me())) {
          this.setMe(tripId, null, false);
        }
        this.trip.set(trip);
        this.expenses.set(expenses.filter(e => !e.personal || e.paidBy === this.me()));
        this.balances.set(balances);
        this.loading.set(false);
      },
      error: () => this.loading.set(false),
    }));
  }

  /** Reloads the current trip (after an expense or a setting changed). */
  refresh(): Observable<unknown> {
    const id = this.trip()?.id;
    if (!id) return of(null);
    return this.load(id, true);
  }

  /** Chooses who is using the app for a trip, and reloads its expenses accordingly. */
  setMe(tripId: string, participantId: string | null, reload = true): Observable<unknown> {
    this.me.set(participantId);
    try {
      if (participantId) {
        localStorage.setItem(ME_KEY + tripId, participantId);
      } else {
        localStorage.removeItem(ME_KEY + tripId);
      }
    } catch {
      // Without storage the choice lasts for this page only.
    }
    if (!reload || this.trip()?.id !== tripId) return of(null);
    return this.expenseService.listExpenses(tripId, participantId).pipe(
      tap(expenses => this.expenses.set(expenses)),
      map(() => null),
    );
  }

  setAmountMode(mode: AmountMode) {
    this.amountMode.set(mode);
    try {
      localStorage.setItem(AMOUNT_MODE_KEY, mode);
    } catch {
      // Without storage the choice lasts for this page only.
    }
  }

  private readAmountMode(): AmountMode {
    try {
      return localStorage.getItem(AMOUNT_MODE_KEY) === 'mine' ? 'mine' : 'total';
    } catch {
      return 'total';
    }
  }

  private readMe(tripId: string): string | null {
    try {
      return localStorage.getItem(ME_KEY + tripId);
    } catch {
      return null;
    }
  }

  participant(id: string): Participant | undefined {
    return this.participantsById().get(id);
  }

  category(id: string): Category | undefined {
    return this.categoriesById().get(id);
  }
}
