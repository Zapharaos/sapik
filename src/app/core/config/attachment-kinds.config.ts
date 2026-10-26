import {AttachmentKind} from '@core/api';

export interface AttachmentKindOption {
  value: AttachmentKind;
  icon: string;
  /** Translation key of the label. */
  label: string;
}

/** Labels an attachment can have, in the order a tap cycles through them. */
export const ATTACHMENT_KINDS: AttachmentKindOption[] = [
  {value: '', icon: 'pi pi-tag', label: 'attachment.none'},
  {value: 'receipt', icon: 'pi pi-receipt', label: 'attachment.receipt'},
  {value: 'ticket', icon: 'pi pi-ticket', label: 'attachment.ticket'},
  {value: 'photo', icon: 'pi pi-image', label: 'attachment.photo'},
  {value: 'other', icon: 'pi pi-file', label: 'attachment.other'},
];

export function attachmentKind(value: AttachmentKind | null | undefined): AttachmentKindOption {
  return ATTACHMENT_KINDS.find(k => k.value === (value ?? '')) ?? ATTACHMENT_KINDS[0];
}

/** The label after this one, for the tap-to-change badge. */
export function nextAttachmentKind(value: AttachmentKind): AttachmentKind {
  const i = ATTACHMENT_KINDS.findIndex(k => k.value === value);
  return ATTACHMENT_KINDS[(i + 1) % ATTACHMENT_KINDS.length].value;
}

/** Whether a file is a PDF document rather than a picture. */
export function isDocument(contentType: string): boolean {
  return contentType === 'application/pdf';
}
