/** Absolute link to a page of the app ("/join/abc" → "https://sapik.example.com/join/abc"). */
export function appLink(path: string): string {
  return new URL(path, window.location.origin).toString();
}

/**
 * Hands a link over: the share sheet of the phone when there is one, the
 * clipboard otherwise. Resolves to 'shared', 'copied' or 'failed'.
 */
export async function shareLink(url: string, title: string, text?: string): Promise<'shared' | 'copied' | 'failed'> {
  if (navigator.share) {
    try {
      await navigator.share({title, text, url});
      return 'shared';
    } catch (err) {
      // Closing the share sheet is not a failure.
      if ((err as DOMException)?.name === 'AbortError') return 'shared';
    }
  }
  return copyText(url);
}

/** Copies a text to the clipboard. */
export async function copyText(text: string): Promise<'copied' | 'failed'> {
  try {
    await navigator.clipboard.writeText(text);
    return 'copied';
  } catch {
    return 'failed';
  }
}
