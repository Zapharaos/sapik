import {Component, inject, input, OnInit} from '@angular/core';
import {FormsModule} from '@angular/forms';
import {Router, RouterLink} from '@angular/router';
import {ButtonModule} from 'primeng/button';
import {InputTextModule} from 'primeng/inputtext';
import {PasswordModule} from 'primeng/password';
import {SkeletonModule} from 'primeng/skeleton';
import {TranslateModule} from '@ngx-translate/core';
import {AuthService, Invite} from '@core/api';
import {SessionService} from '@core/services/session.service';
import {BasicLayoutComponent} from '@shared/layouts/basic-layout/basic-layout.component';

/** Creating an account with an invitation link (/invite/:token). */
@Component({
  selector: 'app-signup',
  standalone: true,
  imports: [FormsModule, RouterLink, ButtonModule, InputTextModule, PasswordModule, SkeletonModule, TranslateModule, BasicLayoutComponent],
  template: `
    <app-basic-layout>
      <div class="auth-page">
        @if (state === 'loading') {
          <p-skeleton height="22rem" borderRadius="14px"/>
        } @else if (state === 'invalid' || state === 'closed') {
          <div class="card p-6 flex flex-col items-center text-center gap-3">
            <span class="text-6xl">🎟️</span>
            <h2 class="text-xl font-bold">{{ 'auth.signup.' + state + '-title' | translate }}</h2>
            <p class="text-light">{{ 'auth.signup.' + state + '-text' | translate }}</p>
            <p-button [label]="'auth.login.submit' | translate" icon="pi pi-sign-in" routerLink="/login" [outlined]="true"/>
          </div>
        } @else {
          <div class="text-center mb-6">
            <img src="favicon.svg" alt="" width="64" height="64" class="mx-auto mb-3"/>
            <h2 class="text-2xl font-extrabold tracking-tight">
              {{ (invite?.admin ? 'auth.signup.admin-title' : 'auth.signup.title') | translate }}
            </h2>
            <p class="text-light mt-1">{{ (invite?.admin ? 'auth.signup.admin-subtitle' : 'auth.signup.subtitle') | translate }}</p>
          </div>

          <form class="card p-5 flex flex-col gap-4" (ngSubmit)="submit()">
            <label class="flex flex-col gap-1.5">
              <span class="field-label">{{ 'auth.name' | translate }}</span>
              <input pInputText name="name" [(ngModel)]="name" autocomplete="name" required autofocus/>
            </label>
            <label class="flex flex-col gap-1.5">
              <span class="field-label">{{ 'auth.email' | translate }}</span>
              <input pInputText type="email" name="email" [(ngModel)]="email" autocomplete="username" required/>
            </label>
            <label class="flex flex-col gap-1.5">
              <span class="field-label">{{ 'auth.password' | translate }}</span>
              <p-password name="password" [(ngModel)]="password" [feedback]="false" [toggleMask]="true"
                          autocomplete="new-password" styleClass="w-full" inputStyleClass="w-full"/>
              <span class="hint">{{ 'auth.password-hint' | translate }}</span>
            </label>
            @if (error) {
              <p class="error-text"><i class="pi pi-exclamation-circle"></i> {{ error | translate }}</p>
            }
            <p-button type="submit" [label]="'auth.signup.submit' | translate" icon="pi pi-check" styleClass="w-full"
                      [loading]="busy" [disabled]="!valid()"/>
          </form>
        }
      </div>
    </app-basic-layout>
  `,
  styleUrl: '../auth.scss',
})
export class SignupComponent implements OnInit {
  /** Invitation token, from the route. */
  readonly token = input.required<string>();

  private readonly auth = inject(AuthService);
  private readonly session = inject(SessionService);
  private readonly router = inject(Router);

  protected state: 'loading' | 'invalid' | 'closed' | 'ready' = 'loading';
  protected invite: Invite | null = null;
  protected name = '';
  protected email = '';
  protected password = '';
  protected busy = false;
  protected error = '';

  ngOnInit() {
    this.auth.checkInvite(this.token()).subscribe({
      next: invite => {
        this.invite = invite;
        this.name = invite.note;
        this.state = 'ready';
      },
      error: err => this.state = err?.status === 403 ? 'closed' : 'invalid',
    });
  }

  protected valid(): boolean {
    return !!this.name.trim() && this.email.includes('@') && [...this.password].length >= 8;
  }

  submit() {
    if (this.busy || !this.valid()) return;
    this.busy = true;
    this.error = '';
    this.auth.signup({token: this.token(), name: this.name.trim(), email: this.email.trim(), password: this.password}).subscribe({
      next: me => {
        this.session.set(me);
        this.router.navigateByUrl('/');
      },
      error: err => {
        this.busy = false;
        this.error = err?.status === 409 ? 'auth.signup.email-taken' : err?.status === 429 ? 'auth.too-many' : err?.status === 400 || err?.status === 403 ? 'auth.signup.refused' : 'auth.error';
      },
    });
  }
}
