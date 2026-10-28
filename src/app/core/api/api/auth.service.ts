import {inject, Injectable} from '@angular/core';
import {HttpClient} from '@angular/common/http';
import {Observable} from 'rxjs';
import {BASE_PATH} from '../variables';
import {Invite, JoinResponse, MeResponse, PasswordReset, SignupInput, User} from '../model/models';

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
