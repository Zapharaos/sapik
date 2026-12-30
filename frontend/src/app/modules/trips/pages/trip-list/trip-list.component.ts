import {Component, computed, inject, OnInit, signal} from '@angular/core';
import {DatePipe, NgTemplateOutlet} from '@angular/common';
import {Router} from '@angular/router';
import {ButtonModule} from 'primeng/button';
import {SkeletonModule} from 'primeng/skeleton';
import {MenuModule} from 'primeng/menu';
import {MenuItem} from 'primeng/api';
import {TranslateModule, TranslateService} from '@ngx-translate/core';
import {Trip, TripService} from '@core/api';
import {BasicLayoutComponent} from '@shared/layouts/basic-layout/basic-layout.component';
import {ParticipantAvatarComponent} from '@shared/components/participant-avatar/participant-avatar.component';
import {MoneyPipe} from '@shared/pipes/money.pipe';
import {NotificationUtilsService} from '@shared/services/notification-utils.service';
import {dayToDate} from '@shared/utils/date';
import {TripFormDialogComponent} from '../../components/trip-form-dialog/trip-form-dialog.component';
import {TripImportDialogComponent} from '../../components/trip-import-dialog/trip-import-dialog.component';
import {TripActionsService} from '../../services/trip-actions.service';
import {SessionService} from '@core/services/session.service';

@Component({
  selector: 'app-trip-list',
  standalone: true,
  imports: [
    DatePipe, NgTemplateOutlet, ButtonModule, SkeletonModule, MenuModule, TranslateModule,
    BasicLayoutComponent, ParticipantAvatarComponent, MoneyPipe, TripFormDialogComponent, TripImportDialogComponent,
  ],
  templateUrl: './trip-list.component.html',
  styleUrl: './trip-list.component.scss',
})
export class TripListComponent implements OnInit {
  private readonly tripService = inject(TripService);
  private readonly router = inject(Router);
  private readonly notify = inject(NotificationUtilsService);
  private readonly actions = inject(TripActionsService);
  private readonly translate = inject(TranslateService);
  private readonly session = inject(SessionService);

  /** Only accounts create trips: people who came with a participant link take part in one. */
  protected readonly canCreate = computed(() => !!this.session.user());
  protected readonly trips = signal<Trip[]>([]);
  protected readonly activeTrips = computed(() => this.trips().filter(t => !t.archivedAt));
  protected readonly archivedTrips = computed(() => this.trips().filter(t => !!t.archivedAt));
  protected showArchived = false;

  /** Actions of the trip whose menu is open. */
  protected menuItems: MenuItem[] = [];
  protected loading = true;
  protected showCreate = false;
  protected showImport = false;
  protected readonly dayToDate = dayToDate;

  ngOnInit() {
    this.tripService.listTrips().subscribe({
      next: trips => {
        this.trips.set(trips);
        this.loading = false;
      },
      error: err => {
        this.loading = false;
        this.notify.showToastErrorWithTranslate('trip.list.error', err);
      }
    });
  }

  open(trip: Trip) {
    this.router.navigate(['/trips', trip.id]);
  }

  openMenu(event: Event, trip: Trip, menu: {toggle: (event: Event) => void}) {
    event.stopPropagation();
    this.menuItems = [
      {
        label: this.translate.instant(trip.archivedAt ? 'trip.actions.restore' : 'trip.actions.archive'),
        icon: trip.archivedAt ? 'pi pi-replay' : 'pi pi-inbox',
        command: () => this.actions.toggleArchive(trip).subscribe(updated =>
          this.trips.update(list => list.map(t => t.id === updated.id ? updated : t))),
      },
      {
        label: this.translate.instant('trip.actions.duplicate'),
        icon: 'pi pi-copy',
        command: () => this.actions.duplicate(trip),
      },
      {separator: true},
      {
        label: this.translate.instant('messages.delete'),
        icon: 'pi pi-trash',
        styleClass: 'menu-danger',
        command: () => this.actions.delete(trip).subscribe(() =>
          this.trips.update(list => list.filter(t => t.id !== trip.id))),
      },
    ];
    menu.toggle(event);
  }

  onCreated(trip: Trip) {
    this.router.navigate(['/trips', trip.id]);
  }
}
