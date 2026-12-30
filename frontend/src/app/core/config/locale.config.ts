/**
 * Locale configuration
 *
 * - language: Display language for UI text
 * - angularLocale: Angular locale code for date/number formatting
 * - translationFile: Translation file name in assets/i18n
 */

export interface LocaleConfig {
  code: string;             // Locale code (e.g., 'fr-fr')
  language: string;         // UI language code (e.g., 'fr')
  displayLabel: string;     // Display name for UI
  angularLocale: string;    // Angular locale code for date/number formatting
  translationFile: string;  // Translation file name (e.g., 'en-US', 'fr-FR')
  angularLocaleModule: () => Promise<any>; // Angular locale module loader
}

export const VALID_LOCALES: LocaleConfig[] = [
  {
    code: 'fr-fr',
    language: 'fr',
    displayLabel: 'Français',
    angularLocale: 'fr-FR',
    translationFile: 'fr-FR',
    angularLocaleModule: () => import('@angular/common/locales/fr')
  },
  {
    code: 'en-us',
    language: 'en',
    displayLabel: 'English',
    angularLocale: 'en-US',
    translationFile: 'en-US',
    angularLocaleModule: () => import('@angular/common/locales/en')
  },
];

export const DEFAULT_LOCALE_CONFIG = VALID_LOCALES[0];

/**
 * Get locale config by code
 */
export function getLocaleConfig(code: string): LocaleConfig | undefined {
  return VALID_LOCALES.find(l => l.code === code.toLowerCase());
}

/**
 * Detect the best matching locale from the browser's language preferences,
 * falling back to the default locale (French).
 */
export function detectBrowserLocale(): LocaleConfig {
  const languages: readonly string[] =
    navigator.languages?.length ? navigator.languages : [navigator.language];

  for (const lang of languages) {
    const lower = lang.toLowerCase();
    const exact = VALID_LOCALES.find(l => l.code === lower);
    if (exact) return exact;

    const languageCode = lower.split('-')[0];
    const byLanguage = VALID_LOCALES.find(l => l.language === languageCode);
    if (byLanguage) return byLanguage;
  }

  return DEFAULT_LOCALE_CONFIG;
}
