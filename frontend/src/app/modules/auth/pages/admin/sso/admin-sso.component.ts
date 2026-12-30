import {Component, inject, OnInit, signal} from '@angular/core';
import {FormsModule} from '@angular/forms';
import {ButtonModule} from 'primeng/button';
import {CheckboxModule} from 'primeng/checkbox';
import {InputTextModule} from 'primeng/inputtext';
import {TranslateModule} from '@ngx-translate/core';
import {AdminSettings, AuthService, SSOSettings} from '@core/api';
import {NotificationUtilsService} from '@shared/services/notification-utils.service';
import {copyText} from '@shared/utils/share';

const LISTS = ['scopes', 'allowedGroups', 'adminGroups'] as const;

/** The OpenID Connect provider people can sign in with. */
@Component({
  selector: 'app-admin-sso',
  standalone: true,
  imports: [FormsModule, ButtonModule, CheckboxModule, InputTextModule, TranslateModule],
  templateUrl: './admin-sso.component.html',
  styleUrl: '../../auth.scss',
})
export class AdminSsoComponent implements OnInit {
  private readonly auth = inject(AuthService);
  private readonly notify = inject(NotificationUtilsService);

  protected readonly settings = signal<AdminSettings | null>(null);
  protected form!: SSOSettings;
  /** The lists as typed, separated by commas. */
  protected lists: Record<typeof LISTS[number], string> = {scopes: '', allowedGroups: '', adminGroups: ''};
  protected clientSecret = '';
  protected busy = false;

  protected readonly fields = [
    {key: 'name', placeholder: 'Authelia'},
    {key: 'issuer', placeholder: 'https://auth.example.com'},
    {key: 'clientId', placeholder: 'sapik'},
  ] as const;
  protected readonly groupFields = [
    {key: 'allowedGroups', placeholder: 'friends, family'},
    {key: 'adminGroups', placeholder: 'admins'},
    {key: 'scopes', placeholder: 'groups'},
  ] as const;

  ngOnInit() {
    this.auth.settings().subscribe({next: s => this.show(s), error: err => this.notify.showToastErrorWithTranslate('auth.error', err)});
  }

  private show(settings: AdminSettings) {
    this.form = {...settings.sso};
    for (const key of LISTS) this.lists[key] = settings.sso[key].join(', ');
    this.clientSecret = '';
    this.settings.set(settings);
  }

  save() {
    if (this.busy) return;
    this.busy = true;
    const settings = {...this.form};
    for (const key of LISTS) settings[key] = this.lists[key].split(',');
    this.auth.updateSsoSettings(settings, this.clientSecret).subscribe({
      next: saved => {
        this.busy = false;
        this.show(saved);
        this.notify.showToastSuccessWithTranslate('account.saved');
      },
      error: err => {
        this.busy = false;
        this.notify.showToastErrorWithTranslate('admin.sso.refused', err, 10000);
      },
    });
  }

  async copyRedirect(url: string) {
    if (await copyText(url) === 'copied') this.notify.showToastSuccessWithTranslate('share.copied');
    else this.notify.showToastWarningWithTranslate('share.copy-failed');
  }
}
