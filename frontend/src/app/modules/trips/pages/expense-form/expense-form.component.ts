import {Component, computed, DestroyRef, effect, inject, input, LOCALE_ID, OnDestroy, signal} from '@angular/core';
import {takeUntilDestroyed} from '@angular/core/rxjs-interop';
import {FormsModule} from '@angular/forms';
import {Router, RouterLink} from '@angular/router';
import {debounceTime, forkJoin, Observable, of, Subject, switchMap, catchError, map, tap} from 'rxjs';
import {ButtonModule} from 'primeng/button';
import {InputTextModule} from 'primeng/inputtext';
import {InputNumberModule} from 'primeng/inputnumber';
import {TextareaModule} from 'primeng/textarea';
import {DatePickerModule} from 'primeng/datepicker';
import {SelectModule} from 'primeng/select';
import {SelectButtonModule} from 'primeng/selectbutton';
import {CheckboxModule} from 'primeng/checkbox';
import {TooltipModule} from 'primeng/tooltip';
import {TranslateModule, TranslateService} from '@ngx-translate/core';
import {AttachmentKind, Expense, ExpenseImage, ExpenseInput, ExpenseService, ExpenseType, PaymentMethod, Rate, ShareInput, SplitMode, Trip} from '@core/api';
import {PAYMENT_METHODS} from '@core/config/payment-methods.config';
import {attachmentKind, isDocument, nextAttachmentKind} from '@core/config/attachment-kinds.config';
import {BrandCatalogService} from '@core/services/brand-catalog.service';
import {BrandLogoComponent} from '@shared/components/brand-logo/brand-logo.component';
import {BrandPickerDialogComponent} from '../../components/brand-picker-dialog/brand-picker-dialog.component';
import {currencyDecimals} from '@core/config/currencies.config';
import {BasicLayoutComponent} from '@shared/layouts/basic-layout/basic-layout.component';
import {CurrencySelectComponent} from '@shared/components/currency-select/currency-select.component';
import {ParticipantAvatarComponent} from '@shared/components/participant-avatar/participant-avatar.component';
import {MoneyPipe} from '@shared/pipes/money.pipe';
import {NotificationUtilsService} from '@shared/services/notification-utils.service';
import {deviceOffsetMinutes, hasTime, joinDate, OFFSETS, offsetLabel, splitDate, toDayKey} from '@shared/utils/date';
import {formatRate, previewSplit, roundMoney, splitInCents} from '@shared/utils/money';
import {TripContextService} from '../../services/trip-context.service';

interface PendingImage {
  file: File;
  url: string;
  kind: AttachmentKind;
}

const LAST_CURRENCY_KEY = 'sapik.lastCurrency.';
const LAST_PAYER_KEY = 'sapik.lastPayer.';
const LAST_PAYMENT_KEY = 'sapik.lastPayment.';

@Component({
  selector: 'app-expense-form',
  standalone: true,
  imports: [
    FormsModule, ButtonModule, InputTextModule, InputNumberModule, TextareaModule, DatePickerModule, SelectModule,
    SelectButtonModule, CheckboxModule, TooltipModule, TranslateModule,
    BasicLayoutComponent, CurrencySelectComponent, ParticipantAvatarComponent, MoneyPipe,
    BrandLogoComponent, BrandPickerDialogComponent, RouterLink,
  ],
  templateUrl: './expense-form.component.html',
  styleUrl: './expense-form.component.scss',
})
export class ExpenseFormComponent implements OnDestroy {
  /** Route parameters, bound by the router. */
  readonly tripId = input.required<string>();
  readonly expenseId = input<string | undefined>(undefined);

  protected readonly context = inject(TripContextService);
  private readonly expenseService = inject(ExpenseService);
  private readonly notify = inject(NotificationUtilsService);
  private readonly translate = inject(TranslateService);
  private readonly router = inject(Router);
  protected readonly locale = inject(LOCALE_ID);
  private readonly destroyRef = inject(DestroyRef);
  protected readonly brands = inject(BrandCatalogService);

  protected readonly trip = this.context.trip;
  protected ready = false;
  protected saving = false;
  /** The expense once saved: when its attachments then fail, trying again updates it. */
  private savedId: string | undefined;
  private initializedFor: string | null = null;

