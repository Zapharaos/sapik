import {Component, inject} from '@angular/core';
import {RouterLink} from '@angular/router';
import {TranslateModule} from '@ngx-translate/core';
import {LocaleService} from '@core/services/locale.service';

/** What visitors who are not signed in see on "/": what Sapik does, how to host it, where to sign in. */
@Component({
  selector: 'app-landing',
  standalone: true,
  imports: [RouterLink, TranslateModule],
  templateUrl: './landing.component.html',
  styleUrl: './landing.component.scss',
})
export class LandingComponent {
  private readonly locales = inject(LocaleService);

  protected readonly repository = 'https://github.com/Zapharaos/sapik';
  protected readonly year = new Date().getFullYear();
  /** Screenshots of a demo account, taken in each language. */
  protected readonly shots = `assets/landing/${this.locales.getCurrentLocaleConfig().language}`;
  protected readonly otherLocales = this.locales.getAvailableLocales()
    .filter(l => l.code !== this.locales.getCurrentLocaleConfig().code);

  protected readonly extras = ['splits', 'receipts', 'private', 'tricount', 'export', 'security', 'backups', 'pwa'];
  protected readonly install = [
    `git clone ${this.repository}.git`,
    'cd sapik/deploy',
    'cp .env.example .env && chmod 600 .env',
    './deploy.sh <version>',
  ].join('\n');

  protected setLocale(code: string) {
    this.locales.setLocale(code);
  }
}
