import {Component, inject} from '@angular/core';
import {FormsModule} from '@angular/forms';
import {Observable} from 'rxjs';
import {ButtonModule} from 'primeng/button';
import {InputTextModule} from 'primeng/inputtext';
import {PasswordModule} from 'primeng/password';
import {TranslateModule} from '@ngx-translate/core';
import {AuthService, TwoFactorSetup} from '@core/api';
import {SessionService} from '@core/services/session.service';
import {NotificationUtilsService} from '@shared/services/notification-utils.service';
import {copyText} from '@shared/utils/share';
import {twoFactorErrorKey} from '../../utils/errors';

/** Two-factor authentication of the signed-in account: setup, recovery codes, turning it off. */
@Component({
  selector: 'app-two-factor',
  standalone: true,
  imports: [FormsModule, ButtonModule, InputTextModule, PasswordModule, TranslateModule],
  templateUrl: './two-factor.component.html',
  styleUrl: '../../pages/auth.scss',
})
export class TwoFactorComponent {
  protected readonly session = inject(SessionService);
  private readonly auth = inject(AuthService);
  private readonly notify = inject(NotificationUtilsService);

  protected password = '';
  protected code = '';
  protected busy = false;
  protected setup: TwoFactorSetup | null = null;
  /** Recovery codes just made, shown once. */
  protected codes: string[] = [];

  begin() {
    this.run(this.auth.beginTwoFactor(this.password), setup => this.setup = setup);
  }

  enable() {
    this.run(this.auth.enableTwoFactor(this.code), res => this.showCodes(res.codes));
  }

  renew() {
    this.run(this.auth.renewRecoveryCodes(this.code), res => this.showCodes(res.codes));
  }

  disable() {
    this.run(this.auth.disableTwoFactor(this.code), () => {
      this.codes = [];
      this.session.load(true).subscribe();
      this.notify.showToastSuccessWithTranslate('account.two-factor.disabled');
    });
  }

  async copyCodes() {
    const result = await copyText(this.codes.join('\n'));
    if (result === 'copied') this.notify.showToastSuccessWithTranslate('account.two-factor.copied');
    else this.notify.showToastWarningWithTranslate('account.two-factor.copy-failed');
  }

  private showCodes(codes: string[]) {
    this.setup = null;
    this.codes = codes;
    this.session.load(true).subscribe();
  }

  private run<T>(call: Observable<T>, done: (value: T) => void) {
    if (this.busy) return;
    this.busy = true;
    call.subscribe({
      next: value => {
        this.busy = false;
        this.password = '';
        this.code = '';
        done(value);
      },
      error: err => {
        this.busy = false;
        this.notify.showToastErrorWithTranslate(err?.status === 401 ? 'account.password.wrong' : twoFactorErrorKey(err));
      },
    });
  }
}