  // ── Form state ───────────────────────────────────────────────────────────

  protected type: ExpenseType = 'expense';
  protected title = '';
  protected notes = '';
  /** Brand of the expense, found in the title or picked by hand. */
  protected brand = '';
  /** Set once the brand was picked or removed by hand: the title no longer changes it. */
  private brandTouched = false;
  protected showBrandPicker = false;
  /** Day and time of the expense (wall-clock time of the place), null while the field is being typed. */
  protected wall: Date | null = new Date();
  protected offset = deviceOffsetMinutes();
  /** False when the time of the expense is unknown: only the day is saved. */
  protected withTime = true;
  protected paidBy = '';
  protected paymentMethod: PaymentMethod = '';
  protected transferTo = '';

  protected currency = '';
  protected altCurrency = '';
  protected amount: number | null = null;
  protected altAmount: number | null = null;
  /** Whether each amount was typed (true) or converted from the other (false). */
  protected amountManual = false;
  protected altManual = false;
  /** Set when the user removed the second currency, so that it is not brought back. */
  private altCleared = false;

  protected splitMode: SplitMode = 'equal';
  protected shareValues: Record<string, number> = {};
  /** Category of the expense, empty for none. */
  protected categoryId = '';
  protected tagIds = new Set<string>();

  protected images: ExpenseImage[] = [];
  protected removedImages = new Set<string>();
  /** New labels of attachments already saved, sent on save. */
  protected kindChanges = new Map<string, AttachmentKind>();
  protected readonly attachmentKind = attachmentKind;
  protected readonly isDocument = isDocument;
  protected pending: PendingImage[] = [];

  // ── Exchange rate ────────────────────────────────────────────────────────

  protected rate: Rate | null = null;
  protected rateLoading = false;
  protected rateError = false;
  private readonly rateRequests = new Subject<{from: string, to: string, at: string}>();

  protected readonly typeOptions = [
    {value: 'expense', label: 'expense.form.type-expense', icon: 'pi pi-shopping-bag'},
    {value: 'transfer', label: 'expense.form.type-transfer', icon: 'pi pi-arrow-right-arrow-left'},
  ];
  protected readonly splitOptions = [
    {value: 'equal', label: 'expense.split.equal'},
    {value: 'shares', label: 'expense.split.shares'},
    {value: 'percent', label: 'expense.split.percent'},
    {value: 'amounts', label: 'expense.split.amounts'},
  ];
  protected readonly offsetOptions = OFFSETS.map(o => ({value: o, label: offsetLabel(o)}));
  protected readonly paymentMethods = PAYMENT_METHODS;

  protected readonly isEdit = computed(() => !!this.expenseId());

  constructor() {
    this.brands.load().subscribe({error: () => {}});

    this.rateRequests.pipe(
      debounceTime(250),
      switchMap(req => {
        this.rateLoading = true;
        this.rateError = false;
        return this.expenseService.getRate(req.from, req.to, req.at).pipe(
          map(rate => ({rate, req})),
          catchError(() => of({rate: null, req})),
        );
      }),
      takeUntilDestroyed(this.destroyRef),
    ).subscribe(({rate, req}) => {
      // Ignore answers for a pair the form no longer shows.
      if (req.from !== this.currency || req.to !== this.altCurrency) return;
      this.rateLoading = false;
      this.rate = rate;
      this.rateError = !rate;
      this.recompute();
    });

    effect(() => {
      const tripId = this.tripId();
      const expenseId = this.expenseId();
      this.context.load(tripId).subscribe({
        next: () => this.init(expenseId),
        error: err => {
          this.notify.showToastErrorWithTranslate('trip.load-error', err);
          this.router.navigate(['/']);
        },
      });
    });
  }

  ngOnDestroy() {
    this.pending.forEach(p => URL.revokeObjectURL(p.url));
  }

  // ── Initialization ───────────────────────────────────────────────────────

