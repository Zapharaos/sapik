import {Component, inject} from '@angular/core';
import {FormsModule} from '@angular/forms';
import {DatePipe} from '@angular/common';
import {Router} from '@angular/router';
import {ButtonModule} from 'primeng/button';
import {InputTextModule} from 'primeng/inputtext';
import {TranslateModule, TranslateService} from '@ngx-translate/core';
import {Category, Participant, Trip, TripService} from '@core/api';
import {ParticipantAvatarComponent} from '@shared/components/participant-avatar/participant-avatar.component';
import {NotificationUtilsService} from '@shared/services/notification-utils.service';
import {TripContextService} from '../../../services/trip-context.service';
import {TripFormDialogComponent} from '../../../components/trip-form-dialog/trip-form-dialog.component';
import {TripActionsService} from '../../../services/trip-actions.service';
import {LocaleService} from '@core/services/locale.service';
import {dayToDate, daysBetween} from '@shared/utils/date';

const COLORS = ['#f43f5e', '#f97316', '#eab308', '#22c55e', '#14b8a6', '#06b6d4', '#3b82f6', '#6366f1', '#8b5cf6', '#ec4899', '#64748b'];

@Component({
  selector: 'app-trip-settings',
  standalone: true,
  imports: [FormsModule, DatePipe, ButtonModule, InputTextModule, TranslateModule, ParticipantAvatarComponent, TripFormDialogComponent],
  templateUrl: './trip-settings.component.html',
  styleUrl: './trip-settings.component.scss',
})
export class TripSettingsComponent {
  protected readonly context = inject(TripContextService);
  private readonly tripService = inject(TripService);
  private readonly notify = inject(NotificationUtilsService);
  private readonly translate = inject(TranslateService);
  private readonly router = inject(Router);
  private readonly actions = inject(TripActionsService);
  private readonly locale = inject(LocaleService);

  protected readonly colors = COLORS;
  protected readonly dayToDate = dayToDate;
  protected readonly daysBetween = daysBetween;
  protected showEdit = false;

  protected newParticipant = '';
  protected editingParticipant: {id: string, name: string, color: string} | null = null;

  protected newCategory = {name: '', icon: '🏷️', color: COLORS[6]};
  protected editingCategory: {id: string, name: string, icon: string, color: string} | null = null;

  private get tripId(): string {
    return this.context.trip()!.id;
  }

  onTripSaved(trip: Trip) {
    this.reload();
    this.context.trip.set(trip);
  }

  private reload() {
    this.context.refresh().subscribe();
  }

  private fail(key: string) {
    return (err: unknown) => this.notify.showToastErrorWithTranslate(key, err);
  }

  // ── Participants ─────────────────────────────────────────────────────────

  addParticipant() {
    const name = this.newParticipant.trim();
    if (!name) return;
    this.tripService.addParticipant(this.tripId, {name}).subscribe({
      next: () => {
        this.newParticipant = '';
        this.reload();
      },
      error: this.fail('settings.participants.error'),
    });
  }

  editParticipant(p: Participant) {
    this.editingParticipant = {id: p.id, name: p.name, color: p.color};
  }

  saveParticipant() {
    const p = this.editingParticipant;
    if (!p?.name.trim()) return;
    this.tripService.updateParticipant(this.tripId, p.id, {name: p.name.trim(), color: p.color}).subscribe({
      next: () => {
        this.editingParticipant = null;
        this.reload();
      },
      error: this.fail('settings.participants.error'),
    });
  }

  deleteParticipant(p: Participant) {
    this.notify.showDeleteConfirmation(() => {
      this.tripService.deleteParticipant(this.tripId, p.id).subscribe({
        next: () => this.reload(),
        error: err => this.notify.showToastErrorWithTranslate(
          err?.status === 409 ? 'settings.participants.in-use' : 'settings.participants.error'),
      });
    }, undefined, this.translate.instant('settings.participants.delete-confirm', {name: p.name}));
  }

  // ── Categories ───────────────────────────────────────────────────────────

  addCategory() {
    const c = this.newCategory;
    if (!c.name.trim()) return;
    this.tripService.addCategory(this.tripId, {name: c.name.trim(), icon: c.icon, color: c.color}).subscribe({
      next: () => {
        this.newCategory = {name: '', icon: '🏷️', color: COLORS[6]};
        this.reload();
      },
      error: this.fail('settings.categories.error'),
    });
  }

  editCategory(c: Category) {
    this.editingCategory = {id: c.id, name: c.name, icon: c.icon, color: c.color};
  }

  saveCategory() {
    const c = this.editingCategory;
    if (!c?.name.trim()) return;
    this.tripService.updateCategory(this.tripId, c.id, {name: c.name.trim(), icon: c.icon, color: c.color}).subscribe({
      next: () => {
        this.editingCategory = null;
        this.reload();
      },
      error: this.fail('settings.categories.error'),
    });
  }

  deleteCategory(c: Category) {
    this.notify.showDeleteConfirmation(() => {
      this.tripService.deleteCategory(this.tripId, c.id).subscribe({
        next: () => this.reload(),
        error: this.fail('settings.categories.error'),
      });
    }, undefined, this.translate.instant('settings.categories.delete-confirm', {name: c.name}));
  }

  // ── Trip ─────────────────────────────────────────────────────────────────

  /** Downloads the trip as an Excel workbook or a CSV file. */
  export(format: 'xlsx' | 'csv') {
    const trip = this.context.trip();
    if (!trip) return;
    const link = document.createElement('a');
    link.href = this.tripService.exportUrl(trip.id, format, this.locale.getCurrentLocaleConfig().language, this.context.me());
    link.rel = 'noopener';
    document.body.appendChild(link);
    link.click();
    link.remove();
  }

  toggleArchive() {
    const trip = this.context.trip();
    if (!trip) return;
    this.actions.toggleArchive(trip).subscribe(updated => this.context.trip.set(updated));
  }

  duplicate() {
    const trip = this.context.trip();
    if (trip) this.actions.duplicate(trip);
  }

  deleteTrip() {
    const trip = this.context.trip();
    if (!trip) return;
    this.actions.delete(trip).subscribe(() => {
      this.context.trip.set(null);
      this.router.navigate(['/']);
    });
  }
}
