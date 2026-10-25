import {Component, OnInit} from '@angular/core';
import {RouterOutlet} from '@angular/router';
import {TranslateService} from '@ngx-translate/core';
import {PrimeNG} from 'primeng/config';
import {Toast} from 'primeng/toast';
import {ConfirmDialog} from 'primeng/confirmdialog';
import {LocaleService} from '@core/services/locale.service';

@Component({
  selector: 'app-root',
  imports: [RouterOutlet, Toast, ConfirmDialog],
  template: `
    <p-toast key="main-toast" position="top-center"/>
    <p-confirmDialog [style]="{width: 'min(28rem, 92vw)'}"/>
    <router-outlet/>
  `,
})
export class AppComponent implements OnInit {
  constructor(private config: PrimeNG,
              private translateService: TranslateService,
              private localeService: LocaleService) {
  }

  ngOnInit() {
    this.translateService.get('primeng').subscribe({
      next: res => this.config.setTranslation(res),
      error: () => {},
    });

    this.translateService.use(this.localeService.getTranslationFile());
  }
}