  private init(expenseId: string | undefined) {
    const trip = this.trip();
    if (!trip) return;
    const key = `${trip.id}/${expenseId ?? 'new'}`;
    if (this.initializedFor === key) return;
    this.initializedFor = key;

    if (expenseId) {
      const existing = this.context.expenses().find(e => e.id === expenseId);
      if (existing) {
        this.fromExpense(existing, trip);
      } else {
        this.expenseService.getExpense(trip.id, expenseId).subscribe({
          next: e => this.fromExpense(e, trip),
          error: err => {
            this.notify.showToastErrorWithTranslate('expense.form.load-error', err);
            this.router.navigate(['/trips', trip.id]);
          },
        });
        return;
      }
    } else {
      this.fromDefaults(trip);
    }
  }

  private fromDefaults(trip: Trip) {
    const lastCurrency = this.read(LAST_CURRENCY_KEY + trip.id);
    const lastPayer = this.read(LAST_PAYER_KEY + trip.id);

    this.currency = lastCurrency || trip.currency;
    this.altCurrency = this.defaultAlt(trip, this.currency);
    const me = this.context.me();
    this.paidBy = me ?? (trip.participants.some(p => p.id === lastPayer) ? lastPayer! : (trip.participants[0]?.id ?? ''));
    this.shareValues = Object.fromEntries(trip.participants.map(p => [p.id, 1]));
    const lastPayment = this.read(LAST_PAYMENT_KEY + trip.id) as PaymentMethod | null;
    this.paymentMethod = PAYMENT_METHODS.some(m => m.value === lastPayment) ? lastPayment! : '';
    const now = new Date();
    now.setSeconds(0, 0);
    this.wall = now;
    this.offset = deviceOffsetMinutes();
    this.withTime = true;
    this.ready = true;
    this.requestRate();
  }

  private fromExpense(e: Expense, trip: Trip) {
    this.type = e.type;
    this.title = e.title;
    this.notes = e.notes;
    this.brand = e.brand ?? '';
    this.brandTouched = !!this.brand;
    const {wall, offset} = splitDate(e.date);
    this.wall = wall;
    this.offset = offset;
    this.withTime = hasTime(e.date);
    this.paidBy = e.paidBy;
    this.paymentMethod = e.paymentMethod ?? '';
    this.currency = e.currency;
    this.altCurrency = e.altCurrency;
    this.altCleared = !e.altCurrency;
    this.amount = e.amount;
    this.altAmount = e.altCurrency ? e.altAmount : null;
    this.amountManual = true;
    this.altManual = e.rateSource === 'manual';
    this.splitMode = e.splitMode;
    this.shareValues = Object.fromEntries(trip.participants.map(p => [p.id, 0]));
    e.shares.forEach(s => this.shareValues[s.participantId] = s.value);
    if (e.type === 'transfer') this.transferTo = e.shares[0]?.participantId ?? '';
    this.categoryId = e.categoryIds[0] ?? '';
    this.tagIds = new Set(e.tagIds ?? []);
    this.images = [...e.images];
    this.rate = e.altCurrency && e.rateSource !== 'manual'
      ? {base: e.currency, quote: e.altCurrency, rate: e.rate, source: e.rateSource, date: e.rateDate}
      : null;
    this.ready = true;
  }

  private read(key: string): string | null {
    try {
      return localStorage.getItem(key);
    } catch {
      return null;
    }
  }

  private write(key: string, value: string) {
    try {
      localStorage.setItem(key, value);
    } catch {
      // Remembering defaults is a convenience only.
    }
  }

  /** Second currency of an expense: the trip currency, or the trip's second one when paying in the trip currency. */
  private defaultAlt(trip: Trip, currency: string): string {
    const alt = currency !== trip.currency ? trip.currency : trip.altCurrency;
    return alt === currency ? '' : alt;
  }

  // ── Amounts and rate ─────────────────────────────────────────────────────

  /** The date as sent to the API: with time and offset, or the day alone. */
  get dateValue(): string {
    if (!this.wall) return '';
    return this.withTime ? joinDate(this.wall, this.offset) : toDayKey(this.wall);
  }

  /** Switches between a day and time, and a day alone when the time is unknown. */
  toggleTime() {
    this.withTime = !this.withTime;
    if (this.withTime && this.wall) {
      // Coming back from a day alone (stored at noon): start from the current time.
      const now = new Date();
      this.wall = new Date(this.wall.getFullYear(), this.wall.getMonth(), this.wall.getDate(), now.getHours(), now.getMinutes());
    }
    this.onDateChange();
  }

