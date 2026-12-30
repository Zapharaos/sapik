import {Component, computed, effect, inject, input, model, output, signal} from '@angular/core';
import {FormsModule} from '@angular/forms';
import {DialogModule} from 'primeng/dialog';
import {ButtonModule} from 'primeng/button';
import {SelectModule} from 'primeng/select';
import {TranslateModule} from '@ngx-translate/core';
import {ImportLabelsResult, Trip, TripService} from '@core/api';
import {NotificationUtilsService} from '@shared/services/notification-utils.service';

/**
 * Copies categories and tags of another trip of the user into the current
 * one: the trip is picked, then what to bring. Names the trip already has are
 * shown but cannot be picked.
 */
@Component({
  selector: 'app-labels-import-dialog',
  standalone: true,
  imports: [FormsModule, DialogModule, ButtonModule, SelectModule, TranslateModule],
  templateUrl: './labels-import-dialog.component.html',
  styleUrl: './labels-import-dialog.component.scss',
})
export class LabelsImportDialogComponent {
  readonly visible = model(false);
  /** Trip receiving the categories and tags. */
  readonly trip = input.required<Trip>();
  readonly imported = output<ImportLabelsResult>();

  private readonly tripService = inject(TripService);
  private readonly notify = inject(NotificationUtilsService);

  /** Other trips having categories or tags. */
  protected readonly sources = signal<Trip[]>([]);
  protected readonly loading = signal(false);
  protected readonly sourceId = signal<string | null>(null);
  protected readonly source = computed(() => this.sources().find(t => t.id === this.sourceId()) ?? null);
  protected readonly categoryIds = signal(new Set<string>());
  protected readonly tagIds = signal(new Set<string>());
  protected importing = false;

  /** Names (lower case) the trip already has. */
  private readonly existingCategories = computed(() => new Set(this.trip().categories.map(c => c.name.toLowerCase())));
  private readonly existingTags = computed(() => new Set(this.trip().tags.map(t => t.name.toLowerCase())));

  protected readonly count = computed(() => this.categoryIds().size + this.tagIds().size);

  constructor() {
    // Start afresh each time the dialog opens.
    effect(() => {
      if (!this.visible()) return;
      this.sourceId.set(null);
      this.clearSelection();
      this.importing = false;
      this.loading.set(true);
      this.tripService.listTrips().subscribe({
        next: trips => {
          const current = this.trip().id;
          this.sources.set(trips.filter(t => t.id !== current && (t.categories.length || t.tags?.length)));
          this.loading.set(false);
        },
        error: err => {
          this.loading.set(false);
          this.notify.showToastErrorWithTranslate('labels-import.error', err);
        },
      });
    });
  }

  pickSource(id: string | null) {
    this.sourceId.set(id);
    this.clearSelection();
  }

  hasCategory(name: string): boolean {
    return this.existingCategories().has(name.toLowerCase());
  }

  hasTag(name: string): boolean {
    return this.existingTags().has(name.toLowerCase());
  }

  toggleCategory(id: string) {
    this.categoryIds.update(set => toggled(set, id));
  }

  toggleTag(id: string) {
    this.tagIds.update(set => toggled(set, id));
  }

  /** Picks every category (or tag) the trip does not have yet, or none when they all are. */
  toggleAll(kind: 'categories' | 'tags') {
    const source = this.source();
    if (!source) return;
    if (kind === 'categories') {
      const ids = source.categories.filter(c => !this.hasCategory(c.name)).map(c => c.id);
      const all = ids.every(id => this.categoryIds().has(id));
      this.categoryIds.set(new Set(all ? [] : ids));
    } else {
      const ids = (source.tags ?? []).filter(t => !this.hasTag(t.name)).map(t => t.id);
      const all = ids.every(id => this.tagIds().has(id));
      this.tagIds.set(new Set(all ? [] : ids));
    }
  }

  submit() {
    const source = this.source();
    if (!source || !this.count() || this.importing) return;
    this.importing = true;
    this.tripService.importLabels(this.trip().id, {
      sourceTripId: source.id,
      categoryIds: [...this.categoryIds()],
      tagIds: [...this.tagIds()],
    }).subscribe({
      next: result => {
        this.importing = false;
        this.imported.emit(result);
        this.visible.set(false);
      },
      error: err => {
        this.importing = false;
        this.notify.showToastErrorWithTranslate('labels-import.error', err);
      },
    });
  }

  private clearSelection() {
    this.categoryIds.set(new Set());
    this.tagIds.set(new Set());
  }
}

function toggled(set: Set<string>, id: string): Set<string> {
  const next = new Set(set);
  if (next.has(id)) next.delete(id); else next.add(id);
  return next;
}
