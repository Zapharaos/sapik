import {Component, inject, input, OnInit, signal} from '@angular/core';
import {FormsModule} from '@angular/forms';
import {Router, RouterLink} from '@angular/router';
import {ButtonModule} from 'primeng/button';
import {InputTextModule} from 'primeng/inputtext';
import {PasswordModule} from 'primeng/password';
import {TranslateModule, TranslateService} from '@ngx-translate/core';
import {AuthConfig, AuthService} from '@core/api';
import {SessionService} from '@core/services/session.service';
import {BasicLayoutComponent} from '@shared/layouts/basic-layout/basic-layout.component';
import {NotificationUtilsService} from '@shared/services/notification-utils.service';
import {TwoFactorComponent} from '../../components/two-factor/two-factor.component';
import {ssoErrorKey, twoFactorErrorKey} from '../../utils/errors';

/** The signed-in account: profile, password, two-factor authentication, single sign-on. */
@Component({
  selector: 'app-account',
  standalone: true,
  imports: [FormsModule, RouterLink, ButtonModule, InputTextModule, PasswordModule, TranslateModule, BasicLayoutComponent, TwoFactorComponent],
  templateUrl: './account.component.html',
  styleUrl: '../auth.scss',
})
export class AccountComponent implements OnInit {
  /** Why linking the identity provider failed (query parameter). */
  readonly ssoError = input<string>();

  protected readonly session = inject(SessionService);
  private readonly auth = inject(AuthService);
  private readonly router = inject(Router);
  private readonly notify = inject(NotificationUtilsService);
  private readonly translate = inject(TranslateService);

  protected name = this.session.user()?.name ?? '';
  protected current = '';
  protected password = '';
  protected busy = false;

  /** The identity provider, when there is one. */
  protected readonly sso = signal<AuthConfig['sso']>(null);
  protected ssoPassword = '';
  protected ssoCode = '';
  protected readonly ssoErrorKey = ssoErrorKey;

  ngOnInit() {
    this.auth.config().subscribe({next: config => this.sso.set(config.sso), error: () => {}});
  }

  /** Leaves for the identity provider, which sends back here. */
  linkSso() {
    if (this.busy) return;
    this.busy = true;
    this.auth.linkSso(this.ssoPassword, this.ssoCode).subscribe({
      next: ({url}) => window.location.href = url,
      error: err => {
        this.busy = false;
        this.notify.showToastErrorWithTranslate(err?.status === 401 ? 'account.password.wrong' : twoFactorErrorKey(err));
      },
    });
  }

  unlinkSso() {
    this.notify.showYesNoConfirmationDialog(this.translate.instant('account.sso.unlink-confirm'), this.translate.instant('account.sso.unlink'), () => {
      this.auth.unlinkSso().subscribe({
        next: () => this.session.load(true).subscribe(),
        error: err => this.notify.showToastErrorWithTranslate('auth.error', err),
      });
    });
  }

  saveName() {
    const name = this.name.trim();
    if (!name) return;
    this.auth.updateMe(name).subscribe({
      next: user => {
        this.session.set({user, guest: false});
        this.notify.showToastSuccessWithTranslate('account.saved');
      },
      error: err => this.notify.showToastErrorWithTranslate('auth.error', err),
    });
  }

  changePassword() {
    if (this.busy || [...this.password].length < 8) return;
    this.busy = true;
    this.auth.changePassword(this.current, this.password).subscribe({
      next: () => {
        this.busy = false;
        this.current = '';
        this.password = '';
        this.notify.showToastSuccessWithTranslate('account.password.changed');
      },
      error: err => {
        this.busy = false;
        this.notify.showToastErrorWithTranslate(err?.status === 401 ? 'account.password.wrong' : err?.status === 429 ? 'auth.too-many' : 'auth.error');
      },
    });
  }

  logout() {
    this.session.logout().subscribe({complete: () => this.router.navigate(['/login'])});
  }
}
