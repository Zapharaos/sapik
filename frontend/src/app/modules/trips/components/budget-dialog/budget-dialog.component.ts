import {Component, inject, input, LOCALE_ID, OnInit, output} from '@angular/core';
import {FormsModule} from '@angular/forms';
import {DialogModule} from 'primeng/dialog';
import {ButtonModule} from 'primeng/button';
import {InputNumberModule} from 'primeng/inputnumber';
import {TranslateModule} from '@ngx-translate/core';
import {BudgetInput} from '@core/api';
import {currencyDecimals} from '@core/config/currencies.config';
import {NotificationUtilsService} from '@shared/services/notification-utils.service';
import {TripContextService} from '../../services/trip-context.service';

/** Sets a budget, the group's or my own: a total and amounts per category, empty for none. */
@Component({
  selector: 'app-budget-dialog',
  standalone: true,
  imports: [FormsModule, DialogModule, ButtonModule, InputNumberModule, TranslateModule],
  template: `
    @if (context.trip(); as trip) {
      <p-dialog [header]="('budget.' + scope() + '.title') | translate" [visible]="true" (visibleChange)="!$event && closed.emit()"
                [modal]="true" [draggable]="false" [dismissableMask]="true" [style]="{width: 'min(30rem, 96vw)'}" [breakpoints]="{'640px': '100vw'}">
        <form class="flex flex-col gap-4" (ngSubmit)="save()">
          <p class="text-light text-sm">{{ ('budget.' + scope() + '.help') | translate:{currency: trip.currency} }}</p>
          <label class="flex flex-col gap-1.5">
            <span class="section-title">{{ 'budget.total' | translate }}</span>
            <span class="text-light text-xs">{{ 'budget.total-hint' | translate }}</span>
            <p-inputnumber name="total" [(ngModel)]="total" mode="decimal" [min]="0" [maxFractionDigits]="decimals" [locale]="locale"
                           [suffix]="' ' + trip.currency" [placeholder]="'budget.none' | translate" inputStyleClass="w-full" styleClass="w-full"/>
          </label>
          <div class="flex flex-col gap-2">
            <span class="section-title">{{ 'budget.per-category' | translate }}</span>
            @for (c of trip.categories; track c.id) {
              <div class="flex items-center gap-3">
                <span class="flex-1 truncate">{{ c.icon }} {{ c.name }}</span>
                <p-inputnumber [name]="'c-' + c.id" [(ngModel)]="categories[c.id]" mode="decimal" [min]="0" [maxFractionDigits]="decimals"
                               [locale]="locale" [suffix]="' ' + trip.currency" [placeholder]="'—'" inputStyleClass="w-36 text-right"/>
              </div>
            }
          </div>
          <div class="flex justify-end gap-2">
            <p-button type="button" [label]="'messages.cancel' | translate" [text]="true" severity="secondary" (onClick)="closed.emit()"/>
            <p-button type="submit" [label]="'messages.save' | translate" icon="pi pi-check" [loading]="saving"/>
          </div>
        </form>
      </p-dialog>
    }
  `,
})
export class BudgetDialogComponent implements OnInit {
  readonly scope = input.required<'group' | 'mine'>();
  readonly closed = output<void>();

  protected readonly context = inject(TripContextService);
  private readonly notify = inject(NotificationUtilsService);
  protected readonly locale = inject(LOCALE_ID);

  protected total: number | null = null;
  protected categories: Record<string, number | null> = {};
  protected decimals = 2;
  protected saving = false;

  ngOnInit() {
    const report = this.context.budget();
    const scope = this.scope() === 'group' ? report?.group : report?.mine;
    this.decimals = currencyDecimals(this.context.trip()?.currency ?? 'EUR');
    // A total made of the category budgets is not one typed: it stays empty.
    this.total = scope && !scope.derived ? scope.total.budget || null : null;
    for (const line of scope?.categories ?? []) {
      if (line.categoryId) this.categories[line.categoryId] = line.budget;
    }
  }

  save() {
    const input: BudgetInput = {total: this.total || null, categories: {}};
    for (const [id, amount] of Object.entries(this.categories)) {
      if (amount && amount > 0) input.categories[id] = amount;
    }
    this.saving = true;
    this.context.setBudget(this.scope(), input).subscribe({
      next: () => this.closed.emit(),
      error: err => {
        this.saving = false;
        this.notify.showToastErrorWithTranslate('budget.error', err);
      },
    });
  }
}
