import {Component, inject, input} from '@angular/core';
import {Location} from '@angular/common';
import {Router, RouterLink} from '@angular/router';
import {ButtonModule} from 'primeng/button';
import {MenuModule} from 'primeng/menu';
import {MenuItem} from 'primeng/api';
import {TranslateModule, TranslateService} from '@ngx-translate/core';
import {LocaleService} from '@core/services/locale.service';
import {SessionService} from '@core/services/session.service';

@Component({
  selector: 'app-basic-layout',
  standalone: true,
  imports: [ButtonModule, MenuModule, RouterLink, TranslateModule],
  templateUrl: './basic-layout.component.html',
  styleUrl: './basic-layout.component.scss'
})
export class BasicLayoutComponent {
  /** Title shown next to the back button; the app name when empty. */
  readonly title = input('');
  /** Shows a back button instead of the logo. */
  readonly back = input<string | null>(null);
  /** Makes the back button go to its route rather than to the previous page. */
  readonly backToRoute = input(false);

  private readonly location = inject(Location);
  private readonly router = inject(Router);
  private readonly localeService = inject(LocaleService);
  private readonly translate = inject(TranslateService);
  protected readonly session = inject(SessionService);

  protected readonly languages: MenuItem[] = this.localeService.getAvailableLocales().map(l => ({
    label: l.label,
    icon: l.code === this.localeService.getCurrentLocaleConfig().code ? 'pi pi-check' : 'pi pi-blank',
    command: () => this.localeService.setLocale(l.code),
  }));

  goBack(fallback: string) {
    if (this.backToRoute()) {
      this.router.navigateByUrl(fallback);
      return;
    }
    // Prefer the browser history so scroll positions are kept; fall back to the
    // given route when the page was opened directly.
    if (window.history.length > 1) {
      this.location.back();
    } else {
      window.location.href = fallback;
    }
  }

  protected get languageLabel(): string {
    return this.translate.instant('layout.language');
  }
}
