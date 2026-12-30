import {Component, computed, effect, inject, input} from '@angular/core';
import {budgetLevel} from '../../components/budget-card/budget-card.component';
import {Router, RouterLink, RouterLinkActive, RouterOutlet} from '@angular/router';
import {DatePipe} from '@angular/common';
import {dayToDate} from '@shared/utils/date';
import {SkeletonModule} from 'primeng/skeleton';
import {DialogModule} from 'primeng/dialog';
import {TranslateModule} from '@ngx-translate/core';
import {BasicLayoutComponent} from '@shared/layouts/basic-layout/basic-layout.component';
import {MoneyPipe} from '@shared/pipes/money.pipe';
import {ParticipantAvatarComponent} from '@shared/components/participant-avatar/participant-avatar.component';
import {NotificationUtilsService} from '@shared/services/notification-utils.service';
import {totalIn} from '@shared/utils/expense';
import {TripContextService} from '../../services/trip-context.service';
import {Participant} from '@core/api';

@Component({
  selector: 'app-trip',
  standalone: true,
  imports: [DatePipe, RouterOutlet, RouterLink, RouterLinkActive, SkeletonModule, DialogModule, TranslateModule, BasicLayoutComponent, MoneyPipe, ParticipantAvatarComponent],
  templateUrl: './trip.component.html',
  styleUrl: './trip.component.scss',
})
export class TripComponent {
  /** Route parameter, bound by the router. */
  readonly tripId = input.required<string>();

  protected readonly context = inject(TripContextService);
  private readonly router = inject(Router);
  private readonly notify = inject(NotificationUtilsService);

  protected readonly trip = this.context.trip;
  protected readonly dayToDate = dayToDate;
  protected readonly me = computed(() => {
    const id = this.context.me();
    return id ? this.context.participant(id) : undefined;
  });

  /** "Who are you?" dialog, opened to the owner on a trip where they are nobody yet. */
  protected showWhoAmI = false;

  protected readonly altTotal = computed(() => {
    const t = this.trip();
    if (!t?.altCurrency) return null;
    return totalIn(this.context.expenses(), t.altCurrency, t);
  });

  /** Budget shown in the header: the group's, or mine when the group has none. */
  protected readonly headerBudget = computed(() => {
    const report = this.context.budget();
    if (report?.group.total.budget) return {mine: false, ...budgetLevel(report.group.total)};
    if (report?.mine?.total.budget) return {mine: true, ...budgetLevel(report.mine.total)};
    return null;
  });

  protected readonly tabs = [
    {path: 'expenses', icon: 'pi pi-list', label: 'trip.tabs.expenses'},
    {path: 'balances', icon: 'pi pi-arrow-right-arrow-left', label: 'trip.tabs.balances'},
    {path: 'budget', icon: 'pi pi-wallet', label: 'trip.tabs.budget'},
    {path: 'stats', icon: 'pi pi-chart-pie', label: 'trip.tabs.stats'},
    {path: 'settings', icon: 'pi pi-cog', label: 'trip.tabs.settings'},
  ];

  constructor() {
    effect(() => {
      const id = this.tripId();
      this.context.load(id).subscribe({
        next: () => {
          const trip = this.trip();
          if (trip && this.context.isOwner() && !this.context.me() && trip.participants.length && !this.context.askedWhoAmI.has(trip.id)) {
            this.context.askedWhoAmI.add(trip.id);
            this.showWhoAmI = true;
          }
        },
        error: err => {
          this.notify.showToastErrorWithTranslate('trip.load-error', err);
          this.router.navigate(['/']);
        }
      });
    });
  }

  chooseMe(participantId: string | null) {
    this.showWhoAmI = false;
    if (participantId === this.context.me()) return;
    this.context.setMe(participantId).subscribe({
      error: err => this.notify.showToastErrorWithTranslate(err?.status === 409 ? 'trip.me.taken' : 'trip.load-error', err),
    });
  }

  /** A participant already linked to someone else's account cannot be chosen. */
  protected takenByOther(p: Participant): boolean {
    return !!p.userId && p.id !== this.context.me();
  }
}
