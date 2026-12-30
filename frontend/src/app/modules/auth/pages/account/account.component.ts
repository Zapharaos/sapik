import {Component, inject, OnInit, signal} from '@angular/core';
import {FormsModule} from '@angular/forms';
import {DatePipe} from '@angular/common';
import {Router} from '@angular/router';
import {ButtonModule} from 'primeng/button';
import {TooltipModule} from 'primeng/tooltip';
import {InputTextModule} from 'primeng/inputtext';
import {PasswordModule} from 'primeng/password';
import {TranslateModule, TranslateService} from '@ngx-translate/core';
import {AuthService, Invite, User} from '@core/api';
import {SessionService} from '@core/services/session.service';
import {BasicLayoutComponent} from '@shared/layouts/basic-layout/basic-layout.component';
import {NotificationUtilsService} from '@shared/services/notification-utils.service';
import {appLink, shareLink} from '@shared/utils/share';

/** The signed-in account, and for administrators the invitations. */
@Component({
  selector: 'app-account',
  standalone: true,
  imports: [FormsModule, DatePipe, ButtonModule, InputTextModule, PasswordModule, TranslateModule, BasicLayoutComponent, TooltipModule],
  templateUrl: './account.component.html',
  styleUrls: ['../auth.scss', './account.component.scss'],
})
export class AccountComponent implements OnInit {
  protected readonly session = inject(SessionService);
  private readonly auth = inject(AuthService);
  private readonly router = inject(Router);
  private readonly notify = inject(NotificationUtilsService);
  private readonly translate = inject(TranslateService);

  protected name = this.session.user()?.name ?? '';
  protected current = '';
  protected password = '';
  protected busy = false;

  protected readonly invites = signal<Invite[]>([]);
  protected readonly users = signal<User[]>([]);
  protected inviteNote = '';
  /** Link of the invitation just created, shown once. */
  protected newInvite: {note: string, url: string} | null = null;
  /** Password link just created for an account, shown once. */
  protected newReset: {name: string, url: string, expiresAt: string} | null = null;

  ngOnInit() {
    if (this.session.user()?.admin) this.loadAdmin();
  }

  private loadAdmin() {
    this.auth.listInvites().subscribe({next: list => this.invites.set(list), error: () => {}});
    this.auth.listUsers().subscribe({next: list => this.users.set(list), error: () => {}});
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
