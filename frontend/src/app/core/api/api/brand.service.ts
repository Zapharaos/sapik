import {inject, Injectable} from '@angular/core';
import {HttpClient} from '@angular/common/http';
import {Observable} from 'rxjs';
import {BASE_PATH} from '../variables';
import {Brand} from '../model/models';

@Injectable({
  providedIn: 'root'
})
export class BrandService {
  private readonly http = inject(HttpClient);
  private readonly basePath = inject(BASE_PATH);

  private url(path = ''): string {
    return `${this.basePath}/api/v1/brands${path}`;
  }

  listBrands(): Observable<Brand[]> {
    return this.http.get<Brand[]>(this.url());
  }

  createBrand(name: string, aliases: string[], logo: File): Observable<Brand> {
    const form = new FormData();
    form.append('name', name);
    form.append('aliases', aliases.join(','));
    form.append('logo', logo, logo.name);
    return this.http.post<Brand>(this.url(), form);
  }

  deleteBrand(key: string): Observable<void> {
    return this.http.delete<void>(this.url(`/${encodeURIComponent(key)}`));
  }

  logoUrl(key: string): string {
    return this.url(`/${encodeURIComponent(key)}/logo`);
  }
}
