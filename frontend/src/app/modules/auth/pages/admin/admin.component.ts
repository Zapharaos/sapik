import {Component, inject, OnInit, signal, viewChild} from '@angular/core';
import {FormsModule} from '@angular/forms';
import {DatePipe} from '@angular/common';
import {Observable} from 'rxjs';
import {MenuItem} from 'primeng/api';
import {ButtonModule} from 'primeng/button';
import {CheckboxModule} from 'primeng/checkbox';
import {InputTextModule} from 'primeng/inputtext';
import {Menu, MenuModule} from 'primeng/menu';
import {SelectButtonModule} from 'primeng/selectbutton';
import {TranslateModule, TranslateService} from '@ngx-translate/core';
import {AdminSettings, AuthService, Invite, SignupSettings, User} from '@core/api';
import {SessionService} from '@core/services/session.service';
import {BasicLayoutComponent} from '@shared/layouts/basic-layout/basic-layout.component';
import {NotificationUtilsService} from '@shared/services/notification-utils.service';
import {appLink, shareLink} from '@shared/utils/share';
import {AdminAuditComponent} from './audit/admin-audit.component';
import {AdminSsoComponent} from './sso/admin-sso.component';

/** Administration: sign-ups, invitations and accounts, single sign-on, audit trail. */
@Component({
  selector: 'app-admin',
  standalone: true,
  imports: [FormsModule, DatePipe, ButtonModule, CheckboxModule, InputTextModule, MenuModule, SelectButtonModule, TranslateModule,
    BasicLayoutComponent, AdminAuditComponent, AdminSsoComponent],
  templateUrl: './admin.component.html',
  styleUrls: ['../auth.scss', './admin.component.scss'],
})
export class AdminComponent implements OnInit {
  protected readonly session = inject(SessionService);
  private readonly auth = inject(AuthService);
  private readonly notify = inject(NotificationUtilsService);
  private readonly translate = inject(TranslateService);
  private readonly menu = viewChild<Menu>('menu');

  protected readonly tabs = ['accounts', 'sso', 'audit'];
  protected tab = 'accounts';
  protected readonly settings = signal<AdminSettings | null>(null);
  protected actions: MenuItem[] = [];

  protected readonly invites = signal<Invite[]>([]);
  protected readonly users = signal<User[]>([]);
  protected inviteNote = '';
  /** Link of the invitation just created, shown once. */
  protected newInvite: {note: string, url: string} | null = null;
  /** Password link just created for an account, shown once. */
  protected newReset: {name: string, url: string, expiresAt: string} | null = null;

  ngOnInit() {
    this.auth.settings().subscribe({next: s => this.settings.set(s), error: err => this.notify.showToastErrorWithTranslate('auth.error', err)});
    this.loadAdmin();
  }

  private loadAdmin() {
    this.auth.listInvites().subscribe({next: list => this.invites.set(list), error: () => {}});
    this.auth.listUsers().subscribe({next: list => this.users.set(list), error: () => {}});
  }

  saveSignup(change: Partial<SignupSettings>) {
    const current = this.settings();
    if (!current) return;
    this.auth.updateSignupSettings({signup: current.signup, ssoSignup: current.ssoSignup, ...change}).subscribe({
      next: settings => {
        this.settings.set(settings);
        this.notify.showToastSuccessWithTranslate('account.saved');
      },
      error: err => {
        this.settings.set({...current}); // puts the box back
        this.notify.showToastErrorWithTranslate('auth.error', err);
      },
    });
  }

  /** "Administrator · 2FA · SSO" */
  protected badges(u: User): string {
    return [u.admin && 'admin', u.disabled && 'disabled', u.twoFactor && 'two-factor', u.sso && 'sso', !u.hasPassword && 'no-password']
      .filter(b => !!b).map(b => this.translate.instant('admin.users.badge.' + b)).join(' · ');
  }

