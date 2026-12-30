import {inject, Injectable} from '@angular/core';
import {HttpClient} from '@angular/common/http';
import {Observable} from 'rxjs';
import {BASE_PATH} from '../variables';
import {
  AdminSettings, AuditEvent, AuthConfig, Invite, JoinResponse, MeResponse, PasswordReset, SignupInput, SignupSettings, SSOSettings,
  TwoFactorSetup, User
} from '../model/models';

/** Accounts, invitations and participant links. The session lives in an HttpOnly cookie. */
@Injectable({
  providedIn: 'root'
})
export class AuthService {
  private readonly http = inject(HttpClient);
  private readonly basePath = inject(BASE_PATH);

  private url(path: string): string {
    return `${this.basePath}/api/v1${path}`;
  }

  me(): Observable<MeResponse> {
    return this.http.get<MeResponse>(this.url('/auth/me'));
  }

  login(email: string, password: string): Observable<MeResponse> {
    return this.http.post<MeResponse>(this.url('/auth/login'), {email, password});
  }

  /** Second step of a sign-in: a code of the authenticator app, or a recovery code. */
  loginCode(challenge: string, code: string): Observable<MeResponse> {
    return this.http.post<MeResponse>(this.url('/auth/login/2fa'), {challenge, code});
  }

  config(): Observable<AuthConfig> {
    return this.http.get<AuthConfig>(this.url('/auth/config'));
  }

  /** Address that signs in with the identity provider (to open, not to call). */
  ssoLoginUrl(next: string): string {
    return this.url(`/auth/sso/login?next=${encodeURIComponent(next)}`);
  }

  /** Returns the page of the identity provider to open to link the account (the code is for two-factor authentication). */
  linkSso(password: string, code: string): Observable<{url: string}> {
    return this.http.post<{url: string}>(this.url('/auth/sso/link'), {password, code});
  }

  unlinkSso(): Observable<void> {
    return this.http.delete<void>(this.url('/auth/sso/link'));
  }

  beginTwoFactor(password: string): Observable<TwoFactorSetup> {
    return this.http.post<TwoFactorSetup>(this.url('/auth/2fa/setup'), {password});
  }

  /** Turns two-factor authentication on; the recovery codes are only given now. */
  enableTwoFactor(code: string): Observable<{codes: string[]}> {
    return this.http.post<{codes: string[]}>(this.url('/auth/2fa/enable'), {code});
  }

  disableTwoFactor(code: string): Observable<void> {
    return this.http.post<void>(this.url('/auth/2fa/disable'), {code});
  }

  renewRecoveryCodes(code: string): Observable<{codes: string[]}> {
    return this.http.post<{codes: string[]}>(this.url('/auth/2fa/recovery-codes'), {code});
  }

  logout(): Observable<void> {
    return this.http.post<void>(this.url('/auth/logout'), null);
  }

  /** Checks an invitation (404 when unknown, expired or used). */
  checkInvite(token: string): Observable<Invite> {
    return this.http.get<Invite>(this.url(`/auth/invites/${encodeURIComponent(token)}`));
  }

  signup(input: SignupInput): Observable<MeResponse> {
    return this.http.post<MeResponse>(this.url('/auth/signup'), input);
  }

  /** Opens a participant link: this browser then acts as that participant. */
  join(token: string): Observable<JoinResponse> {
    return this.http.post<JoinResponse>(this.url('/auth/join'), {token});
  }

  updateMe(name: string): Observable<User> {
    return this.http.put<User>(this.url('/auth/me'), {name});
  }

  /** Changes the password, signing out the other sessions of the account. */
  changePassword(current: string, password: string): Observable<void> {
    return this.http.post<void>(this.url('/auth/password'), {current, password});
  }

  /** Tells whose account a password link is for. */
  checkReset(token: string): Observable<PasswordReset> {
    return this.http.get<PasswordReset>(this.url(`/auth/reset/${encodeURIComponent(token)}`));
  }

  /** Sets a new password with a link; signs the account out elsewhere and in here. */
  resetPassword(token: string, password: string): Observable<MeResponse> {
    return this.http.post<MeResponse>(this.url('/auth/reset'), {token, password});
  }

  /** Makes a link for an account to choose a new password (administrators only). */
  createReset(userId: string): Observable<PasswordReset> {
    return this.http.post<PasswordReset>(this.url(`/admin/users/${userId}/reset`), {});
  }

  listUsers(): Observable<User[]> {
    return this.http.get<User[]>(this.url('/admin/users'));
  }

  /** Makes an account an administrator or not, enables or disables it: send only what changes. */
  updateUser(id: string, access: {admin?: boolean, disabled?: boolean}): Observable<User> {
    return this.http.put<User>(this.url(`/admin/users/${id}`), access);
  }

  /** Turns off the two-factor authentication of someone who lost their device. */
  resetTwoFactor(id: string): Observable<void> {
    return this.http.delete<void>(this.url(`/admin/users/${id}/2fa`));
  }

  settings(): Observable<AdminSettings> {
    return this.http.get<AdminSettings>(this.url('/admin/settings'));
  }

  updateSignupSettings(settings: SignupSettings): Observable<AdminSettings> {
    return this.http.put<AdminSettings>(this.url('/admin/settings/signup'), settings);
  }

  /** An empty client secret keeps the stored one, unless the issuer changes. */
  updateSsoSettings(settings: SSOSettings, clientSecret: string): Observable<AdminSettings> {
    return this.http.put<AdminSettings>(this.url('/admin/settings/sso'), {...settings, clientSecret});
  }

  /** Audit trail, 50 events at a time. */
  listAudit(filter: {before?: number, event?: string, search?: string}): Observable<AuditEvent[]> {
    const params = Object.fromEntries(Object.entries(filter).filter(([, v]) => !!v)) as Record<string, string | number>;
    return this.http.get<AuditEvent[]>(this.url('/admin/audit'), {params});
  }

  listInvites(): Observable<Invite[]> {
    return this.http.get<Invite[]>(this.url('/admin/invites'));
  }

  createInvite(note: string): Observable<Invite> {
    return this.http.post<Invite>(this.url('/admin/invites'), {note});
  }

  deleteInvite(id: string): Observable<void> {
    return this.http.delete<void>(this.url(`/admin/invites/${id}`));
  }
}
