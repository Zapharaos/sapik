import {Component, computed, inject, input, signal} from '@angular/core';
import {BrandCatalogService} from '@core/services/brand-catalog.service';

/**
 * Logo of a brand on a white rounded tile. Falls back to the projected
 * content (an emoji, an icon...) when the brand has no logo.
 */
@Component({
  selector: 'app-brand-logo',
  standalone: true,
  template: `
    @if (url() && failedFor() !== brandKey()) {
      <span class="tile" [style.width.px]="size()" [style.height.px]="size()" [attr.title]="name()">
        <img [src]="url()" [alt]="name()" (error)="failedFor.set(brandKey() ?? null)" loading="lazy"/>
      </span>
    } @else {
      <ng-content></ng-content>
    }
  `,
  styles: `
    :host { display: inline-flex; }
    .tile {
      display: inline-flex;
      align-items: center;
      justify-content: center;
      flex-shrink: 0;
      border-radius: 22%;
      background: #fff;
      overflow: hidden;
      padding: 12%;
    }
    img {
      width: 100%;
      height: 100%;
      object-fit: contain;
    }
  `
})
export class BrandLogoComponent {
  readonly brandKey = input<string | null | undefined>(null);
  readonly size = input(40);

  private readonly catalog = inject(BrandCatalogService);
  /** Brand whose logo failed to load (no icon exists): the fallback is shown instead. */
  protected readonly failedFor = signal<string | null>(null);

  protected readonly url = computed(() => {
    const key = this.brandKey();
    return key ? this.catalog.logoUrl(key) : null;
  });

  protected readonly name = computed(() => this.catalog.get(this.brandKey())?.name ?? '');
}