  openMenu(event: Event, u: User) {
    const label = (key: string) => this.translate.instant('admin.users.' + key);
    this.actions = [
      {label: label('password-link'), icon: 'pi pi-key', command: () => this.createReset(u)},
      {
        label: label('reset-two-factor'), icon: 'pi pi-mobile', visible: u.twoFactor,
        command: () => this.confirm('reset-two-factor', u, () => this.auth.resetTwoFactor(u.id)),
      },
      {
        label: label(u.admin ? 'remove-admin' : 'make-admin'), icon: 'pi pi-shield',
        command: () => this.confirm(u.admin ? 'remove-admin' : 'make-admin', u, () => this.auth.updateUser(u.id, {admin: !u.admin, disabled: u.disabled})),
      },
      {
        label: label(u.disabled ? 'enable' : 'disable'), icon: u.disabled ? 'pi pi-check' : 'pi pi-ban', styleClass: u.disabled ? '' : 'menu-danger',
        command: () => this.confirm(u.disabled ? 'enable' : 'disable', u, () => this.auth.updateUser(u.id, {admin: u.admin, disabled: !u.disabled})),
      },
    ];
    this.menu()?.toggle(event);
  }

  private confirm(action: string, u: User, call: () => Observable<unknown>) {
    const text = this.translate.instant(`admin.users.${action}-confirm`, {name: u.name});
    this.notify.showYesNoConfirmationDialog(text, this.translate.instant('admin.users.' + action), () => {
      call().subscribe({
        next: () => {
          this.loadAdmin();
          this.notify.showToastSuccessWithTranslate('account.saved');
        },
        error: err => this.notify.showToastErrorWithTranslate('auth.error', err),
      });
    });
  }

  createInvite() {
    const note = this.inviteNote.trim();
    this.auth.createInvite(note).subscribe({
      next: invite => {
        this.inviteNote = '';
        this.newInvite = {note, url: appLink(`/invite/${invite.token}`)};
        this.loadAdmin();
      },
      error: err => this.notify.showToastErrorWithTranslate('auth.error', err),
    });
  }

  async shareInvite() {
    if (!this.newInvite) return;
    const result = await shareLink(this.newInvite.url, 'Sapik', this.translate.instant('account.invites.share-text'));
    if (result === 'copied') this.notify.showToastSuccessWithTranslate('share.copied');
    if (result === 'failed') this.notify.showToastWarningWithTranslate('share.copy-failed');
  }

  /** Makes a link for someone who forgot their password (Sapik sends no email: share it). */
  createReset(u: User) {
    this.notify.showYesNoConfirmationDialog(this.translate.instant('account.reset.confirm', {name: u.name}), this.translate.instant('account.reset.create', {name: u.name}), () => {
      this.auth.createReset(u.id).subscribe({
        next: reset => this.newReset = {name: u.name, url: appLink(`/reset/${reset.token}`), expiresAt: reset.expiresAt},
        error: err => this.notify.showToastErrorWithTranslate('auth.error', err),
      });
    });
  }

  async shareReset() {
    if (!this.newReset) return;
    const result = await shareLink(this.newReset.url, 'Sapik', this.translate.instant('account.reset.share-text'));
    if (result === 'copied') this.notify.showToastSuccessWithTranslate('share.copied');
    if (result === 'failed') this.notify.showToastWarningWithTranslate('share.copy-failed');
  }

  revokeInvite(invite: Invite) {
    this.notify.showDeleteConfirmation(() => {
      this.auth.deleteInvite(invite.id).subscribe({
        next: () => this.loadAdmin(),
        error: err => this.notify.showToastErrorWithTranslate('auth.error', err),
      });
    }, undefined, this.translate.instant('account.invites.revoke-confirm'));
  }

  protected expired(invite: Invite): boolean {
    return !invite.usedAt && new Date(invite.expiresAt).getTime() < Date.now();
  }
}
