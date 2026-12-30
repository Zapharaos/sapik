import {Component, inject, input, LOCALE_ID} from '@angular/core';
import {DatePipe} from '@angular/common';
import {RouterLink} from '@angular/router';
import {TranslateModule, TranslateService} from '@ngx-translate/core';
import {ActivityChange, ActivityEntry, PaymentMethod} from '@core/api';
import {paymentMethod} from '@core/config/payment-methods.config';
import {formatMoney} from '@shared/utils/money';

/** Icon of each kind of action. */
const ICONS: Record<string, string> = {
  'expense.created': 'pi pi-plus-circle',
  'expense.updated': 'pi pi-pencil',
  'expense.deleted': 'pi pi-trash',
  'attachment.added': 'pi pi-paperclip',
  'attachment.removed': 'pi pi-paperclip',
  'trip.created': 'pi pi-flag',
  'trip.updated': 'pi pi-cog',
  'trip.archived': 'pi pi-inbox',
  'trip.restored': 'pi pi-replay',
  'participant.added': 'pi pi-user-plus',
  'participant.updated': 'pi pi-user-edit',
  'participant.removed': 'pi pi-user-minus',
  'participant.linked': 'pi pi-link',
  'participant.unlinked': 'pi pi-link',
  'participant.joined': 'pi pi-sign-in',
  'link.created': 'pi pi-share-alt',
  'link.revoked': 'pi pi-ban',
  'category.added': 'pi pi-tag',
  'category.updated': 'pi pi-tag',
  'category.removed': 'pi pi-tag',
  'tag.added': 'pi pi-hashtag',
  'tag.updated': 'pi pi-hashtag',
  'tag.removed': 'pi pi-hashtag',
};

/** What a new or deleted expense shows of itself; an update shows every change. */
const SUMMARY_FIELDS = ['amount', 'paidBy', 'split'];

/**
 * Lines of a trip's history: who did what and when, with the values changed.
 * With `linkExpenses`, entries open their expense (unless it was deleted).
 */
@Component({
  selector: 'app-activity-list',
  standalone: true,
  imports: [DatePipe, RouterLink, TranslateModule],
  templateUrl: './activity-list.component.html',
  styleUrl: './activity-list.component.scss',
})
export class ActivityListComponent {
  readonly entries = input.required<ActivityEntry[]>();
  readonly tripId = input.required<string>();
  /** Ids of the expenses that still exist (the others are not linked). */
  readonly existing = input<Set<string>>(new Set());
  readonly linkExpenses = input(true);

  private readonly translate = inject(TranslateService);
  private readonly locale = inject(LOCALE_ID);
  private readonly datePipe = new DatePipe(this.locale);

  icon(e: ActivityEntry): string {
    return ICONS[e.action] ?? 'pi pi-history';
  }

  /** Kind of action (created, updated, removed...), for its color. */
  kind(e: ActivityEntry): string {
    return 'entry-' + e.action.split('.')[1];
  }

  link(e: ActivityEntry): string[] | null {
    return this.linkExpenses() && e.expenseId && this.existing().has(e.expenseId)
      ? ['/trips', this.tripId(), 'expenses', e.expenseId] : null;
  }

  changes(e: ActivityEntry): ActivityChange[] {
    if (e.action === 'expense.created' || e.action === 'expense.deleted') {
      return e.changes.filter(c => SUMMARY_FIELDS.includes(c.field));
    }
    return e.changes;
  }

  /** Whether a change is a plain value (creation, deletion) rather than before → after. */
  single(e: ActivityEntry, c: ActivityChange): boolean {
    return !c.from || !c.to || e.action === 'expense.created' || e.action === 'expense.deleted';
  }

  fieldLabel(c: ActivityChange): string {
    return this.translate.instant('history.field.' + c.field);
  }

  value(c: ActivityChange, v: string): string {
    if (!v) return this.translate.instant('history.none');
    switch (c.field) {
      case 'amount':
      case 'altAmount': {
        const m = /^(-?[\d.]+) ([A-Z]{3})$/.exec(v);
        return m ? formatMoney(Number(m[1]), m[2], this.locale) : v;
      }
      case 'date':
      case 'startDate':
      case 'endDate':
        return this.date(v);
      case 'paymentMethod': {
        const p = paymentMethod(v as PaymentMethod);
        return p ? this.translate.instant(p.label) : v;
      }
      case 'type':
        return this.translate.instant('expense.form.type-' + v);
      case 'importedFrom':
        return this.translate.instant('history.source.' + v);
      default:
        return v;
    }
  }

  /** A stored date, shown at the local time it was entered. */
  private date(v: string): string {
    if (v.length === 10) return this.datePipe.transform(v + 'T12:00:00', 'd MMM y') ?? v;
    const offset = /([+-]\d{2}):?(\d{2})$/.exec(v);
    const zone = v.endsWith('Z') ? '+0000' : offset ? offset[1] + offset[2] : undefined;
    return this.datePipe.transform(v, 'd MMM y, HH:mm', zone) ?? v;
  }
}