  onCurrencyChange(currency: string) {
    const trip = this.trip();
    if (!trip || !currency) return;
    this.currency = currency;
    this.altCurrency = this.altCleared ? '' : this.defaultAlt(trip, currency);
    if (this.amount !== null) this.amount = roundMoney(this.amount, currency);
    this.onPairChange();
  }

  onAltCurrencyChange(alt: string) {
    this.altCurrency = alt === this.currency ? '' : alt;
    this.altCleared = !this.altCurrency;
    if (!this.altCurrency) {
      // Without a second currency, the amount typed is the only one.
      this.altManual = false;
      this.altAmount = null;
      this.amountManual = this.amount !== null;
    }
    this.onPairChange();
  }

  /** A currency changed: typed amounts in the old pair no longer derive a rate. */
  private onPairChange() {
    if (this.amountManual && this.altManual) this.altManual = false;
    if (!this.amountManual && !this.altManual) this.amount = null;
    this.rate = null;
    this.requestRate();
    this.recompute();
  }

  onDateChange() {
    // A manual rate stays as typed; otherwise the rate of the new moment applies.
    if (this.wall && !(this.amountManual && this.altManual)) this.requestRate();
  }

  onAmountInput(value: number | null) {
    this.amount = value;
    this.amountManual = value !== null;
    if (!this.altManual) this.recompute();
  }

  onAltInput(value: number | null) {
    this.altAmount = value;
    this.altManual = value !== null;
    if (!this.amountManual) this.recompute();
  }

  /**
   * Makes the second currency the main one (the amount paid, in which the
   * expense is split), keeping both amounts and the rate between them.
   */
  swapCurrencies() {
    if (!this.altCurrency) return;
    const oldTotal = this.amount ?? 0;
    [this.currency, this.altCurrency] = [this.altCurrency, this.currency];
    [this.amount, this.altAmount] = [this.altAmount, this.amount];
    [this.amountManual, this.altManual] = [this.altManual, this.amountManual];
    const r = this.rate;
    this.rate = r && r.rate ? {...r, base: r.quote, quote: r.base, rate: 1 / r.rate} : null;
    if (this.splitMode === 'amounts') this.scaleAmounts(oldTotal, this.amount ?? 0);
  }

  /** Converts the amounts typed per participant to a new total, in the main currency, still adding up. */
  private scaleAmounts(from: number, to: number) {
    const ids = Object.keys(this.shareValues).filter(id => this.shareValues[id] > 0);
    if (!from || !to || !ids.length) return;
    const values = {...this.shareValues};
    ids.forEach(id => values[id] = roundMoney(values[id] * to / from, this.currency));
    // The rounding difference goes to the largest share.
    const largest = ids.reduce((a, b) => values[b] > values[a] ? b : a);
    const sum = ids.reduce((s, id) => s + values[id], 0);
    values[largest] = roundMoney(values[largest] + to - sum, this.currency);
    this.shareValues = values;
  }

  /** Converts the second amount again from the first one, at the rate of the date. */
  resetAlt() {
    this.altManual = false;
    this.amountManual = this.amount !== null;
    this.requestRate();
    this.recompute();
  }

  /** Goes back to converting the first amount from the second one. */
  resetAmount() {
    this.amountManual = false;
    this.requestRate();
    this.recompute();
  }

  private requestRate() {
    if (!this.altCurrency || !this.currency || !this.dateValue) {
      this.rate = null;
      return;
    }
    this.rateRequests.next({from: this.currency, to: this.altCurrency, at: this.dateValue});
  }

  /** Fills the converted amount from the typed one. */
  private recompute() {
    if (!this.altCurrency) {
      this.altAmount = null;
      return;
    }
    const rate = this.rate?.rate;
    if (this.amountManual && !this.altManual) {
      this.altAmount = rate && this.amount !== null ? roundMoney(this.amount * rate, this.altCurrency) : null;
    } else if (this.altManual && !this.amountManual) {
      this.amount = rate && this.altAmount !== null ? roundMoney(this.altAmount / rate, this.currency) : null;
    }
  }

