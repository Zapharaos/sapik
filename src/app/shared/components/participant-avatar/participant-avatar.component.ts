import {Component, computed, input} from '@angular/core';
import {Participant} from '@core/api';

/**
 * Round avatar with the participant's initials on their color.
 */
@Component({
  selector: 'app-participant-avatar',
  standalone: true,
  template: `
    <span class="avatar" [style.background]="color()" [style.width.px]="size()" [style.height.px]="size()"
          [style.font-size.px]="size() * 0.42" [attr.title]="participant()?.name">
      {{ initials() }}
    </span>
  `,
  styles: `
    :host { display: inline-flex; }
    .avatar {
      display: inline-flex;
      align-items: center;
      justify-content: center;
      border-radius: 999px;
      color: #fff;
      font-weight: 800;
      letter-spacing: -.02em;
      flex-shrink: 0;
      box-shadow: 0 0 0 2px var(--card-background);
      user-select: none;
    }
  `
})
export class ParticipantAvatarComponent {
  readonly participant = input<Participant | undefined>();
  readonly size = input(32);

  protected readonly color = computed(() => this.participant()?.color || '#57534e');
  protected readonly initials = computed(() => {
    const name = (this.participant()?.name ?? '?').trim();
    const words = name.split(/\s+/).filter(Boolean);
    if (words.length >= 2) return (words[0][0] + words[1][0]).toUpperCase();
    return name.slice(0, 2).toUpperCase();
  });
}
