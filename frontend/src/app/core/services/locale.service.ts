import {Injectable} from '@angular/core';
import {registerLocaleData} from '@angular/common';
import localeFr from '@angular/common/locales/fr';
import {DEFAULT_LOCALE_CONFIG, detectBrowserLocale, getLocaleConfig, LocaleConfig, VALID_LOCALES} from '@core/config/locale.config';

// Default locale constant that can be used in app.config.ts
export const DEFAULT_LOCALE = DEFAULT_LOCALE_CONFIG.angularLocale;

const LOCALE_STORAGE_KEY = 'sapik.locale';

// The default locale is registered eagerly so that date and number pipes work
// from the very first render.
registerLocaleData(localeFr, DEFAULT_LOCALE);

@Injectable({
  providedIn: 'root'
})
export class LocaleService {
  private loadedAngularLocales = new Set<string>([DEFAULT_LOCALE]);
  private currentLocaleConfig: LocaleConfig;

  constructor() {
    const stored = this.readStoredLocale();
    this.currentLocaleConfig = (stored && getLocaleConfig(stored)) || detectBrowserLocale();
    void this.loadAngularLocale(this.currentLocaleConfig.angularLocale);
  }

  private readStoredLocale(): string | null {
    try {
      return localStorage.getItem(LOCALE_STORAGE_KEY);
    } catch {
      return null;
    }
  }

  /**
   * Get the current locale configuration
   */
  getCurrentLocaleConfig(): LocaleConfig {
    return this.currentLocaleConfig;
  }

  /**
   * Get the Angular locale used to format dates and numbers (e.g., 'fr-FR')
   */
  getAngularLocale(): string {
    return this.currentLocaleConfig.angularLocale;
  }

  /**
   * Get translation file name for current locale (e.g., 'en-US', 'fr-FR')
   */
  getTranslationFile(): string {
    return this.currentLocaleConfig.translationFile;
  }

  // Get all available locales for UI display
  getAvailableLocales(): Array<{code: string, label: string}> {
    return VALID_LOCALES.map(config => ({code: config.code, label: config.displayLabel}));
  }

  /**
   * Change the locale and remember it. The page is reloaded so that every
   * pipe and PrimeNG label picks up the new locale.
   */
  setLocale(code: string): void {
    const config = getLocaleConfig(code);
    if (!config) return;
    try {
      localStorage.setItem(LOCALE_STORAGE_KEY, config.code);
    } catch {
      // Storage may be unavailable (private mode): the choice lasts for this page only.
    }
    window.location.reload();
  }

  /**
   * Dynamically load and register Angular locale data when needed
   */
  async loadAngularLocale(angularLocale: string): Promise<void> {
    if (this.loadedAngularLocales.has(angularLocale)) {
      return;
    }

    const config = VALID_LOCALES.find(c => c.angularLocale === angularLocale);
    if (!config) {
      console.warn(`Angular locale ${angularLocale} not supported`);
      return;
    }

    try {
      const localeModule = await config.angularLocaleModule();
      registerLocaleData(localeModule.default, angularLocale);
      this.loadedAngularLocales.add(angularLocale);
    } catch (error) {
      console.error(`Failed to load Angular locale data for ${angularLocale}:`, error);
    }
  }
}
