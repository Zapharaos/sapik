import {Component, effect, inject, model, output} from '@angular/core';
import {FormsModule} from '@angular/forms';
import {DialogModule} from 'primeng/dialog';
import {ButtonModule} from 'primeng/button';
import {InputTextModule} from 'primeng/inputtext';
import {CheckboxModule} from 'primeng/checkbox';
import {SelectButtonModule} from 'primeng/selectbutton';
import {TranslateModule} from '@ngx-translate/core';
import {Observable} from 'rxjs';
import {ImportResult, Trip, TripService} from '@core/api';
import {NotificationUtilsService} from '@shared/services/notification-utils.service';

type Source = 'tricount' | 'sapik';

/**
 * Creates a trip from the share link of a Tricount or from a Sapik backup,
 * then tells what was imported.
 */
@Component({
  selector: 'app-trip-import-dialog',
  standalone: true,
  imports: [FormsModule, DialogModule, ButtonModule, InputTextModule, CheckboxModule, SelectButtonModule, TranslateModule],
  templateUrl: './trip-import-dialog.component.html',
})
export class TripImportDialogComponent {
  readonly visible = model(false);
  readonly imported = output<Trip>();

  private readonly tripService = inject(TripService);
  private readonly notify = inject(NotificationUtilsService);

  protected readonly sources = [
    {value: 'tricount', label: 'trip.import.tricount'},
    {value: 'sapik', label: 'trip.import.sapik'},
  ];
  protected source: Source = 'tricount';
  protected link = '';
  protected file: File | null = null;
  protected withFiles = true;
  protected importing = false;
  protected result: ImportResult | null = null;

  constructor() {
    // Start afresh each time the dialog opens.
    effect(() => {
      if (!this.visible()) return;
      this.link = '';
      this.file = null;
      this.result = null;
      this.importing = false;
    });
  }

  get canImport(): boolean {
    return !this.importing && (this.source === 'tricount' ? !!this.link.trim() : !!this.file);
  }

  pickFile(event: Event) {
    this.file = (event.target as HTMLInputElement).files?.[0] ?? null;
  }

  submit() {
    if (!this.canImport) return;
    const request: Observable<ImportResult> = this.source === 'tricount'
      ? this.tripService.importTricount(this.link.trim(), this.withFiles)
      : this.tripService.importBackup(this.file!, this.withFiles);
    this.importing = true;
    request.subscribe({
      next: result => {
        this.importing = false;
        this.result = result;
      },
      error: err => {
        this.importing = false;
        this.notify.showToastErrorWithTranslate(this.source === 'tricount' ? 'trip.import.tricount-error' : 'trip.import.error', err, 8000);
      },
    });
  }

  open() {
    const trip = this.result?.trip;
    this.visible.set(false);
    if (trip) this.imported.emit(trip);
  }
}
