import {ApplicationConfig, inject, isDevMode, LOCALE_ID, provideZoneChangeDetection} from '@angular/core';
import {provideServiceWorker} from '@angular/service-worker';
import {provideRouter, withComponentInputBinding} from '@angular/router';
import {provideAnimations} from '@angular/platform-browser/animations';
import {providePrimeNG} from 'primeng/config';
import {provideTranslateService} from '@ngx-translate/core';
import {provideTranslateHttpLoader} from '@ngx-translate/http-loader';
import {provideHttpClient, withInterceptors} from '@angular/common/http';

import {routes} from './app.routes';
import {DEFAULT_LOCALE, LocaleService} from '@core/services/locale.service';
import {PresetDefault} from '../assets/presets/default';
import {ConfirmationService, MessageService} from 'primeng/api';
import {environment} from '../environments/environment';
import {provideApi} from '@core/api';
import {sessionInterceptor} from '@core/services/session.service';

export const appConfig: ApplicationConfig = {
  providers: [
    provideZoneChangeDetection({eventCoalescing: true}),
    provideRouter(routes, withComponentInputBinding()),
    provideAnimations(),
    provideHttpClient(withInterceptors([sessionInterceptor])),
    provideApi(environment.apiUrl),
    providePrimeNG({
      theme: {
        preset: PresetDefault,
        options: {
          cssLayer: {
            name: 'primeng',
            order: 'tailwind-base, primeng, tailwind-utilities'
          }
        }
      }
    }),
    provideTranslateService({
      loader: provideTranslateHttpLoader({
        prefix: '/assets/i18n/',
        suffix: '.json'
      }),
      fallbackLang: DEFAULT_LOCALE,
      lang: DEFAULT_LOCALE
    }),
    {
      // fr-FR is registered eagerly and en-US ships with Angular.
      provide: LOCALE_ID, useFactory: () => inject(LocaleService).getAngularLocale()
    },
    MessageService,
    ConfirmationService,
    provideServiceWorker('ngsw-worker.js', {
      enabled: !isDevMode(),
      registrationStrategy: 'registerWhenStable:30000',
    }),
  ]
};
