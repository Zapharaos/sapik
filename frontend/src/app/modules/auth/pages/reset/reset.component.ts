import {Component, inject, input, OnInit} from '@angular/core';
import {FormsModule} from '@angular/forms';
import {Router, RouterLink} from '@angular/router';
import {ButtonModule} from 'primeng/button';
import {PasswordModule} from 'primeng/password';
import {SkeletonModule} from 'primeng/skeleton';
import {TranslateModule} from '@ngx-translate/core';
import {AuthService, PasswordReset} from '@core/api';
import {SessionService} from '@core/services/session.service';
import {BasicLayoutComponent} from '@shared/layouts/basic-layout/basic-layout.component';

/** Choosing a new password with a link made by an administrator (/reset/:token). */
@Component({
  selector: 'app-reset',
  standalone: true,
  imports: [FormsModule, RouterLink, ButtonModule, PasswordModule, SkeletonModule, TranslateModule, BasicLayoutComponent],
  template: `
    <app-basic-layout>
      <div class="auth-page">
        @if (state === 'loading') {
          <p-skeleton height="18rem" borderRadius="14px"/>
        } @else if (state === 'invalid') {
          <div class="card p-6 flex flex-col items-center text-center gap-3">
            <span class="text-6xl">🔑</span>
            <h2 class="text-xl font-bold">{{ 'auth.reset.invalid-title' | translate }}</h2>
            <p class="text-light">{{ 'auth.reset.invalid-text' | translate }}</p>
            <p-button [label]="'auth.login.submit' | translate" icon="pi pi-sign-in" routerLink="/login" [outlined]="true"/>
          </div>
        } @else {
          <div class="text-center mb-6">
            <img src="favicon.svg" alt="" width="64" height="64" class="mx-auto mb-3"/>
            <h2 class="text-2xl font-extrabold tracking-tight">{{ 'auth.reset.title' | translate }}</h2>
            <p class="text-light mt-1">{{ 'auth.reset.subtitle' | translate:{name: reset?.user?.name, email: reset?.user?.email} }}</p>
          </div>

          <form class="card p-5 flex flex-col gap-4" (ngSubmit)="submit()">
            <!-- Lets password managers save the new password for the right account. -->
            <input type="email" name="email" [value]="reset?.user?.email" autocomplete="username" hidden/>
            <label class="flex flex-col gap-1.5">
              <span class="field-label">{{ 'auth.reset.password' | translate }}</span>
              <p-password name="password" [(ngModel)]="password" [feedback]="false" [toggleMask]="true"
                          autocomplete="new-password" styleClass="w-full" inputStyleClass="w-full" [autofocus]="true"/>
              <span class="hint">{{ 'auth.password-hint' | translate }}</span>
            </label>
            <label class="flex flex-col gap-1.5">
              <span class="field-label">{{ 'auth.reset.confirm' | translate }}</span>
              <p-password name="confirm" [(ngModel)]="confirm" [feedback]="false" [toggleMask]="true"
                          autocomplete="new-password" styleClass="w-full" inputStyleClass="w-full"/>
            </label>
            @if (confirm && confirm !== password) {
              <p class="error-text"><i class="pi pi-exclamation-circle"></i> {{ 'auth.reset.mismatch' | translate }}</p>
            }
            @if (error) {
              <p class="error-text"><i class="pi pi-exclamation-circle"></i> {{ error | translate }}</p>
            }
            <p class="hint">{{ 'auth.reset.signout' | translate }}</p>
            <p-button type="submit" [label]="'auth.reset.submit' | translate" icon="pi pi-check" styleClass="w-full"
                      [loading]="busy" [disabled]="!valid()"/>
          </form>
        }
      </div>
    </app-basic-layout>
  `,
  styleUrl: '../auth.scss',
})
export class ResetComponent implements OnInit {
  /** Link token, from the route. */
  readonly token = input.required<string>();

  private readonly auth = inject(AuthService);
  private readonly session = inject(SessionService);
  private readonly router = inject(Router);

  protected state: 'loading' | 'invalid' | 'ready' = 'loading';
  protected reset: PasswordReset | null = null;
  protected password = '';
  protected confirm = '';
  protected busy = false;
  protected error = '';

  ngOnInit() {
    this.auth.checkReset(this.token()).subscribe({
      next: reset => {
        this.reset = reset;
        this.state = 'ready';
      },
      error: () => this.state = 'invalid',
    });
  }

  protected valid(): boolean {
    return [...this.password].length >= 8 && this.password === this.confirm;
  }

  submit() {
    if (this.busy || !this.valid()) return;
    this.busy = true;
    this.error = '';
    this.auth.resetPassword(this.token(), this.password).subscribe({
      next: me => {
        // Two-factor authentication: the sign-in page asks for the code.
        if (me.challenge) {
          this.router.navigateByUrl('/login', {state: {challenge: me.challenge}});
          return;
        }
        this.session.set(me);
        this.router.navigateByUrl('/');
      },
      error: err => {
        this.busy = false;
        this.error = err?.status === 429 ? 'auth.too-many' : err?.status === 400 ? 'auth.reset.refused' : 'auth.error';
      },
    });
  }
}