  /** Rate shown under the amounts: derived from both typed amounts, or the fetched one. */
  get shownRate(): number | null {
    if (this.amountManual && this.altManual) {
      return this.amount && this.altAmount ? this.altAmount / this.amount : null;
    }
    return this.rate?.rate ?? null;
  }

  get rateLabel(): string {
    if (this.amountManual && this.altManual) return this.translate.instant('expense.rate.derived');
    const r = this.rate;
    if (!r) return '';
    switch (r.source) {
      case 'live':
        return this.translate.instant('expense.rate.live');
      case 'hourly':
        return this.translate.instant('expense.rate.hourly', {hour: r.date.slice(11, 13)});
      case 'daily':
        return this.translate.instant('expense.rate.daily', {date: r.date.split('-').reverse().join('/')});
      default:
        return '';
    }
  }

  formatRate(rate: number): string {
    return formatRate(rate, this.locale);
  }

  decimals(currency: string): number {
    return currencyDecimals(currency);
  }

  // ── Split ────────────────────────────────────────────────────────────────

  get total(): number {
    return this.amount ?? 0;
  }

  get shares(): ShareInput[] {
    if (this.type === 'transfer') {
      return this.transferTo ? [{participantId: this.transferTo, value: 1}] : [];
    }
    return (this.trip()?.participants ?? []).map(p => ({participantId: p.id, value: this.shareValues[p.id] ?? 0}));
  }

  get preview() {
    return previewSplit(this.type === 'transfer' ? 'equal' : this.splitMode, this.total, this.currency, this.shares);
  }

  /** Remaining percent or amount to assign, for the percent and amounts modes. */
  get remaining(): number | null {
    const p = this.preview;
    if (this.splitMode === 'percent') return Math.round((100 - p.sum) * 100) / 100;
    if (this.splitMode === 'amounts') return roundMoney(this.total - p.sum, this.currency);
    return null;
  }

  onSplitModeChange(mode: SplitMode) {
    const participants = this.trip()?.participants ?? [];
    const selected = participants.filter(p => (this.shareValues[p.id] ?? 0) > 0);
    const ids = (selected.length ? selected : participants).map(p => p.id);
    const values: Record<string, number> = Object.fromEntries(participants.map(p => [p.id, 0]));

    switch (mode) {
      case 'equal':
      case 'shares':
        ids.forEach(id => values[id] = 1);
        break;
      case 'percent': {
        const each = Math.floor(10000 / ids.length) / 100;
        ids.forEach((id, i) => values[id] = i === 0 ? Math.round((100 - each * (ids.length - 1)) * 100) / 100 : each);
        break;
      }
      case 'amounts': {
        // Amounts typed must be payable: cents, adding up to the total.
        const amounts = splitInCents(this.total, this.currency, ids.length);
        ids.forEach((id, i) => values[id] = amounts[i]);
        break;
      }
    }
    this.splitMode = mode;
    this.shareValues = values;
  }

  toggleParticipant(id: string) {
    this.shareValues = {...this.shareValues, [id]: (this.shareValues[id] ?? 0) > 0 ? 0 : 1};
  }

  selectAll(select: boolean) {
    const participants = this.trip()?.participants ?? [];
    this.shareValues = Object.fromEntries(participants.map(p => [p.id, select ? 1 : 0]));
  }

  /**
   * Shortcut for a personal expense: only the payer has a share. Pressed
   * again, the expense is shared equally by everyone.
   */
  togglePersonal() {
    if (this.isPersonal) {
      this.selectAll(true);
      return;
    }
    const participants = this.trip()?.participants ?? [];
    this.splitMode = 'equal';
    this.shareValues = Object.fromEntries(participants.map(p => [p.id, p.id === this.paidBy ? 1 : 0]));
  }

  /** Changes the payer; a personal expense stays personal, to the new payer. */
  setPayer(id: string) {
    const personal = this.isPersonal;
    this.paidBy = id;
    if (personal) {
      const participants = this.trip()?.participants ?? [];
      this.splitMode = 'equal';
      this.shareValues = Object.fromEntries(participants.map(p => [p.id, p.id === id ? 1 : 0]));
    }
  }

