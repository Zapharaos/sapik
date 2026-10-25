import {Component} from '@angular/core';
import {RouterLink} from '@angular/router';
import {ButtonModule} from 'primeng/button';
import {TranslateModule} from '@ngx-translate/core';
import {BasicLayoutComponent} from '@shared/layouts/basic-layout/basic-layout.component';

@Component({
  selector: 'app-not-found',
  standalone: true,
  imports: [BasicLayoutComponent, ButtonModule, RouterLink, TranslateModule],
  template: `
    <app-basic-layout>
      <div class="flex flex-col items-center text-center gap-4 pt-20">
        <span class="text-7xl">🌵</span>
        <h2 class="text-2xl font-bold">{{ 'shared.not-found.message' | translate }}</h2>
        <p-button [label]="'shared.not-found.button' | translate" icon="pi pi-home" routerLink="/"/>
      </div>
    </app-basic-layout>
  `,
})
export class NotFoundComponent {
}
