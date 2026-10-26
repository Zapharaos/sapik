import {inject, Injectable} from '@angular/core';
import {NavigationEnd, NavigationStart, Router} from '@angular/router';

/** Id of the element pages scroll in (see BasicLayoutComponent). */
const CONTAINER_ID = 'scroll-container';

/** How long to wait for a page to grow tall enough to restore its position. */
const RESTORE_TIMEOUT_MS = 1500;

/**
 * Remembers how far each page was scrolled, and scrolls back there when the
 * user returns to it: with the back button, or after saving a form opened
 * from it (navigate with `state: {restoreScroll: true}`).
 *
 * Pages scroll inside the layout container rather than the window, so the
 * router's own scroll restoration does not apply.
 */
@Injectable({
  providedIn: 'root'
})
export class ScrollMemoryService {
  private readonly router = inject(Router);
  private readonly positions = new Map<string, number>();
  private restoreNext = false;

  constructor() {
    this.router.events.subscribe(event => {
      if (event instanceof NavigationStart) {
        this.save(this.router.url);
        const state = this.router.getCurrentNavigation()?.extras.state;
        this.restoreNext = event.navigationTrigger === 'popstate' || state?.['restoreScroll'] === true;
      } else if (event instanceof NavigationEnd) {
        if (this.restoreNext) {
          this.restore(event.urlAfterRedirects);
        }
        this.restoreNext = false;
      }
    });
  }

  private container(): HTMLElement | null {
    return document.getElementById(CONTAINER_ID);
  }

  private save(url: string) {
    const el = this.container();
    if (el) this.positions.set(url, el.scrollTop);
  }

  /** Scrolls back once the page is rendered and tall enough (its data may still be loading). */
  private restore(url: string) {
    const target = this.positions.get(url);
    if (!target) return;
    const start = performance.now();
    const attempt = () => {
      const el = this.container();
      if (el && el.scrollHeight - el.clientHeight >= target) {
        el.scrollTop = target;
        return;
      }
      if (performance.now() - start < RESTORE_TIMEOUT_MS) {
        requestAnimationFrame(attempt);
      } else if (el) {
        // The page is shorter than before (an expense was deleted...): go as far as possible.
        el.scrollTop = target;
      }
    };
    requestAnimationFrame(attempt);
  }
}
