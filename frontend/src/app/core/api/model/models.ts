/**
 * Models of the Sapik API (sapik-backend).
 */

export interface Participant {
  id: string;
  tripId: string;
  name: string;
  color: string;
  position: number;
  /** Account this participant is (null when none), and its name. */
  userId: string | null;
  userName: string;
  /** Whether the participant has a secret link to the trip. */
  hasLink: boolean;
}

export interface Category {
  id: string;
  tripId: string;
  name: string;
  icon: string;
  color: string;
  position: number;
}

/** A merchant an expense can be tagged with, shown with its logo. */
export interface Brand {
  /** Built-in key ("airbnb") or "c-<id>" for a custom brand. */
  key: string;
  name: string;
  domain?: string;
  /** Other spellings matched in expense titles. */
  aliases: string[];
  custom: boolean;
  /** Account that added a custom brand. */
  createdBy?: string;
}

export interface Trip {
  id: string;
  name: string;
  description: string;
  emoji: string;
  /** Base currency in which balances are settled. */
  currency: string;
  /** Second currency shown next to every amount ('' when none). */
  altCurrency: string;
  startDate: string;
  endDate: string;
  participants: Participant[];
  categories: Category[];
  tags: Tag[];
  /** When the trip was archived (RFC 3339), empty while it is active. */
  archivedAt: string;
  createdAt: string;
  updatedAt: string;
  expenseCount: number;
  total: number;
  /** Account managing the trip. */
  ownerId: string | null;
  /** What whoever asks may do: manage the trip, or take part in it. */
  role: TripRole;
  /** Participant whoever asks is (null when none). */
  me: string | null;
}

export type TripRole = 'owner' | 'member';

export interface TripInput {
  name: string;
  description: string;
  emoji: string;
  currency: string;
  altCurrency: string;
  startDate: string;
  endDate: string;
  /** Names of the first participants, only read on creation. */
  participants?: string[];
}

export interface ParticipantInput {
  name: string;
  color?: string;
  position?: number;
}

export interface CategoryInput {
  name: string;
  icon: string;
  color: string;
  position?: number;
}

export type ExpenseType = 'expense' | 'transfer';
export type SplitMode = 'equal' | 'shares' | 'percent' | 'amounts';
/** How an expense was paid ('' when not said). */
export type PaymentMethod = '' | 'card' | 'cash' | 'apple_pay' | 'google_pay' | 'bank_transfer' | 'mobile_app' | 'other';
export type RateSource = '' | 'identity' | 'live' | 'hourly' | 'daily' | 'manual';

export interface Share {
  participantId: string;
  /** Value entered for the split mode (1, parts, percent or amount). */
  value: number;
  /** Resulting amount, in the expense currency. */
  owed: number;
}

/** Label of an attachment ('' when not said). */
export type AttachmentKind = '' | 'receipt' | 'ticket' | 'photo' | 'other';

/** A file attached to an expense: a picture or a PDF document. */
export interface ExpenseImage {
  id: string;
  expenseId: string;
  filename: string;
  contentType: string;
  size: number;
  kind: AttachmentKind;
  createdAt: string;
}

export interface Expense {
  id: string;
  tripId: string;
  type: ExpenseType;
  title: string;
  notes: string;
  /** Brand key, empty when none. */
  brand: string;
  /** RFC 3339 date-time keeping the offset it was entered with, or a date alone ("2026-10-25") when the time is unknown. */
  date: string;
  paidBy: string;
  paymentMethod: PaymentMethod;
  currency: string;
  amount: number;
  altCurrency: string;
  altAmount: number;
  /** Value of 1 currency in altCurrency. */
  rate: number;
  rateSource: RateSource;
  rateDate: string;
  /** Amount in the trip currency. */
  baseAmount: number;
  baseRate: number;
  splitMode: SplitMode;
  shares: Share[];
  /** Paid by its only beneficiary: visible to them only, left out of the shared figures. */
  personal: boolean;
  /** Category of the expense: one at most. */
  categoryIds: string[];
  /** Tags of the trip (a city, an occasion): the expense counts in full in each. */
  tagIds: string[];
  images: ExpenseImage[];
  createdAt: string;
  updatedAt: string;
}

export interface ShareInput {
  participantId: string;
  value: number;
}

export interface ExpenseInput {
  type: ExpenseType;
  title: string;
  notes: string;
  /** Brand key, empty when none. */
  brand: string;
  /** RFC 3339 date-time, or a date alone when the time is unknown. */
  date: string;
  paidBy: string;
  paymentMethod: PaymentMethod;
  currency: string;
  /** Send amount and/or altAmount: with both the rate is derived, with one the other is converted. */
  amount: number | null;
  /** Second currency, empty for none. */
  altCurrency: string;
  altAmount: number | null;
  splitMode: SplitMode;
  shares: ShareInput[];
  /** One category at most. */
  categoryIds: string[];
  tagIds: string[];
}

export interface Balance {
  participantId: string;
  paid: number;
  owed: number;
  /** Positive when the participant must receive money. */
  balance: number;
}

export interface Settlement {
  from: string;
  to: string;
  amount: number;
}