  /** In percent/amounts mode, gives what is left to a participant. */
  fillRemaining(id: string) {
    const remaining = this.remaining;
    if (remaining === null) return;
    this.shareValues = {...this.shareValues, [id]: Math.max(0, roundMoney((this.shareValues[id] ?? 0) + remaining, this.currency))};
  }

  // ── Categories & images ──────────────────────────────────────────────────

  /** Finds the brand in the title while typing, unless one was chosen by hand. */
  onTitleChange(title: string) {
    this.title = title;
    if (!this.brandTouched) this.brand = this.brands.match(title)?.key ?? '';
  }

  pickBrand(key: string) {
    this.brand = key;
    this.brandTouched = true;
    if (!this.title.trim()) this.title = this.brands.get(key)?.name ?? '';
  }

  removeBrand() {
    this.brand = '';
    this.brandTouched = true;
  }

  /** Selects a payment method, or clears it when it is already selected. */
  togglePaymentMethod(method: PaymentMethod) {
    this.paymentMethod = this.paymentMethod === method ? '' : method;
  }

  /** Selects a category, or removes it when it is already selected. */
  toggleCategory(id: string) {
    this.categoryId = this.categoryId === id ? '' : id;
  }

  toggleTag(id: string) {
    const next = new Set(this.tagIds);
    if (next.has(id)) next.delete(id); else next.add(id);
    this.tagIds = next;
  }

  onFiles(event: Event) {
    const input = event.target as HTMLInputElement;
    const files = Array.from(input.files ?? []);
    // A PDF is most often a ticket or a booking; pictures are left unlabelled.
    this.pending = [...this.pending, ...files.map(file => ({
      file,
      url: URL.createObjectURL(file),
      kind: (file.type === 'application/pdf' ? 'ticket' : '') as AttachmentKind,
    }))];
    input.value = '';
  }

  removePending(p: PendingImage) {
    URL.revokeObjectURL(p.url);
    this.pending = this.pending.filter(x => x !== p);
  }

  toggleRemoveImage(img: ExpenseImage) {
    const next = new Set(this.removedImages);
    if (next.has(img.id)) next.delete(img.id); else next.add(img.id);
    this.removedImages = next;
  }

  /** Label currently shown for a saved attachment (changed or not). */
  imageKind(img: ExpenseImage): AttachmentKind {
    return this.kindChanges.get(img.id) ?? img.kind ?? '';
  }

  /** Taps on the badge cycle through the labels. */
  cycleImageKind(img: ExpenseImage) {
    const next = nextAttachmentKind(this.imageKind(img));
    const changes = new Map(this.kindChanges);
    if (next === (img.kind ?? '')) changes.delete(img.id); else changes.set(img.id, next);
    this.kindChanges = changes;
  }

  cyclePendingKind(p: PendingImage) {
    this.pending = this.pending.map(x => x === p ? {...x, kind: nextAttachmentKind(x.kind)} : x);
  }

  imageUrl(img: ExpenseImage): string {
    return this.expenseService.imageUrl(img.id);
  }

  // ── Save ─────────────────────────────────────────────────────────────────

  get canSave(): boolean {
    const hasAmount = (this.amount ?? 0) > 0 || (this.altAmount ?? 0) > 0;
    const hasTitle = !!this.title.trim() || !!this.categoryId || this.type === 'transfer';
    if (this.type === 'transfer' && (!this.transferTo || this.transferTo === this.paidBy)) return false;
    return !this.saving && hasTitle && !!this.wall && !!this.paidBy && !!this.currency && hasAmount && this.preview.valid;
  }

  /** An expense paid by its only beneficiary: only that person will see it. */
  get isPersonal(): boolean {
    const shares = this.shares.filter(s => s.value > 0);
    return this.type === 'expense' && shares.length === 1 && shares[0].participantId === this.paidBy;
  }

