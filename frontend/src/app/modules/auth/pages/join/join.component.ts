import {Component, inject, input, OnInit} from '@angular/core';
import {Router, RouterLink} from '@angular/router';
import {ButtonModule} from 'primeng/button';
import {ProgressSpinnerModule} from 'primeng/progressspinner';
import {TranslateModule} from '@ngx-translate/core';
import {AuthService} from '@core/api';
import {SessionService} from '@core/services/session.service';
import {BasicLayoutComponent} from '@shared/layouts/basic-layout/basic-layout.component';

/** Opening a participant link (/join/:token): straight into the trip. */
@Component({
  selector: 'app-join',
  standalone: true,
  imports: [RouterLink, ButtonModule, ProgressSpinnerModule, TranslateModule, BasicLayoutComponent],
  template: `
    <app-basic-layout>
      <div class="auth-page">
        @if (account) {
          <div class="card p-6 flex flex-col items-center text-center gap-3">
            <span class="text-6xl">🔐</span>
            <h2 class="text-xl font-bold">{{ 'auth.join.account-title' | translate }}</h2>
            <p class="text-light">{{ 'auth.join.account-text' | translate }}</p>
            <p-button [label]="'auth.login.submit' | translate" icon="pi pi-sign-in" routerLink="/login" [queryParams]="{next: '/join/' + token()}"/>
          </div>
        } @else if (failed) {
          <div class="card p-6 flex flex-col items-center text-center gap-3">
            <span class="text-6xl">🔗</span>
            <h2 class="text-xl font-bold">{{ 'auth.join.invalid-title' | translate }}</h2>
            <p class="text-light">{{ 'auth.join.invalid-text' | translate }}</p>
            <p-button [label]="'shared.not-found.button' | translate" icon="pi pi-home" routerLink="/" [outlined]="true"/>
          </div>
        } @else {
          <div class="flex flex-col items-center gap-4 pt-16 text-light">
            <p-progressSpinner strokeWidth="4" [style]="{width: '3rem', height: '3rem'}"/>
            <span>{{ 'auth.join.opening' | translate }}</span>
          </div>
        }
      </div>
    </app-basic-layout>
  `,
  styleUrl: '../auth.scss',
})
export class JoinComponent implements OnInit {
  /** Link token, from the route. */
  readonly token = input.required<string>();

  private readonly auth = inject(AuthService);
  private readonly session = inject(SessionService);
  private readonly router = inject(Router);

  protected failed = false;
  /** The participant is an account now: the link alone no longer opens the trip. */
  protected account = false;

  ngOnInit() {
    this.auth.join(this.token()).subscribe({
      next: joined => {
        this.session.load(true).subscribe(() => this.router.navigate(['/trips', joined.tripId], {replaceUrl: true}));
      },
      error: err => {
        this.account = err?.status === 403;
        this.failed = true;
      },
    });
  }
}
