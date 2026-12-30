/** Codes of ?ssoError= sent back by the API. */
const SSO_ERRORS = ['failed', 'too-many', 'exists', 'closed', 'email', 'taken', 'denied', 'disabled'];

/** Translation key of a failed sign-in with the identity provider ('' for none). */
export function ssoErrorKey(code: string | undefined): string {
  return code ? `auth.sso.error.${SSO_ERRORS.includes(code) ? code : 'failed'}` : '';
}

/** Translation key of a refused two-factor code. */
export function twoFactorErrorKey(err: {status?: number} | null): string {
  switch (err?.status) {
    case 400: return 'auth.code.wrong';
    case 429: return 'auth.too-many';
    case 503: return 'account.two-factor.unavailable';
    default: return 'auth.error';
  }
}
