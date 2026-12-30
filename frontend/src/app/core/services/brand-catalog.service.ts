import {computed, inject, Injectable, signal} from '@angular/core';
import {map, Observable, of, tap} from 'rxjs';
import {Brand, BrandService} from '@core/api';

interface Matcher {
  brand: Brand;
  /** Normalized spellings, matched as whole words. */
  words: string[];
  /** Spellings without spaces, matched anywhere ("7eleven" in "7-Eleven Shibuya"). */
  compact: string[];
  /** Short spellings (JR, CU, BP...) matched only when written in capitals, to avoid false positives. */
  upper: RegExp[];
}

/** Lower case, no accents, punctuation turned into spaces. */
export function normalizeBrandText(value: string): string {
  return value
    .normalize('NFKD')
    .replace(/[̀-ͯ]/g, '')
    .toLowerCase()
    .replace(/[^\p{L}\p{N}]+/gu, ' ')
    .trim();
}

/**
 * Keeps the list of brands (built-in and custom) and finds the brand an
 * expense title talks about.
 */
@Injectable({
  providedIn: 'root'
})
export class BrandCatalogService {
  private readonly api = inject(BrandService);

  readonly brands = signal<Brand[]>([]);
  private loaded = false;

  private readonly byKey = computed(() => new Map(this.brands().map(b => [b.key, b])));

  private readonly matchers = computed<Matcher[]>(() => this.brands().map(brand => {
    const spellings = [brand.name, brand.key.startsWith('c-') ? '' : brand.key.replace(/-/g, ' '), ...brand.aliases]
      .map(normalizeBrandText)
      .filter(Boolean);
    const short = (s: string) => /^[a-z0-9]{1,3}$/.test(s);
    return {
      brand,
      words: spellings.filter(s => !short(s)),
      compact: spellings.map(s => s.replace(/ /g, '')).filter(s => s.length >= 5),
      upper: spellings.filter(short).map(s => new RegExp(`(^|[^A-Za-z0-9])${s.toUpperCase()}($|[^A-Za-z0-9])`)),
    };
  }));

  /** Loads the brands once (pass force to reload after a change). */
  load(force = false): Observable<Brand[]> {
    if (this.loaded && !force) return of(this.brands());
    return this.api.listBrands().pipe(tap(list => {
      this.brands.set(list);
      this.loaded = true;
    }));
  }

  get(key: string | null | undefined): Brand | undefined {
    return key ? this.byKey().get(key) : undefined;
  }

  logoUrl(key: string): string {
    return this.api.logoUrl(key);
  }

  /**
   * The brand an expense title refers to, if any. When several match, the
   * longest spelling wins ("Uber Eats" over "Uber").
   */
  match(title: string): Brand | undefined {
    const normalized = normalizeBrandText(title);
    if (!normalized) return undefined;
    const padded = ` ${normalized} `;
    const compact = normalized.replace(/ /g, '');

    let best: Brand | undefined;
    let bestScore = 0;
    for (const m of this.matchers()) {
      let score = 0;
      for (const w of m.words) {
        if (w.length > score && padded.includes(` ${w} `)) score = w.length;
      }
      for (const c of m.compact) {
        if (c.length > score && compact.includes(c)) score = c.length;
      }
      for (const re of m.upper) {
        if (score < 2 && re.test(title)) score = 2;
      }
      if (score > bestScore) {
        best = m.brand;
        bestScore = score;
      }
    }
    return best;
  }

  create(name: string, aliases: string[], logo: File): Observable<Brand> {
    return this.api.createBrand(name, aliases, logo).pipe(
      tap(brand => this.brands.update(list => [...list, brand].sort((a, b) => a.name.localeCompare(b.name)))),
    );
  }

  delete(key: string): Observable<void> {
    return this.api.deleteBrand(key).pipe(
      tap(() => this.brands.update(list => list.filter(b => b.key !== key))),
      map(() => undefined),
    );
  }
}
