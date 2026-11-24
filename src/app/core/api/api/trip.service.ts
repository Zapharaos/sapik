import {inject, Injectable} from '@angular/core';
import {HttpClient} from '@angular/common/http';
import {Observable} from 'rxjs';
import {BASE_PATH} from '../variables';
import {Balances, Category, CategoryInput, Tag, TagInput, ImportLabelsInput, ImportLabelsResult, Participant, ParticipantInput, Trip, TripInput, ImportResult, ActivityEntry, BudgetInput, BudgetReport} from '../model/models';

@Injectable({
  providedIn: 'root'
})
export class TripService {
  private readonly http = inject(HttpClient);
  private readonly basePath = inject(BASE_PATH);

  private url(path = ''): string {
    return `${this.basePath}/api/v1/trips${path}`;
  }

  listTrips(): Observable<Trip[]> {
    return this.http.get<Trip[]>(this.url());
  }

  getTrip(tripId: string): Observable<Trip> {
    return this.http.get<Trip>(this.url(`/${tripId}`));
  }

  createTrip(input: TripInput): Observable<Trip> {
    return this.http.post<Trip>(this.url(), input);
  }

  updateTrip(tripId: string, input: TripInput): Observable<Trip> {
    return this.http.put<Trip>(this.url(`/${tripId}`), input);
  }

  /** Archives a trip, or makes it active again. */
  archiveTrip(tripId: string, archived: boolean): Observable<Trip> {
    return this.http.post<Trip>(this.url(`/${tripId}/archive`), {archived});
  }

  /** Copies a trip's settings, participants and categories into a new trip, without expenses. */
  duplicateTrip(tripId: string, name: string): Observable<Trip> {
    return this.http.post<Trip>(this.url(`/${tripId}/duplicate`), {name});
  }

  /**
   * URL of the export file of a trip (Excel workbook or CSV of the expenses).
   * Personal expenses are only included for the one exporting.
   */
  exportUrl(tripId: string, format: 'xlsx' | 'csv', lang: string): string {
    const params = new URLSearchParams({format, lang});
    return this.url(`/${tripId}/export?${params}`);
  }

  /** URL of the Sapik backup of a trip (.zip), to import it back later; with or without its attachments. */
  backupUrl(tripId: string, files: boolean): string {
    return this.url(`/${tripId}/backup?files=${files}`);
  }

  /** Creates a trip from a Sapik backup. */
  importBackup(file: File, files: boolean): Observable<ImportResult> {
    const form = new FormData();
    form.append('file', file);
    form.append('files', String(files));
    return this.http.post<ImportResult>(this.url('/import'), form);
  }

  /** Creates a trip from the share link of a Tricount. */
  importTricount(link: string, files: boolean): Observable<ImportResult> {
    return this.http.post<ImportResult>(this.url('/import/tricount'), {link, files});
  }

  /**
   * History of a trip, most recent first (only what the account may see), or
   * of one of its expenses; `before` is the `at` of the last entry received.
   */
  listActivity(tripId: string, options: {expense?: string, before?: string, limit?: number} = {}): Observable<ActivityEntry[]> {
    const params = new URLSearchParams();
    if (options.expense) params.set('expense', options.expense);
    if (options.before) params.set('before', options.before);
    if (options.limit) params.set('limit', String(options.limit));
    return this.http.get<ActivityEntry[]>(this.url(`/${tripId}/activity?${params}`));
  }

  /** The group's budget and mine, with what was spent. */
  getBudget(tripId: string): Observable<BudgetReport> {
    return this.http.get<BudgetReport>(this.url(`/${tripId}/budget`));
  }

  /** Sets the group's budget (owner) or my own. */
  setBudget(tripId: string, scope: 'group' | 'mine', input: BudgetInput): Observable<BudgetReport> {
    return this.http.put<BudgetReport>(this.url(`/${tripId}/budget/${scope}`), input);
  }

  deleteTrip(tripId: string): Observable<void> {
    return this.http.delete<void>(this.url(`/${tripId}`));
  }

  getBalances(tripId: string): Observable<Balances> {
    return this.http.get<Balances>(this.url(`/${tripId}/balances`));
  }

  addParticipant(tripId: string, input: ParticipantInput): Observable<Participant> {
    return this.http.post<Participant>(this.url(`/${tripId}/participants`), input);
  }

  updateParticipant(tripId: string, participantId: string, input: ParticipantInput): Observable<Participant> {
    return this.http.put<Participant>(this.url(`/${tripId}/participants/${participantId}`), input);
  }

  deleteParticipant(tripId: string, participantId: string): Observable<void> {
    return this.http.delete<void>(this.url(`/${tripId}/participants/${participantId}`));
  }

  /** Creates the secret link of a participant, replacing (revoking) the previous one. Returns its token. */
  createLink(tripId: string, participantId: string): Observable<{token: string}> {
    return this.http.post<{token: string}>(this.url(`/${tripId}/participants/${participantId}/link`), null);
  }

  deleteLink(tripId: string, participantId: string): Observable<void> {
    return this.http.delete<void>(this.url(`/${tripId}/participants/${participantId}/link`));
  }

  /** Makes the signed-in account this participant (trip owner only). */
  claim(tripId: string, participantId: string): Observable<Trip> {
    return this.http.post<Trip>(this.url(`/${tripId}/participants/${participantId}/claim`), null);
  }

  /** Unlinks a participant from its account. */
  unclaim(tripId: string, participantId: string): Observable<Trip> {
    return this.http.delete<Trip>(this.url(`/${tripId}/participants/${participantId}/claim`));
  }

  addCategory(tripId: string, input: CategoryInput): Observable<Category> {
    return this.http.post<Category>(this.url(`/${tripId}/categories`), input);
  }

  updateCategory(tripId: string, categoryId: string, input: CategoryInput): Observable<Category> {
    return this.http.put<Category>(this.url(`/${tripId}/categories/${categoryId}`), input);
  }

  deleteCategory(tripId: string, categoryId: string): Observable<void> {
    return this.http.delete<void>(this.url(`/${tripId}/categories/${categoryId}`));
  }

  addTag(tripId: string, input: TagInput): Observable<Tag> {
    return this.http.post<Tag>(this.url(`/${tripId}/tags`), input);
  }

  updateTag(tripId: string, tagId: string, input: TagInput): Observable<Tag> {
    return this.http.put<Tag>(this.url(`/${tripId}/tags/${tagId}`), input);
  }

  deleteTag(tripId: string, tagId: string): Observable<void> {
    return this.http.delete<void>(this.url(`/${tripId}/tags/${tagId}`));
  }

  /** Copies categories and tags of another trip (those whose name the trip has are skipped). */
  importLabels(tripId: string, input: ImportLabelsInput): Observable<ImportLabelsResult> {
    return this.http.post<ImportLabelsResult>(this.url(`/${tripId}/labels/import`), input);
  }
}
