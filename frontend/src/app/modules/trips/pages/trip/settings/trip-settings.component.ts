import {Component, computed, inject, signal} from '@angular/core';
import {FormsModule} from '@angular/forms';
import {DatePipe} from '@angular/common';
import {Router} from '@angular/router';
import {ButtonModule} from 'primeng/button';
import {InputTextModule} from 'primeng/inputtext';
import {DialogModule} from 'primeng/dialog';
import {CheckboxModule} from 'primeng/checkbox';
import {TranslateModule, TranslateService} from '@ngx-translate/core';
import {Category, ImportLabelsResult, Participant, Tag, Trip, TripService} from '@core/api';
import {ParticipantAvatarComponent} from '@shared/components/participant-avatar/participant-avatar.component';
import {NotificationUtilsService} from '@shared/services/notification-utils.service';
import {TripContextService} from '../../../services/trip-context.service';
import {TripFormDialogComponent} from '../../../components/trip-form-dialog/trip-form-dialog.component';
import {LabelsImportDialogComponent} from '../../../components/labels-import-dialog/labels-import-dialog.component';
import {TripActionsService} from '../../../services/trip-actions.service';
import {LocaleService} from '@core/services/locale.service';
import {dayToDate, daysBetween} from '@shared/utils/date';
import {appLink, copyText, shareLink} from '@shared/utils/share';

const COLORS = ['#f43f5e', '#f97316', '#eab308', '#22c55e', '#14b8a6', '#06b6d4', '#3b82f6', '#6366f1', '#8b5cf6', '#ec4899', '#64748b'];

@Component({
  selector: 'app-trip-settings',
  standalone: true,
  imports: [FormsModule, DatePipe, ButtonModule, InputTextModule, DialogModule, CheckboxModule, TranslateModule, ParticipantAvatarComponent, TripFormDialogComponent, LabelsImportDialogComponent],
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
  /** Whether the backup includes the attachments. */
  protected backupFiles = true;
  /** Settings are changed by the owner of the trip; participants see them. */
  protected readonly owner = this.context.isOwner;

  /** Participant whose sharing dialog is open (kept fresh across reloads). */
  private readonly sharingId = signal<string | null>(null);
  protected readonly sharing = computed(() => this.context.trip()?.participants.find(p => p.id === this.sharingId()) ?? null);
  /** Link just created, shown until the dialog is closed (it cannot be shown again). */
  protected shareUrl = '';

  protected newParticipant = '';
  protected editingParticipant: {id: string, name: string, color: string} | null = null;

  protected newCategory = {name: '', icon: '🏷️', color: COLORS[6]};
  protected editingCategory: {id: string, name: string, icon: string, color: string} | null = null;
  protected newTag = {name: '', icon: '📍', color: COLORS[9]};
  protected editingTag: {id: string, name: string, icon: string, color: string} | null = null;
  protected showLabelsImport = false;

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

  // ── Sharing ──────────────────────────────────────────────────────────────

  openShare(p: Participant) {
    this.shareUrl = '';
    this.sharingId.set(p.id);
  }

  closeShare() {
    this.sharingId.set(null);
    this.shareUrl = '';
  }

  createLink(p: Participant) {
    const create = () => this.tripService.createLink(this.tripId, p.id).subscribe({
      next: ({token}) => {
        this.shareUrl = appLink(`/join/${token}`);
        this.reload();
      },
      error: this.fail('share.error'),
    });
    if (!p.hasLink) {
      create();
      return;
    }
    this.notify.showYesNoConfirmationDialog(this.translate.instant('share.renew-confirm', {name: p.name}),
      this.translate.instant('share.renew'), create);
  }

  async share(p: Participant) {
    const trip = this.context.trip();
    const result = await shareLink(this.shareUrl, trip?.name ?? 'Sapik',
      this.translate.instant('share.message', {name: p.name, trip: trip?.name ?? ''}));
    this.tellCopied(result);
  }

  async copy() {
    this.tellCopied(await copyText(this.shareUrl));
  }

  private tellCopied(result: 'shared' | 'copied' | 'failed') {
    if (result === 'copied') this.notify.showToastSuccessWithTranslate('share.copied');
    if (result === 'failed') this.notify.showToastWarningWithTranslate('share.copy-failed');
  }

  revokeLink(p: Participant) {
    this.notify.showDeleteConfirmation(() => {
      this.tripService.deleteLink(this.tripId, p.id).subscribe({
        next: () => {
          this.shareUrl = '';
          this.reload();
        },
        error: this.fail('share.error'),
      });
    }, undefined, this.translate.instant('share.revoke-confirm', {name: p.name}));
  }

  unlink(p: Participant) {
    this.notify.showYesNoConfirmationDialog(this.translate.instant('share.unlink-confirm', {name: p.name, user: p.userName}),
      this.translate.instant('share.unlink', {name: p.userName}), () => {
        this.tripService.unclaim(this.tripId, p.id).subscribe({
          next: () => this.reload(),
          error: err => err?.status === 409
            ? this.notify.showToastErrorWithTranslate('share.unlink-personal', undefined, 6000)
            : this.fail('share.error')(err),
        });
      });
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

  // ── Tags ─────────────────────────────────────────────────────────────────

  addTag() {
    const t = this.newTag;
    if (!t.name.trim()) return;
    this.tripService.addTag(this.tripId, {name: t.name.trim(), icon: t.icon.trim(), color: t.color}).subscribe({
      next: () => {
        this.newTag = {name: '', icon: '📍', color: COLORS[9]};
        this.reload();
      },
      error: this.failTag(),
    });
  }

  editTag(t: Tag) {
    this.editingTag = {id: t.id, name: t.name, icon: t.icon, color: t.color};
  }

  saveTag() {
    const t = this.editingTag;
    if (!t?.name.trim()) return;
    this.tripService.updateTag(this.tripId, t.id, {name: t.name.trim(), icon: t.icon.trim(), color: t.color}).subscribe({
      next: () => {
        this.editingTag = null;
        this.reload();
      },
      error: this.failTag(),
    });
  }

  deleteTag(t: Tag) {
    this.notify.showDeleteConfirmation(() => {
      this.tripService.deleteTag(this.tripId, t.id).subscribe({
        next: () => this.reload(),
        error: this.failTag(),
      });
    }, undefined, this.translate.instant('settings.tags.delete-confirm', {name: t.name}));
  }

  /** Tells what was copied from another trip. */
  onLabelsImported(result: ImportLabelsResult) {
    this.reload();
    this.notify.showToastSuccess(this.translate.instant('labels-import.done', {categories: result.categories, tags: result.tags}));
  }

  /** A tag of that name already exists (409), or another error. */
  private failTag() {
    return (err: {status?: number}) => err?.status === 409
      ? this.notify.showToastErrorWithTranslate('settings.tags.exists', err)
      : this.fail('settings.tags.error')(err);
  }

  // ── Trip ─────────────────────────────────────────────────────────────────

  /** Downloads the trip as an Excel workbook or a CSV file. */
  export(format: 'xlsx' | 'csv') {
    const trip = this.context.trip();
    if (trip) this.download(this.tripService.exportUrl(trip.id, format, this.locale.getCurrentLocaleConfig().language));
  }

  /** Downloads the Sapik backup of the trip, to import it back later. */
  backup() {
    const trip = this.context.trip();
    if (trip) this.download(this.tripService.backupUrl(trip.id, this.backupFiles));
  }

  private download(url: string) {
    const link = document.createElement('a');
    link.href = url;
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
