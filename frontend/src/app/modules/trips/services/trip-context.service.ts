import {computed, inject, Injectable, signal} from '@angular/core';
import {catchError, forkJoin, map, Observable, of, switchMap, tap} from 'rxjs';
import {Balances, BudgetInput, BudgetReport, Category, Expense, Tag, ExpenseService, Participant, Trip, TripService} from '@core/api';

/** Where the participant chosen on this device was kept before accounts. */
const LEGACY_ME_KEY = 'sapik.me.';
const AMOUNT_MODE_KEY = 'sapik.amountMode';

/** What the expense list shows: the whole amount, or my share of it. */
export type AmountMode = 'total' | 'mine';

/** Selection made in the stats of a trip: kept while the app is open, so that coming back keeps it. */
export interface StatsSelection {
  currency: string | null;
  person: string | null;
  tag: string | null;
  from: Date | null;
  to: Date | null;
}

/**
 * Holds the trip being viewed, its expenses and balances, shared by the trip
 * pages so that switching tabs or opening an expense needs no new request.
 *
 * Which participant is using the app ("me") comes from the server: the one
 * linked to the account, or the one whose link was opened. Personal expenses
 * are only sent to the one who paid them.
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
  readonly budget = signal<BudgetReport | null>(null);
  readonly loading = signal(false);

  /** Participant using the app for the current trip (null when none). */
  readonly me = computed(() => this.trip()?.me ?? null);
  /** Whether the current trip is managed from this account (settings, participants, links). */
  readonly isOwner = computed(() => this.trip()?.role === 'owner');

  /** Amounts shown in the expense list, remembered on the device. */
  readonly amountMode = signal<AmountMode>(this.readAmountMode());

  /** Selection of the stats page, per trip, since the app opened. */
  readonly statsSelections = new Map<string, StatsSelection>();

  /** Trips for which "who are you?" was already asked since the app opened. */
  readonly askedWhoAmI = new Set<string>();

  /** Expenses shared by the group, personal ones left out. */
  readonly sharedExpenses = computed(() => this.expenses().filter(e => !e.personal));

  private readonly participantsById = computed(() => new Map((this.trip()?.participants ?? []).map(p => [p.id, p])));
  private readonly tagsById = computed(() => new Map((this.trip()?.tags ?? []).map(t => [t.id, t])));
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
      this.budget.set(null);
    }
    this.loading.set(true);
    return this.tripService.getTrip(tripId).pipe(
      switchMap(trip => this.adoptLegacyMe(trip)),
      switchMap(trip => forkJoin({
        trip: of(trip),
        expenses: this.expenseService.listExpenses(tripId),
        balances: this.tripService.getBalances(tripId),
        // The trip shows without its budget if that fails.
        budget: this.tripService.getBudget(tripId).pipe(catchError(() => of(null))),
      })),
      tap({
        next: ({trip, expenses, balances, budget}) => {
          this.trip.set(trip);
          this.expenses.set(expenses);
          this.balances.set(balances);
          this.budget.set(budget);
          this.loading.set(false);
        },
        error: () => this.loading.set(false),
      }),
    );
  }

  /**
   * The owner's choice of participant used to be kept on the device: on the
   * first visit since accounts, it becomes the account's participant.
   */
  private adoptLegacyMe(trip: Trip): Observable<Trip> {
    const legacy = this.readLegacyMe(trip.id);
    if (!legacy) return of(trip);
    this.forgetLegacyMe(trip.id);
    const participant = trip.participants.find(p => p.id === legacy);
    if (trip.role !== 'owner' || trip.me || !participant || participant.userId) return of(trip);
    return this.tripService.claim(trip.id, legacy).pipe(catchError(() => of(trip)));
  }

  /** Reloads the current trip (after an expense or a setting changed). */
  refresh(): Observable<unknown> {
    const id = this.trip()?.id;
    if (!id) return of(null);
    return this.load(id, true);
  }

  /**
   * Chooses which participant the account is in the current trip (owner
   * only), or none, then reloads the expenses it may see.
   */
  setMe(participantId: string | null): Observable<unknown> {
    const trip = this.trip();
    if (!trip) return of(null);
    const change = participantId
      ? this.tripService.claim(trip.id, participantId)
      : trip.me ? this.tripService.unclaim(trip.id, trip.me) : of(trip);
    return change.pipe(
      tap(updated => this.trip.set(updated)),
      switchMap(() => forkJoin({
        expenses: this.expenseService.listExpenses(trip.id),
        budget: this.tripService.getBudget(trip.id).pipe(catchError(() => of(null))),
      })),
      tap(({expenses, budget}) => {
        this.expenses.set(expenses);
        this.budget.set(budget);
      }),
      map(() => null),
    );
  }

  /** Sets the group's budget (owner) or my own, then shows it. */
  setBudget(scope: 'group' | 'mine', input: BudgetInput): Observable<BudgetReport> {
    const trip = this.trip();
    if (!trip) return of(null as unknown as BudgetReport);
    return this.tripService.setBudget(trip.id, scope, input).pipe(tap(report => this.budget.set(report)));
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

  private readLegacyMe(tripId: string): string | null {
    try {
      return localStorage.getItem(LEGACY_ME_KEY + tripId);
    } catch {
      return null;
    }
  }

  private forgetLegacyMe(tripId: string) {
    try {
      localStorage.removeItem(LEGACY_ME_KEY + tripId);
    } catch {
      // Nothing to forget without storage.
    }
  }

  participant(id: string): Participant | undefined {
    return this.participantsById().get(id);
  }

  category(id: string): Category | undefined {
    return this.categoriesById().get(id);
  }

  tag(id: string): Tag | undefined {
    return this.tagsById().get(id);
  }
}
