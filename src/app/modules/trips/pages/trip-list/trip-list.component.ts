import {Component, inject, OnInit} from '@angular/core';
import {DatePipe} from '@angular/common';
import {Router} from '@angular/router';
import {ButtonModule} from 'primeng/button';
import {SkeletonModule} from 'primeng/skeleton';
import {TranslateModule} from '@ngx-translate/core';
import {Trip, TripService} from '@core/api';
import {BasicLayoutComponent} from '@shared/layouts/basic-layout/basic-layout.component';
import {ParticipantAvatarComponent} from '@shared/components/participant-avatar/participant-avatar.component';
import {MoneyPipe} from '@shared/pipes/money.pipe';
import {NotificationUtilsService} from '@shared/services/notification-utils.service';
import {dayToDate} from '@shared/utils/date';
import {TripFormDialogComponent} from '../../components/trip-form-dialog/trip-form-dialog.component';

@Component({
  selector: 'app-trip-list',
  standalone: true,
  imports: [
    DatePipe, ButtonModule, SkeletonModule, TranslateModule,
    BasicLayoutComponent, ParticipantAvatarComponent, MoneyPipe, TripFormDialogComponent,
  ],
  templateUrl: './trip-list.component.html',
  styleUrl: './trip-list.component.scss',
})
export class TripListComponent implements OnInit {
  private readonly tripService = inject(TripService);
  private readonly router = inject(Router);
  private readonly notify = inject(NotificationUtilsService);

  protected trips: Trip[] = [];
  protected loading = true;
  protected showCreate = false;
  protected readonly dayToDate = dayToDate;

  ngOnInit() {
    this.tripService.listTrips().subscribe({
      next: trips => {
        this.trips = trips;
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

  onCreated(trip: Trip) {
    this.router.navigate(['/trips', trip.id]);
  }
}
