import {Component, inject, input, OnInit, signal} from '@angular/core';
import {FormsModule} from '@angular/forms';
import {Router} from '@angular/router';
import {ButtonModule} from 'primeng/button';
import {InputTextModule} from 'primeng/inputtext';
import {PasswordModule} from 'primeng/password';
import {TranslateModule} from '@ngx-translate/core';
import {AuthConfig, AuthService, MeResponse} from '@core/api';
import {SessionService} from '@core/services/session.service';
import {BasicLayoutComponent} from '@shared/layouts/basic-layout/basic-layout.component';
import {ssoErrorKey, twoFactorErrorKey} from '../../utils/errors';
import {safeNext} from '../../utils/next';

@Component({
  selector: 'app-login',
  standalone: true,
  imports: [FormsModule, ButtonModule, InputTextModule, PasswordModule, TranslateModule, BasicLayoutComponent],
  template: `
    <app-basic-layout>
      <div class="auth-page">
        <div class="text-center mb-6">
          <img src="favicon.svg" alt="" width="64" height="64" class="mx-auto mb-3"/>
          <h2 class="text-2xl font-extrabold tracking-tight">{{ 'auth.login.title' | translate }}</h2>
          <p class="text-light mt-1">{{ 'auth.login.subtitle' | translate }}</p>
        </div>

        @if (challenge) {
        <form class="card p-5 flex flex-col gap-4" (ngSubmit)="submitCode()">
          <label class="flex flex-col gap-1.5">
            <span class="field-label">{{ 'auth.code.label' | translate }}</span>
            <input pInputText name="code" [(ngModel)]="code" autocomplete="one-time-code" autocapitalize="none" spellcheck="false" autofocus/>
            <span class="hint">{{ 'auth.code.hint' | translate }}</span>
          </label>
          @if (error) {
            <p class="error-text" role="alert"><i class="pi pi-exclamation-circle"></i> {{ error | translate }}</p>
          }
          <p-button type="submit" [label]="'auth.code.submit' | translate" icon="pi pi-check" styleClass="w-full"
                    [loading]="busy" [disabled]="!code.trim()"/>
          <p-button [label]="'messages.cancel' | translate" [text]="true" severity="secondary" styleClass="w-full" (onClick)="restart()"/>
        </form>
        } @else {
        <form class="card p-5 flex flex-col gap-4" (ngSubmit)="submit()">
          <label class="flex flex-col gap-1.5">
            <span class="field-label">{{ 'auth.email' | translate }}</span>
            <input pInputText type="email" name="email" [(ngModel)]="email" autocomplete="username" required autofocus/>
          </label>
          <label class="flex flex-col gap-1.5">
            <span class="field-label">{{ 'auth.password' | translate }}</span>
            <p-password name="password" [(ngModel)]="password" [feedback]="false" [toggleMask]="true"
                        autocomplete="current-password" styleClass="w-full" inputStyleClass="w-full"/>
          </label>
          @if (error) {
            <p class="error-text"><i class="pi pi-exclamation-circle"></i> {{ error | translate }}</p>
          }
          <p-button type="submit" [label]="'auth.login.submit' | translate" icon="pi pi-sign-in" styleClass="w-full"
                    [loading]="busy" [disabled]="!email.trim() || !password"/>
          @if (config()?.sso; as sso) {
            <div class="or">{{ 'auth.sso.or' | translate }}</div>
            <a class="sso-button" [href]="ssoUrl()">
              @if (sso.iconUrl) {
                <img [src]="sso.iconUrl" alt="" width="20" height="20"/>
              } @else {
                <i class="pi pi-id-card"></i>
              }
              {{ 'auth.sso.with' | translate:{name: sso.name} }}
            </a>
          }
        </form>
        }

        <p class="text-light text-sm text-center mt-5">{{ 'auth.login.forgot' | translate }}</p>
        <p class="text-light text-sm text-center mt-2">{{ 'auth.login.invite-only' | translate }}</p>
      </div>
    </app-basic-layout>
  `,
  styleUrl: '../auth.scss',
})
export class LoginComponent implements OnInit {
  /** Page to go back to once signed in (query parameter). */
  readonly next = input<string>();
  /** Why signing in with the identity provider failed (query parameter). */
  readonly ssoError = input<string>();

  private readonly auth = inject(AuthService);
  private readonly session = inject(SessionService);
  private readonly router = inject(Router);

  protected email = '';
  protected password = '';
  protected busy = false;
  protected error = '';
  protected readonly config = signal<AuthConfig | null>(null);
  /** Set once the password is accepted, when a two-factor code is needed. */
  protected challenge = '';
  protected code = '';

  ngOnInit() {
    this.auth.config().subscribe({next: config => this.config.set(config), error: () => {}});
    this.error = ssoErrorKey(this.ssoError());
    // From the page of a password link.
    this.challenge = history.state?.challenge ?? '';
  }

  protected ssoUrl(): string {
    return this.auth.ssoLoginUrl(safeNext(this.next()));
  }

  private signedIn(me: MeResponse) {
    this.busy = false;
    if (me.challenge) {
      this.challenge = me.challenge;
      this.code = '';
      return;
    }
    this.session.set(me);
    this.router.navigateByUrl(safeNext(this.next()));
  }

  protected restart(error = '') {
    this.challenge = '';
    this.password = '';
    this.error = error;
  }

  submitCode() {
    if (this.busy) return;
    this.busy = true;
    this.error = '';
    this.auth.loginCode(this.challenge, this.code).subscribe({
      next: me => this.signedIn(me),
      error: err => {
        this.busy = false;
        if (err?.status === 401) this.restart('auth.code.expired');
        else this.error = twoFactorErrorKey(err);
      },
    });
  }

  submit() {
    if (this.busy) return;
    this.busy = true;
    this.error = '';
    this.auth.login(this.email.trim(), this.password).subscribe({
      next: me => this.signedIn(me),
      error: err => {
        this.busy = false;
        this.error = err?.status === 401 ? 'auth.login.wrong' : err?.status === 403 ? 'auth.sso.error.disabled' : err?.status === 429 ? 'auth.too-many' : 'auth.error';
      },
    });
  }
}
