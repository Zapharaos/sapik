import {inject, Injectable} from '@angular/core';
import {Router} from '@angular/router';
import {Observable, Subject} from 'rxjs';
import {TranslateService} from '@ngx-translate/core';
import {Trip, TripService} from '@core/api';
import {NotificationUtilsService} from '@shared/services/notification-utils.service';

/**
 * Archive, duplicate and delete trips, with their confirmations and messages,
 * shared by the trip list and the trip settings.
 */
@Injectable({
  providedIn: 'root'
})
export class TripActionsService {
  private readonly tripService = inject(TripService);
  private readonly notify = inject(NotificationUtilsService);
  private readonly translate = inject(TranslateService);
  private readonly router = inject(Router);

  /** Archives an active trip, or restores an archived one. Emits the updated trip. */
  toggleArchive(trip: Trip): Observable<Trip> {
    const archived = !trip.archivedAt;
    const done = new Subject<Trip>();
    this.tripService.archiveTrip(trip.id, archived).subscribe({
      next: updated => {
        this.notify.showToastSuccessWithTranslate(archived ? 'trip.actions.archived' : 'trip.actions.restored');
        done.next(updated);
        done.complete();
      },
      error: err => {
        this.notify.showToastErrorWithTranslate('trip.actions.error', err);
        done.complete();
      },
    });
    return done;
  }

  /** Creates a copy of the trip (same group and categories, no expenses) and opens it. */
  duplicate(trip: Trip): void {
    const name = this.translate.instant('trip.actions.copy-name', {name: trip.name});
    this.tripService.duplicateTrip(trip.id, name).subscribe({
      next: copy => {
        this.notify.showToastSuccessWithTranslate('trip.actions.duplicated');
        this.router.navigate(['/trips', copy.id, 'settings']);
      },
      error: err => this.notify.showToastErrorWithTranslate('trip.actions.error', err),
    });
  }

  /** Asks for confirmation, then deletes the trip with its expenses and pictures. Emits once deleted. */
  delete(trip: Trip): Observable<void> {
    const done = new Subject<void>();
    this.notify.showDeleteConfirmation(() => {
      this.tripService.deleteTrip(trip.id).subscribe({
        next: () => {
          this.notify.showToastSuccessWithTranslate('settings.trip.deleted');
          done.next();
          done.complete();
        },
        error: err => {
          this.notify.showToastErrorWithTranslate('settings.trip.error', err);
          done.complete();
        },
      });
    }, () => done.complete(), this.translate.instant('settings.trip.delete-confirm', {name: trip.name}));
    return done;
  }
}
