import {Component, computed, effect, inject, input, LOCALE_ID, signal} from '@angular/core';
import {DatePipe} from '@angular/common';
import {Router, RouterLink} from '@angular/router';
import {ButtonModule} from 'primeng/button';
import {ImageModule} from 'primeng/image';
import {TranslateModule, TranslateService} from '@ngx-translate/core';
import {ActivityEntry, Category, Expense, ExpenseService, TripService, Tag} from '@core/api';
import {BasicLayoutComponent} from '@shared/layouts/basic-layout/basic-layout.component';
import {ParticipantAvatarComponent} from '@shared/components/participant-avatar/participant-avatar.component';
import {MoneyPipe} from '@shared/pipes/money.pipe';
import {NotificationUtilsService} from '@shared/services/notification-utils.service';
import {hasTime, offsetLabel, splitDate} from '@shared/utils/date';
import {formatRate} from '@shared/utils/money';
import {paymentMethod} from '@core/config/payment-methods.config';
import {attachmentKind, isDocument} from '@core/config/attachment-kinds.config';
import {BrandCatalogService} from '@core/services/brand-catalog.service';
import {BrandLogoComponent} from '@shared/components/brand-logo/brand-logo.component';
import {TripContextService} from '../../services/trip-context.service';
import {ActivityListComponent} from '../../components/activity-list/activity-list.component';

@Component({
  selector: 'app-expense-detail',
  standalone: true,
  imports: [DatePipe, RouterLink, ButtonModule, ImageModule, TranslateModule, BasicLayoutComponent, ParticipantAvatarComponent, MoneyPipe, BrandLogoComponent, ActivityListComponent],
  templateUrl: './expense-detail.component.html',
  styleUrl: './expense-detail.component.scss',
})
export class ExpenseDetailComponent {
  /** Route parameters, bound by the router. */
  readonly tripId = input.required<string>();
  readonly expenseId = input.required<string>();

  protected readonly context = inject(TripContextService);
  private readonly expenseService = inject(ExpenseService);
  private readonly notify = inject(NotificationUtilsService);
  private readonly translate = inject(TranslateService);
  private readonly router = inject(Router);
  private readonly locale = inject(LOCALE_ID);

  protected readonly expense = computed<Expense | undefined>(() =>
    this.context.expenses().find(e => e.id === this.expenseId()));

  private readonly tripService = inject(TripService);
  /** Who created and changed the expense. */
  protected readonly history = signal<ActivityEntry[]>([]);

  protected readonly categories = computed<Category[]>(() =>
    (this.expense()?.categoryIds ?? []).map(id => this.context.category(id)).filter((c): c is Category => !!c));

  protected readonly tags = computed<Tag[]>(() =>
    (this.expense()?.tagIds ?? []).map(id => this.context.tag(id)).filter((t): t is Tag => !!t));

  protected readonly brands = inject(BrandCatalogService);
  protected readonly attachmentKind = attachmentKind;

  /** Pictures, shown in a gallery, and documents, opened in a new tab. */
  protected readonly pictures = computed(() => (this.expense()?.images ?? []).filter(i => !isDocument(i.contentType)));
  protected readonly documents = computed(() => (this.expense()?.images ?? []).filter(i => isDocument(i.contentType)));
  protected readonly brand = computed(() => this.brands.get(this.expense()?.brand));

  protected readonly payment = computed(() => paymentMethod(this.expense()?.paymentMethod));

  /** Wall-clock time of the expense, as a local Date for the date pipe, and its offset. */
  protected readonly when = computed(() => {
    const e = this.expense();
    if (!e) return null;
    const {wall, offset} = splitDate(e.date);
    return {wall, zone: offsetLabel(offset), withTime: hasTime(e.date)};
  });

  constructor() {
    // The history of the expense, again after each change (the expense object changes).
    effect(() => {
      const e = this.expense();
      if (!e) return;
      this.tripService.listActivity(e.tripId, {expense: e.id, limit: 100}).subscribe({
        next: list => this.history.set(list),
        error: () => this.history.set([]),
      });
    });
    this.brands.load().subscribe({error: () => {}});
    effect(() => {
      this.context.load(this.tripId()).subscribe({
        next: () => {
          if (!this.expense()) {
            this.notify.showToastErrorWithTranslate('expense.form.load-error');
            this.router.navigate(['/trips', this.tripId()]);
          }
        },
        error: err => {
          this.notify.showToastErrorWithTranslate('trip.load-error', err);
          this.router.navigate(['/']);
        },
      });
    });
  }

  imageUrl(id: string): string {
    return this.expenseService.imageUrl(id);
  }

  formatRate(rate: number): string {
    return formatRate(rate, this.locale);
  }

  get rateLabel(): string {
    const e = this.expense();
    if (!e) return '';
    switch (e.rateSource) {
      case 'manual':
        return this.translate.instant('expense.rate.derived');
      case 'live':
        return this.translate.instant('expense.rate.live-at', {date: e.rateDate.slice(0, 10).split('-').reverse().join('/'), hour: e.rateDate.slice(11, 13)});
      case 'hourly':
        return this.translate.instant('expense.rate.hourly', {hour: e.rateDate.slice(11, 13)});
      case 'daily':
        return this.translate.instant('expense.rate.daily', {date: e.rateDate.split('-').reverse().join('/')});
      default:
        return '';
    }
  }
}
