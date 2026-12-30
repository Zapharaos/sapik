import {Component, effect, inject, input, model, output} from '@angular/core';
import {FormsModule} from '@angular/forms';
import {DialogModule} from 'primeng/dialog';
import {ButtonModule} from 'primeng/button';
import {InputTextModule} from 'primeng/inputtext';
import {TextareaModule} from 'primeng/textarea';
import {DatePickerModule} from 'primeng/datepicker';
import {TranslateModule} from '@ngx-translate/core';
import {Trip, TripInput, TripService} from '@core/api';
import {CurrencySelectComponent} from '@shared/components/currency-select/currency-select.component';
import {NotificationUtilsService} from '@shared/services/notification-utils.service';
import {dayToDate, toDayKey} from '@shared/utils/date';

const EMOJIS = ['🌍', '🏖️', '🏔️', '🗾', '🗽', '🏝️', '🚐', '⛺', '🎿', '🍷', '🥐', '🍜', '🌮', '🎉', '🏰', '🌵'];

/**
 * Creates a trip, or edits one when `trip` is set.
 */
@Component({
  selector: 'app-trip-form-dialog',
  standalone: true,
  imports: [FormsModule, DialogModule, ButtonModule, InputTextModule, TextareaModule, DatePickerModule, TranslateModule, CurrencySelectComponent],
  templateUrl: './trip-form-dialog.component.html',
  styleUrl: './trip-form-dialog.component.scss',
})
export class TripFormDialogComponent {
  readonly visible = model(false);
  readonly trip = input<Trip | null>(null);
  readonly saved = output<Trip>();

  private readonly tripService = inject(TripService);
  private readonly notify = inject(NotificationUtilsService);

  protected readonly emojis = EMOJIS;
  protected form: TripInput = this.emptyForm();
  protected dates: Date[] | null = null;
  protected participants: string[] = [];
  protected newParticipant = '';
  protected saving = false;

  constructor() {
    // Reset the form each time the dialog opens.
    effect(() => {
      if (!this.visible()) return;
      const t = this.trip();
      if (t) {
        this.form = {
          name: t.name, description: t.description, emoji: t.emoji,
          currency: t.currency, altCurrency: t.altCurrency, startDate: t.startDate, endDate: t.endDate,
        };
        this.dates = t.startDate ? [dayToDate(t.startDate), ...(t.endDate ? [dayToDate(t.endDate)] : [])] : null;
      } else {
        this.form = this.emptyForm();
        this.dates = null;
        this.participants = [];
      }
      this.newParticipant = '';
    });
  }

  private emptyForm(): TripInput {
    return {name: '', description: '', emoji: '🌍', currency: 'EUR', altCurrency: '', startDate: '', endDate: ''};
  }

  addParticipant() {
    const name = this.newParticipant.trim();
    if (!name) return;
    if (!this.participants.some(p => p.toLowerCase() === name.toLowerCase())) {
      this.participants = [...this.participants, name];
    }
    this.newParticipant = '';
  }

  removeParticipant(name: string) {
    this.participants = this.participants.filter(p => p !== name);
  }

  get canSave(): boolean {
    return !!this.form.name.trim() && !!this.form.currency && !this.saving;
  }

  save() {
    if (!this.canSave) return;
    // A name still in the input counts as added.
    this.addParticipant();

    const input: TripInput = {
      ...this.form,
      altCurrency: this.form.altCurrency === this.form.currency ? '' : (this.form.altCurrency || ''),
      startDate: toDayKey(this.dates?.[0]),
      endDate: toDayKey(this.dates?.[1] ?? null),
    };
    const t = this.trip();
    if (!t) input.participants = this.participants;

    this.saving = true;
    const request = t ? this.tripService.updateTrip(t.id, input) : this.tripService.createTrip(input);
    request.subscribe({
      next: saved => {
        this.saving = false;
        this.visible.set(false);
        this.notify.showToastSuccessWithTranslate(t ? 'trip.form.updated' : 'trip.form.created');
        this.saved.emit(saved);
      },
      error: err => {
        this.saving = false;
        this.notify.showToastErrorWithTranslate('trip.form.error', err);
      }
    });
  }
}