/** A budget and what was spent against it, in the trip currency (budget 0: none set). */
export interface BudgetLine {
  categoryId: string | null;
  budget: number;
  spent: number;
}

/** The budget of the group, or of a participant. */
export interface BudgetScope {
  /**
   * Without a total budget, the sum of the category budgets against the
   * spending in those categories (derived), the rest being elsewhere.
   */
  total: BudgetLine;
  derived: boolean;
  elsewhere: number;
  /** The categories with a budget, in the trip's order. */
  categories: BudgetLine[];
}

/** The group's budget, and mine (null when I am no participant). */
export interface BudgetReport {
  currency: string;
  group: BudgetScope;
  mine: BudgetScope | null;
}

/** A total and amounts per category (by category id); null or missing for none. */
export interface BudgetInput {
  total: number | null;
  categories: Record<string, number>;
}

/** A field changed by an action of the history, as displayed values. */
export interface ActivityChange {
  field: string;
  /** Empty for a creation. */
  from: string;
  /** Empty for a deletion. */
  to: string;
}

/** One line of a trip's history. */
export interface ActivityEntry {
  id: string;
  tripId: string;
  at: string;
  actorName: string;
  /** "expense.created", "participant.added"... */
  action: string;
  expenseId: string | null;
  subject: string;
  changes: ActivityChange[];
}

/** A trip created by an import, and what could not be brought over. */
export interface ImportResult {
  trip: Trip;
  imported: number;
  /** Expenses left out, as "Title: reason". */
  skipped: string[];
  attachments: number;
  failedAttachments: number;
}

export interface Balances {
  currency: string;
  balances: Balance[];
  settlements: Settlement[];
}

export interface Rate {
  base: string;
  quote: string;
  rate: number;
  source: RateSource;
  /** Day ('2026-10-25') or UTC hour ('2026-10-25T14') of the rate. */
  date: string;
}

export interface ErrorResponse {
  title: string;
  message: string;
}

/** An account. */
export interface User {
  id: string;
  email: string;
  name: string;
  admin: boolean;
  /** Disabled accounts cannot sign in. */
  disabled: boolean;
  /** False for an account that only signs in with SSO. */
  hasPassword: boolean;
  twoFactor: boolean;
  /** How many recovery codes are left. */
  recoveryCodes: number;
  /** Whether the account is linked to the current identity provider. */
  sso: boolean;
  createdAt: string;
}

/** Who is using the app. */
export interface MeResponse {
  /** Signed-in account, null when signed out. */
  user: User | null;
  /** Whether participant links were opened on this browser. */
  guest: boolean;
  /** Set, instead of signing in, when a two-factor code is needed. */
  challenge?: string;
}

/** How to sign in: the identity provider, null when there is none. */
export interface AuthConfig {
  sso: {name: string, iconUrl: string} | null;
}

/** A secret to add to an authenticator app. */
export interface TwoFactorSetup {
  secret: string;
  uri: string;
  /** PNG in a data: URI. */
  qrCode: string;
}

/** How accounts can be created. */
export interface SignupSettings {
  /** With an invitation. */
  signup: boolean;
  /** By a first single sign-on, without invitation. */
  ssoSignup: boolean;
}

/** The OpenID Connect provider. */
export interface SSOSettings {
  enabled: boolean;
  name: string;
  iconUrl: string;
  issuer: string;
  clientId: string;
  scopes: string[];
  groupsClaim: string;
  allowedGroups: string[];
  adminGroups: string[];
}

export interface AdminSettings extends SignupSettings {
  sso: SSOSettings;
  clientSecretSet: boolean;
  /** Address to allow at the provider. */
  redirectUrl: string;
}

/** An entry of the audit trail. */
export interface AuditEvent {
  id: number;
  at: string;
  event: string;
  failed: boolean;
  actor: string;
  target: string;
  ip: string;
  userAgent: string;
}

/** A link to choose a new password, made by an administrator. */
export interface PasswordReset {
  /** Only known when the link was just created: the link is /reset/{token}. */
  token?: string;
  expiresAt: string;
  user: User;
}

/** An invitation to sign up. */
export interface Invite {
  id: string;
  note: string;
  admin: boolean;
  createdAt: string;
  expiresAt: string;
  /** When someone signed up with it ('' before), and who. */
  usedAt: string;
  usedBy: string;
  /** Only known when the invitation was just created. */
  token?: string;
}

export interface SignupInput {
  token: string;
  email: string;
  name: string;
  password: string;
}

/** Where a participant link leads. */
export interface JoinResponse {
  tripId: string;
  participantId: string;
}

/** Groups expenses across categories (a city of a road trip, an occasion). */
export interface Tag {
  id: string;
  tripId: string;
  name: string;
  /** Emoji, empty for the default one. */
  icon: string;
  /** Hex color, empty for the default one. */
  color: string;
  position: number;
}

export interface TagInput {
  name: string;
  icon: string;
  color: string;
  position?: number;
}

/** Categories and tags of another trip to copy. */
export interface ImportLabelsInput {
  sourceTripId: string;
  categoryIds: string[];
  tagIds: string[];
}

export interface ImportLabelsResult {
  categories: number;
  tags: number;
  /** Picked but already in the trip (same name). */
  skipped: number;
}
