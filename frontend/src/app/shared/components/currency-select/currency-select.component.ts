import {Component, forwardRef, inject, input, LOCALE_ID} from '@angular/core';
import {ControlValueAccessor, FormsModule, NG_VALUE_ACCESSOR} from '@angular/forms';
import {SelectModule} from 'primeng/select';
import {CURRENCIES} from '@core/config/currencies.config';

interface CurrencyItem {
  code: string;
  flag: string;
  name: string;
  label: string;
}

/**
 * Searchable currency picker (flag, code and localized name).
 */
@Component({
  selector: 'app-currency-select',
  standalone: true,
  imports: [FormsModule, SelectModule],
  providers: [{provide: NG_VALUE_ACCESSOR, useExisting: forwardRef(() => CurrencySelectComponent), multi: true}],
  template: `
    <p-select [options]="items" [(ngModel)]="value" (ngModelChange)="onChange($event)" (onBlur)="onTouched()"
              optionLabel="label" optionValue="code" [filter]="true" filterBy="label" [showClear]="clearable()"
              [placeholder]="placeholder()" [disabled]="disabled" appendTo="body" styleClass="w-full"
              [inputId]="inputId()">
      <ng-template #selectedItem let-item>
        @if (item) {
          <span class="flex items-center gap-2"><span>{{ item.flag }}</span><b>{{ item.code }}</b></span>
        }
      </ng-template>
      <ng-template #item let-item>
        <span class="flex items-center gap-2">
          <span>{{ item.flag }}</span><b class="w-10">{{ item.code }}</b><span class="text-light">{{ item.name }}</span>
        </span>
      </ng-template>
    </p-select>
  `,
})
export class CurrencySelectComponent implements ControlValueAccessor {
  readonly clearable = input(false);
  readonly placeholder = input('');
  readonly inputId = input<string | undefined>(undefined);

  private readonly locale = inject(LOCALE_ID);
  protected readonly items: CurrencyItem[];

  protected value: string | null = null;
  protected disabled = false;
  protected onChange: (value: string | null) => void = () => {};
  protected onTouched: () => void = () => {};

  constructor() {
    let names: Intl.DisplayNames | null = null;
    try {
      names = new Intl.DisplayNames([this.locale], {type: 'currency'});
    } catch {
      names = null;
    }
    this.items = CURRENCIES.map(c => {
      const name = names?.of(c.code) ?? c.code;
      return {...c, name, label: `${c.code} ${name}`};
    });
  }

  writeValue(value: string | null): void {
    this.value = value || null;
  }

  registerOnChange(fn: (value: string | null) => void): void {
    this.onChange = v => fn(v ?? '');
  }

  registerOnTouched(fn: () => void): void {
    this.onTouched = fn;
  }

  setDisabledState(disabled: boolean): void {
    this.disabled = disabled;
  }
}
