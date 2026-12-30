import {Routes} from '@angular/router';
import {TripListComponent} from './pages/trip-list/trip-list.component';

export const routes: Routes = [
  {
    path: '',
    component: TripListComponent,
  },
  {
    path: 'trips/:tripId/expenses/new',
    loadComponent: () => import('./pages/expense-form/expense-form.component').then(m => m.ExpenseFormComponent),
  },
  {
    path: 'trips/:tripId/expenses/:expenseId/edit',
    loadComponent: () => import('./pages/expense-form/expense-form.component').then(m => m.ExpenseFormComponent),
  },
  {
    path: 'trips/:tripId/expenses/:expenseId',
    loadComponent: () => import('./pages/expense-detail/expense-detail.component').then(m => m.ExpenseDetailComponent),
  },
  {
    path: 'trips/:tripId',
    loadComponent: () => import('./pages/trip/trip.component').then(m => m.TripComponent),
    children: [
      {path: '', pathMatch: 'full', redirectTo: 'expenses'},
      {
        path: 'expenses',
        loadComponent: () => import('./pages/trip/expenses/trip-expenses.component').then(m => m.TripExpensesComponent),
      },
      {
        path: 'balances',
        loadComponent: () => import('./pages/trip/balances/trip-balances.component').then(m => m.TripBalancesComponent),
      },
      {
        path: 'budget',
        loadComponent: () => import('./pages/trip/budget/trip-budget.component').then(m => m.TripBudgetComponent),
      },
      {
        path: 'stats',
        loadComponent: () => import('./pages/trip/stats/trip-stats.component').then(m => m.TripStatsComponent),
      },
      {
        path: 'history',
        loadComponent: () => import('./pages/trip/history/trip-history.component').then(m => m.TripHistoryComponent),
      },
      {
        path: 'settings',
        loadComponent: () => import('./pages/trip/settings/trip-settings.component').then(m => m.TripSettingsComponent),
      },
    ],
  },
];
