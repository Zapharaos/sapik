import {signal} from '@angular/core';
import {TestBed} from '@angular/core/testing';
import {provideRouter, Router} from '@angular/router';
import {provideTranslateService} from '@ngx-translate/core';
import {of, throwError} from 'rxjs';
import {Expense, ExpenseService, Trip} from '@core/api';
import {BrandCatalogService} from '@core/services/brand-catalog.service';
import {NotificationUtilsService} from '@shared/services/notification-utils.service';
import {TripContextService} from '../../services/trip-context.service';
import {ExpenseFormComponent} from './expense-form.component';

describe('ExpenseFormComponent', () => {
  const trip = {id: 't', currency: 'EUR', altCurrency: '', categories: [], tags: [], participants: [{id: 'ana', name: 'Ana'}, {id: 'bob', name: 'Bob'}]} as unknown as Trip;
  const saved = {id: 'e', currency: 'EUR', paidBy: 'ana', paymentMethod: '', images: []} as unknown as Expense;

  it('updates the expense already created when its attachments failed', () => {
    const api = jasmine.createSpyObj<ExpenseService>('ExpenseService', ['createExpense', 'updateExpense', 'uploadImages', 'getRate']);
    api.createExpense.and.returnValue(of(saved));
    api.updateExpense.and.returnValue(of(saved));
    api.uploadImages.and.returnValues(throwError(() => ({status: 504})), of([]));
    TestBed.overrideComponent(ExpenseFormComponent, {set: {template: '', imports: []}});
    TestBed.configureTestingModule({
      providers: [
        provideRouter([]), provideTranslateService(),
        {provide: ExpenseService, useValue: api},
        {provide: BrandCatalogService, useValue: {load: () => of([]), match: () => undefined}},
        {provide: NotificationUtilsService, useValue: jasmine.createSpyObj('NotificationUtilsService', ['showToastErrorWithTranslate', 'showToastSuccessWithTranslate'])},
        {provide: TripContextService, useValue: {trip: signal(trip), expenses: signal([]), me: signal('ana'), load: () => of(null), refresh: () => of(null)}},
      ],
    });
    const navigate = spyOn(TestBed.inject(Router), 'navigate').and.resolveTo(true);
    const fixture = TestBed.createComponent(ExpenseFormComponent);
    fixture.componentRef.setInput('tripId', 't');
    fixture.detectChanges();
    const form = fixture.componentInstance;
    form.onTitleChange('Dinner');
    form.onAmountInput(10);
    form.onFiles({target: {files: [new File(['x'], 'receipt.png')], value: ''}} as unknown as Event);

    form.save();
    expect(navigate).not.toHaveBeenCalled();
    form.save();

    expect(api.createExpense).toHaveBeenCalledTimes(1);
    expect(api.updateExpense).toHaveBeenCalledOnceWith('t', 'e', jasmine.objectContaining({title: 'Dinner'}));
    expect(api.uploadImages).toHaveBeenCalledTimes(2);
    expect(navigate).toHaveBeenCalledTimes(1);
  });
});
