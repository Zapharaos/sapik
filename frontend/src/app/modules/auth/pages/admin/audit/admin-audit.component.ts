import {Component, inject, OnInit, signal} from '@angular/core';
import {FormsModule} from '@angular/forms';
import {DatePipe} from '@angular/common';
import {ButtonModule} from 'primeng/button';
import {InputTextModule} from 'primeng/inputtext';
import {SelectModule} from 'primeng/select';
import {TranslateModule, TranslateService} from '@ngx-translate/core';
import {AuditEvent, AuthService} from '@core/api';
import {NotificationUtilsService} from '@shared/services/notification-utils.service';

const PAGE = 50;

const EVENTS = [
  'login', 'sso-login', 'logout', 'two-factor-code', 'signup', 'sso-signup',
  'password-changed', 'password-link', 'password-reset', 'two-factor-enabled', 'two-factor-disabled', 'recovery-codes-renewed',
  'sso-linked', 'sso-unlinked', 'invite-created', 'invite-revoked', 'admin-granted', 'admin-removed',
  'account-disabled', 'account-enabled', 'signup-settings', 'sso-settings',
];

/** Audit trail: sign-ins, account security, administration. */
@Component({
  selector: 'app-admin-audit',
  standalone: true,
  imports: [FormsModule, DatePipe, ButtonModule, InputTextModule, SelectModule, TranslateModule],
  templateUrl: './admin-audit.component.html',
  styleUrls: ['../../auth.scss', '../admin.component.scss'],
})
export class AdminAuditComponent implements OnInit {
  private readonly auth = inject(AuthService);
  private readonly notify = inject(NotificationUtilsService);
  private readonly translate = inject(TranslateService);

  protected readonly options = EVENTS.map(value => ({value, label: this.translate.instant('admin.audit.event.' + value)}));
  protected event: string | null = null;
  protected search = '';
  protected readonly entries = signal<AuditEvent[]>([]);
  protected readonly hasMore = signal(false);
  protected readonly loading = signal(true);

  ngOnInit() {
    this.load();
  }

  /** Loads the first page, or the events older than one. */
  load(before?: number) {
    this.loading.set(true);
    this.auth.listAudit({before, event: this.event ?? '', search: this.search.trim()}).subscribe({
      next: list => {
        this.entries.set(before ? [...this.entries(), ...list] : list);
        this.hasMore.set(list.length === PAGE);
        this.loading.set(false);
      },
      error: err => {
        this.loading.set(false);
        this.notify.showToastErrorWithTranslate('auth.error', err);
      },
    });
  }
}
