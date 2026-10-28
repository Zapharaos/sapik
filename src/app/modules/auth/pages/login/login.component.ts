import {Component, inject, input} from '@angular/core';
import {FormsModule} from '@angular/forms';
import {Router} from '@angular/router';
import {ButtonModule} from 'primeng/button';
import {InputTextModule} from 'primeng/inputtext';
import {PasswordModule} from 'primeng/password';
import {TranslateModule} from '@ngx-translate/core';
import {AuthService} from '@core/api';
import {SessionService} from '@core/services/session.service';
import {BasicLayoutComponent} from '@shared/layouts/basic-layout/basic-layout.component';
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
        </form>

        <p class="text-light text-sm text-center mt-5">{{ 'auth.login.forgot' | translate }}</p>
        <p class="text-light text-sm text-center mt-2">{{ 'auth.login.invite-only' | translate }}</p>
      </div>
    </app-basic-layout>
  `,
  styleUrl: '../auth.scss',
})
export class LoginComponent {
  /** Page to go back to once signed in (query parameter). */
  readonly next = input<string>();

  private readonly auth = inject(AuthService);
  private readonly session = inject(SessionService);
  private readonly router = inject(Router);

  protected email = '';
  protected password = '';
  protected busy = false;
  protected error = '';

  submit() {
    if (this.busy) return;
    this.busy = true;
    this.error = '';
    this.auth.login(this.email.trim(), this.password).subscribe({
      next: me => {
        this.session.set(me);
        this.router.navigateByUrl(safeNext(this.next()));
      },
      error: err => {
        this.busy = false;
        this.error = err?.status === 401 ? 'auth.login.wrong' : err?.status === 429 ? 'auth.too-many' : 'auth.error';
      },
    });
  }
}
