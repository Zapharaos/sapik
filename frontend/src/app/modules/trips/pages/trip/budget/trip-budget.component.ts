import {Component} from '@angular/core';
import {BudgetCardComponent} from '../../../components/budget-card/budget-card.component';

/** The Budget tab: the group's budget and mine. */
@Component({
  selector: 'app-trip-budget',
  standalone: true,
  imports: [BudgetCardComponent],
  template: `<app-budget-card/>`,
})
export class TripBudgetComponent {
}
