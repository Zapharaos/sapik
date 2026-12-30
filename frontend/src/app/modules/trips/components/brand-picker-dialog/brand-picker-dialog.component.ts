import {Component, computed, effect, inject, model, output, signal} from '@angular/core';
import {FormsModule} from '@angular/forms';
import {DialogModule} from 'primeng/dialog';
import {ButtonModule} from 'primeng/button';
import {InputTextModule} from 'primeng/inputtext';
import {IconFieldModule} from 'primeng/iconfield';
import {InputIconModule} from 'primeng/inputicon';
import {TranslateModule, TranslateService} from '@ngx-translate/core';
import {Brand} from '@core/api';
import {BrandCatalogService, normalizeBrandText} from '@core/services/brand-catalog.service';
import {SessionService} from '@core/services/session.service';
import {BrandLogoComponent} from '@shared/components/brand-logo/brand-logo.component';
import {NotificationUtilsService} from '@shared/services/notification-utils.service';

/**
 * Lets the user pick a brand for an expense, or add their own with a logo.
 */
@Component({
  selector: 'app-brand-picker-dialog',
  standalone: true,
  imports: [FormsModule, DialogModule, ButtonModule, InputTextModule, IconFieldModule, InputIconModule, TranslateModule, BrandLogoComponent],
  templateUrl: './brand-picker-dialog.component.html',
  styleUrl: './brand-picker-dialog.component.scss',
})
export class BrandPickerDialogComponent {
  readonly visible = model(false);
  /** Name proposed for a new brand (the expense title). */
  readonly suggestedName = model('');
  readonly picked = output<Brand>();

  protected readonly catalog = inject(BrandCatalogService);
  private readonly notify = inject(NotificationUtilsService);
  private readonly translate = inject(TranslateService);
  protected readonly session = inject(SessionService);

  protected readonly search = signal('');
  protected creating = false;
  protected saving = false;
  protected newName = '';
  protected newAliases = '';
  protected newLogo: File | null = null;
  protected newLogoUrl: string | null = null;

  protected readonly filtered = computed(() => {
    const q = normalizeBrandText(this.search());
    const list = this.catalog.brands();
    if (!q) return list;
    return list.filter(b => [b.name, ...b.aliases].some(s => normalizeBrandText(s).includes(q)));
  });

  constructor() {
    effect(() => {
      if (!this.visible()) return;
      this.search.set('');
      this.creating = false;
      this.catalog.load().subscribe({error: err => this.notify.showToastErrorWithTranslate('brand.load-error', err)});
    });
  }

  /** Custom brands are shared: who added one, or an administrator, removes it. */
  protected canRemove(brand: Brand): boolean {
    const user = this.session.user();
    return brand.custom && !!user && (user.admin || brand.createdBy === user.id);
  }

  pick(brand: Brand) {
    this.picked.emit(brand);
    this.visible.set(false);
  }

  startCreate() {
    this.creating = true;
    this.newName = this.search() || this.suggestedName();
    this.newAliases = '';
    this.clearLogo();
  }

  onLogo(event: Event) {
    const input = event.target as HTMLInputElement;
    const file = input.files?.[0] ?? null;
    this.clearLogo();
    if (file) {
      this.newLogo = file;
      this.newLogoUrl = URL.createObjectURL(file);
    }
    input.value = '';
  }

  private clearLogo() {
    if (this.newLogoUrl) URL.revokeObjectURL(this.newLogoUrl);
    this.newLogo = null;
    this.newLogoUrl = null;
  }

  create() {
    if (!this.newName.trim() || !this.newLogo || this.saving) return;
    this.saving = true;
    const aliases = this.newAliases.split(',').map(a => a.trim()).filter(Boolean);
    this.catalog.create(this.newName.trim(), aliases, this.newLogo).subscribe({
      next: brand => {
        this.saving = false;
        this.clearLogo();
        this.notify.showToastSuccessWithTranslate('brand.created');
        this.pick(brand);
      },
      error: err => {
        this.saving = false;
        this.notify.showToastErrorWithTranslate('brand.create-error', err);
      },
    });
  }

  remove(brand: Brand, event: Event) {
    event.stopPropagation();
    this.notify.showDeleteConfirmation(() => {
      this.catalog.delete(brand.key).subscribe({
        error: err => this.notify.showToastErrorWithTranslate('brand.delete-error', err),
      });
    }, undefined, this.translate.instant('brand.delete-confirm', {name: brand.name}));
  }
}
