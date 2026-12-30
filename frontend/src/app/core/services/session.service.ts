import {computed, inject, Injectable, signal} from '@angular/core';
import {HttpErrorResponse, HttpInterceptorFn} from '@angular/common/http';
import {CanActivateFn, CanMatchFn, Router} from '@angular/router';
import {catchError, map, Observable, of, shareReplay, tap, throwError} from 'rxjs';
import {AuthService, MeResponse, User} from '@core/api';

/**
 * Who is using the app: a signed-in account, or a browser that only opened
 * participant links. The session itself is an HttpOnly cookie set by the API.
 */
@Injectable({
  providedIn: 'root'
})
export class SessionService {
  private readonly auth = inject(AuthService);

  private readonly state = signal<MeResponse | null>(null);
  private loading$: Observable<MeResponse> | null = null;

  /** The signed-in account (null when none). */
  readonly user = computed<User | null>(() => this.state()?.user ?? null);
  /** Whether the app can be used: signed in, or with participant links opened. */
  readonly active = computed(() => !!this.state()?.user || !!this.state()?.guest);

  /** Loads who is using the app, once (pass force to ask again). */
  load(force = false): Observable<MeResponse> {
    if (force || !this.loading$) {
      this.loading$ = this.auth.me().pipe(
        catchError(() => of({user: null, guest: false} as MeResponse)),
        tap(me => this.state.set(me)),
        shareReplay(1),
      );
    }
    return this.loading$;
  }

  /** Records the answer of a sign-in or sign-up. */
  set(me: MeResponse) {
    this.state.set(me);
    this.loading$ = of(me);
  }

  /** Forgets the session (after signing out, or when the API answers 401). */
  clear() {
    this.set({user: null, guest: false});
  }

  /** Signs out on the API, then here. */
  logout(): Observable<void> {
    return this.auth.logout().pipe(tap({next: () => this.clear(), error: () => this.clear()}));
  }
}

/** Matches when nobody uses the app yet: neither signed in, nor with participant links opened. */
export const visitorMatch: CanMatchFn = () => {
  const session = inject(SessionService);
  return session.load().pipe(map(() => !session.active()));
};

/** Lets in a signed-in account, or a browser with participant links opened. */
export const sessionGuard: CanActivateFn = (_route, state) => {
  const session = inject(SessionService);
  const router = inject(Router);
  return session.load().pipe(map(() => session.active() || router.createUrlTree(['/login'], {queryParams: {next: state.url}})));
};

/** Lets in signed-in accounts only. */
export const userGuard: CanActivateFn = (_route, state) => {
  const session = inject(SessionService);
  const router = inject(Router);
  return session.load().pipe(map(() => !!session.user() || router.createUrlTree(['/login'], {queryParams: {next: state.url}})));
};

/** Lets in administrators only. */
export const adminGuard: CanActivateFn = () => {
  const session = inject(SessionService);
  const router = inject(Router);
  return session.load().pipe(map(() => !!session.user()?.admin || router.createUrlTree(['/'])));
};

/** Back to the sign-in page when the session ended (expired, revoked link, password changed elsewhere). */
export const sessionInterceptor: HttpInterceptorFn = (req, next) => {
  const session = inject(SessionService);
  const router = inject(Router);
  return next(req).pipe(catchError((err: unknown) => {
    if (err instanceof HttpErrorResponse && err.status === 401 && !req.url.includes('/api/v1/auth/')) {
      session.clear();
      router.navigate(['/login'], {queryParams: {next: router.url}});
    }
    return throwError(() => err);
  }));
};
