import {Routes} from '@angular/router';
import {adminGuard, sessionGuard, userGuard, visitorMatch} from '@core/services/session.service';

export const routes: Routes = [
  {
    path: 'login',
    loadComponent: () => import('./modules/auth/pages/login/login.component').then(m => m.LoginComponent),
  },
  {
    path: 'reset/:token',
    loadComponent: () => import('./modules/auth/pages/reset/reset.component').then(m => m.ResetComponent),
  },
  {
    path: 'invite/:token',
    loadComponent: () => import('./modules/auth/pages/signup/signup.component').then(m => m.SignupComponent),
  },
  {
    path: 'join/:token',
    loadComponent: () => import('./modules/auth/pages/join/join.component').then(m => m.JoinComponent),
  },
  {
    path: 'account',
    canActivate: [userGuard],
    loadComponent: () => import('./modules/auth/pages/account/account.component').then(m => m.AccountComponent),
  },
  {
    path: 'admin',
    canActivate: [adminGuard],
    loadComponent: () => import('./modules/auth/pages/admin/admin.component').then(m => m.AdminComponent),
  },
  {
    path: '',
    pathMatch: 'full',
    canMatch: [visitorMatch],
    loadComponent: () => import('./modules/landing/landing.component').then(m => m.LandingComponent),
  },
  {
    path: '',
    canActivate: [sessionGuard],
    loadChildren: () => import('./modules/trips/trips.routes').then(m => m.routes),
  },
  {
    path: '**',
    loadComponent: () => import('./modules/common/pages/not-found/not-found.component').then(m => m.NotFoundComponent)
  }
];