  private buildInput(): ExpenseInput {
    const trip = this.trip()!;
    let title = this.title.trim();
    if (!title && this.type === 'transfer') {
      const from = this.context.participant(this.paidBy)?.name;
      const to = this.context.participant(this.transferTo)?.name;
      title = this.translate.instant('balance.settle-expense-title', {from, to});
    }
    if (!title) {
      title = trip.categories.find(c => c.id === this.categoryId)?.name ?? '';
    }

    return {
      type: this.type,
      title,
      notes: this.notes.trim(),
      brand: this.type === 'transfer' ? '' : this.brand,
      date: this.dateValue,
      paidBy: this.paidBy,
      paymentMethod: this.paymentMethod,
      currency: this.currency,
      amount: this.amountManual || !this.altManual ? this.amount : null,
      altCurrency: this.altCurrency,
      altAmount: this.altManual ? this.altAmount : null,
      splitMode: this.type === 'transfer' ? 'equal' : this.splitMode,
      shares: this.shares.filter(s => s.value > 0),
      categoryIds: this.type === 'transfer' || !trip.categories.some(c => c.id === this.categoryId) ? [] : [this.categoryId],
      tagIds: this.type === 'transfer' ? [] : (trip.tags ?? []).filter(t => this.tagIds.has(t.id)).map(t => t.id),
    };
  }

  save() {
    const trip = this.trip();
    if (!trip || !this.canSave) return;
    this.saving = true;

    const input = this.buildInput();
    let stored = false;
    const id = this.expenseId() ?? this.savedId;
    const request = id ? this.expenseService.updateExpense(trip.id, id, input) : this.expenseService.createExpense(trip.id, input);

    request.pipe(
      switchMap(saved => {
        stored = true;
        this.savedId = saved.id;
        // What is done leaves the form, so that trying again does not do it twice.
        const steps: Observable<unknown>[] = [...this.removedImages].map(imageId => this.expenseService.deleteImage(imageId).pipe(tap(() => {
          this.images = this.images.filter(img => img.id !== imageId);
          this.removedImages.delete(imageId);
        })));
        this.kindChanges.forEach((kind, imageId) => {
          if (!this.removedImages.has(imageId)) steps.push(this.expenseService.updateImageKind(imageId, kind));
        });
        if (this.pending.length) {
          steps.push(this.expenseService.uploadImages(trip.id, saved.id, this.pending.map(p => ({file: p.file, kind: p.kind}))).pipe(tap(images => {
            this.images = [...this.images, ...images];
            [...this.pending].forEach(p => this.removePending(p));
          })));
        }
        const done$: Observable<unknown> = steps.length ? forkJoin(steps) : of(null);
        return done$.pipe(map(() => saved));
      }),
      switchMap(saved => this.context.refresh().pipe(map(() => saved))),
    ).subscribe({
      next: saved => {
        this.saving = false;
        this.write(LAST_CURRENCY_KEY + trip.id, saved.currency);
        this.write(LAST_PAYER_KEY + trip.id, saved.paidBy);
        this.write(LAST_PAYMENT_KEY + trip.id, saved.paymentMethod);
        this.notify.showToastSuccessWithTranslate(this.isEdit() ? 'expense.form.updated' : 'expense.form.created');
        this.router.navigate(['/trips', trip.id, 'expenses'], {replaceUrl: true, state: {restoreScroll: true}});
      },
      error: err => {
        this.saving = false;
        if (stored) {
          this.notify.showToastErrorWithTranslate('expense.form.attachments-error', err, 6000);
          this.context.refresh().subscribe({error: () => {}});
          return;
        }
        this.notify.showToastErrorWithTranslate(err?.status === 502 ? 'expense.form.rate-error' : 'expense.form.error', err, 6000);
      },
    });
  }

  delete() {
    const trip = this.trip();
    const id = this.expenseId();
    if (!trip || !id) return;
    this.notify.showDeleteConfirmation(() => {
      this.expenseService.deleteExpense(trip.id, id).pipe(
        switchMap(() => this.context.refresh()),
      ).subscribe({
        next: () => {
          this.notify.showToastSuccessWithTranslate('expense.form.deleted');
          this.router.navigate(['/trips', trip.id, 'expenses'], {replaceUrl: true, state: {restoreScroll: true}});
        },
        error: err => this.notify.showToastErrorWithTranslate('expense.form.error', err),
      });
    });
  }
}
