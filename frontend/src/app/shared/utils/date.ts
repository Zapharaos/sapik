/**
 * Expense dates are stored as RFC 3339 strings that keep the offset they were
 * entered with ("2026-10-10T20:00:00+09:00"), so an expense always shows the
 * local time of the place where it happened, whatever the device time zone.
 *
 * In the form, the wall-clock part is edited as a plain local Date and the
 * offset separately.
 *
 * When the time of an expense is unknown, only its day is stored ("2026-10-10").
 */

const DATE_ONLY = /^(\d{4})-(\d{2})-(\d{2})$/;

/** Whether a stored date carries a time (false for a date alone). */
export function hasTime(value: string): boolean {
  return !DATE_ONLY.test(value);
}

const RFC3339 = /^(\d{4})-(\d{2})-(\d{2})T(\d{2}):(\d{2})(?::(\d{2}))?(?:\.\d+)?(Z|[+-]\d{2}:\d{2})$/;

/** Offset of the device for a given moment, in minutes east of UTC. */
export function deviceOffsetMinutes(date = new Date()): number {
  return -date.getTimezoneOffset();
}

/** "+09:00" / "-03:30" / "Z" → minutes. */
export function parseOffset(offset: string): number {
  if (offset === 'Z') return 0;
  const sign = offset.startsWith('-') ? -1 : 1;
  const [h, m] = offset.slice(1).split(':').map(Number);
  return sign * (h * 60 + m);
}

/** minutes → "+09:00". */
export function formatOffset(minutes: number): string {
  const sign = minutes < 0 ? '-' : '+';
  const abs = Math.abs(minutes);
  return `${sign}${pad(Math.floor(abs / 60))}:${pad(abs % 60)}`;
}

/** minutes → "UTC+9" / "UTC+5:30" for labels. */
export function offsetLabel(minutes: number): string {
  if (minutes === 0) return 'UTC';
  const sign = minutes < 0 ? '−' : '+';
  const abs = Math.abs(minutes);
  const m = abs % 60;
  return `UTC${sign}${Math.floor(abs / 60)}${m ? ':' + pad(m) : ''}`;
}

/** Split a stored date into its wall-clock time (as a local Date) and its offset. */
export function splitDate(value: string): {wall: Date, offset: number} {
  const day = DATE_ONLY.exec(value);
  if (day) {
    const [, y, mo, d] = day;
    const wall = new Date(+y, +mo - 1, +d, 12);
    return {wall, offset: deviceOffsetMinutes(wall)};
  }
  const m = RFC3339.exec(value);
  if (!m) {
    const now = new Date();
    return {wall: now, offset: deviceOffsetMinutes(now)};
  }
  const [, y, mo, d, h, mi, s, off] = m;
  return {
    wall: new Date(+y, +mo - 1, +d, +h, +mi, +(s ?? 0)),
    offset: parseOffset(off),
  };
}

/** Join a wall-clock time and an offset back into an RFC 3339 string. */
export function joinDate(wall: Date, offset: number): string {
  return `${wall.getFullYear()}-${pad(wall.getMonth() + 1)}-${pad(wall.getDate())}` +
    `T${pad(wall.getHours())}:${pad(wall.getMinutes())}:00${formatOffset(offset)}`;
}

/** Local day of a stored date ("2026-10-10"), used to group expenses. */
export function dayKey(value: string): string {
  return value.slice(0, 10);
}

/** Local time of a stored date ("20:00"), empty when the time is unknown. */
export function timeLabel(value: string): string {
  return hasTime(value) ? value.slice(11, 16) : '';
}

/** A local Date at noon for a day key, safe to format with the date pipe. */
export function dayToDate(day: string): Date {
  const [y, m, d] = day.split('-').map(Number);
  return new Date(y, m - 1, d, 12);
}

/** Today as "2026-10-25" in the device time zone. */
export function todayKey(): string {
  const now = new Date();
  return `${now.getFullYear()}-${pad(now.getMonth() + 1)}-${pad(now.getDate())}`;
}

/** Date → "2026-10-25" (local). */
export function toDayKey(date: Date | null | undefined): string {
  if (!date) return '';
  return `${date.getFullYear()}-${pad(date.getMonth() + 1)}-${pad(date.getDate())}`;
}

/** Offsets in use around the world, for the time zone picker. */
export const OFFSETS: number[] = [
  -720, -660, -600, -570, -540, -480, -420, -360, -300, -240, -210, -180, -120, -60,
  0, 60, 120, 180, 210, 240, 270, 300, 330, 345, 360, 390, 420, 480, 525, 540, 570, 600, 630, 660, 720, 765, 780, 840,
];

function pad(n: number): string {
  return String(n).padStart(2, '0');
}

/** Number of calendar days from one day to another, both included (0 when not a valid range). */
export function daysBetween(from: string, to: string): number {
  if (!from || !to || to < from) return 0;
  return Math.round((dayToDate(to).getTime() - dayToDate(from).getTime()) / 86400000) + 1;
}
