import {Component, computed, effect, inject, signal} from '@angular/core';
import {ButtonModule} from 'primeng/button';
import {SkeletonModule} from 'primeng/skeleton';
import {TranslateModule} from '@ngx-translate/core';
import {ActivityEntry, TripService} from '@core/api';
import {NotificationUtilsService} from '@shared/services/notification-utils.service';
import {TripContextService} from '../../../services/trip-context.service';
import {ActivityListComponent} from '../../../components/activity-list/activity-list.component';

const PAGE = 50;

/** History of the trip, most recent first, a page at a time. */
@Component({
  selector: 'app-trip-history',
  standalone: true,
  imports: [ButtonModule, SkeletonModule, TranslateModule, ActivityListComponent],
  templateUrl: './trip-history.component.html',
})
export class TripHistoryComponent {
  protected readonly context = inject(TripContextService);
  private readonly tripService = inject(TripService);
  private readonly notify = inject(NotificationUtilsService);

  protected readonly entries = signal<ActivityEntry[]>([]);
  protected readonly loading = signal(true);
  protected readonly hasMore = signal(false);
  protected readonly existing = computed(() => new Set(this.context.expenses().map(e => e.id)));

  constructor() {
    // Reloaded when the trip or its expenses change (something was saved meanwhile).
    effect(() => {
      const trip = this.context.trip();
      this.context.expenses();
      if (trip) this.load(trip.id);
    });
  }

  private load(tripId: string, before?: string) {
    this.loading.set(true);
    this.tripService.listActivity(tripId, {before, limit: PAGE}).subscribe({
      next: list => {
        this.entries.set(before ? [...this.entries(), ...list] : list);
        this.hasMore.set(list.length === PAGE);
        this.loading.set(false);
      },
      error: err => {
        this.loading.set(false);
        this.notify.showToastErrorWithTranslate('history.error', err);
      },
    });
  }

  more() {
    const trip = this.context.trip();
    const last = this.entries().at(-1);
    if (trip && last) this.load(trip.id, last.at);
  }
}
