import {inject, Injectable} from '@angular/core';
import {HttpClient, HttpParams} from '@angular/common/http';
import {Observable} from 'rxjs';
import {BASE_PATH} from '../variables';
import {AttachmentKind, Expense, ExpenseImage, ExpenseInput, Rate} from '../model/models';

@Injectable({
  providedIn: 'root'
})
export class ExpenseService {
  private readonly http = inject(HttpClient);
  private readonly basePath = inject(BASE_PATH);

  private url(tripId: string, path = ''): string {
    return `${this.basePath}/api/v1/trips/${tripId}/expenses${path}`;
  }

  /**
   * Expenses of a trip. Personal expenses are only listed for the participant
   * passed as viewer (the one who paid them).
   */
  listExpenses(tripId: string, viewer?: string | null): Observable<Expense[]> {
    return this.http.get<Expense[]>(this.url(tripId), {params: this.viewerParams(viewer)});
  }

  getExpense(tripId: string, expenseId: string, viewer?: string | null): Observable<Expense> {
    return this.http.get<Expense>(this.url(tripId, `/${expenseId}`), {params: this.viewerParams(viewer)});
  }

  private viewerParams(viewer?: string | null): HttpParams {
    return viewer ? new HttpParams().set('viewer', viewer) : new HttpParams();
  }

  createExpense(tripId: string, input: ExpenseInput): Observable<Expense> {
    return this.http.post<Expense>(this.url(tripId), input);
  }

  updateExpense(tripId: string, expenseId: string, input: ExpenseInput): Observable<Expense> {
    return this.http.put<Expense>(this.url(tripId, `/${expenseId}`), input);
  }

  deleteExpense(tripId: string, expenseId: string): Observable<void> {
    return this.http.delete<void>(this.url(tripId, `/${expenseId}`));
  }

  /** Attaches pictures or PDF documents, each with an optional label. */
  uploadImages(tripId: string, expenseId: string, files: {file: File, kind: AttachmentKind}[]): Observable<ExpenseImage[]> {
    const form = new FormData();
    files.forEach(({file, kind}) => {
      form.append('files', file, file.name);
      form.append('kinds', kind);
    });
    return this.http.post<ExpenseImage[]>(this.url(tripId, `/${expenseId}/images`), form);
  }

  updateImageKind(imageId: string, kind: AttachmentKind): Observable<ExpenseImage> {
    return this.http.put<ExpenseImage>(`${this.basePath}/api/v1/images/${imageId}`, {kind});
  }

  deleteImage(imageId: string): Observable<void> {
    return this.http.delete<void>(`${this.basePath}/api/v1/images/${imageId}`);
  }

  imageUrl(imageId: string): string {
    return `${this.basePath}/api/v1/images/${imageId}`;
  }

  /**
   * Exchange rate of 1 `from` in `to` at a date and time (RFC 3339, now when omitted).
   */
  getRate(from: string, to: string, at?: string): Observable<Rate> {
    let params = new HttpParams().set('from', from).set('to', to);
    if (at) params = params.set('at', at);
    return this.http.get<Rate>(`${this.basePath}/api/v1/rates`, {params});
  }
}
