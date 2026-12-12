// Winlink forms open in their own tab and post back to the server; the
// composer polls for the result and fills itself in. The forminstance key
// ties the posted form to this composer. The server issues it: Phat's page
// registers one before it opens a form, and the server takes a form's post
// only under a registered key. It travels in the URL that opens the form,
// in the poll, and in the composer's send, where the server attaches the
// form's files by it. It is not a cookie: a form runs in a sandbox, so its
// post is cross-site, and the browser stops sending a SameSite=Lax cookie
// with it after about two minutes.
import * as api from './api';
import type { Message } from './types';
import { composerOpen, draft } from '../pages/mailbox/store';
import { toast } from '../ui/Toast';

let timer: ReturnType<typeof setTimeout> | null = null;
let polling = false;
let key: string | null = null;
// generation changes on every start and stop, so a registration that
// finishes after the composer closed or opened another form is dropped.
let generation = 0;

const split = (s: string) => s.split(/[ ;,]/).filter(Boolean);

// formName returns the form's name for an RMS Express form attachment,
// or null for any other file.
export function formName(file: string): string | null {
  const m = file.match(/^RMS_Express_Form_([\w .]+?)(?:-\d+)?\.xml$/i);
  return m ? m[1]! : null;
}

// formInstanceKey is the key of the form this composer waits for, or null
// when no form is open.
export function formInstanceKey(): string | null {
  return key;
}

// startFormPolling registers a key with the server, starts waiting for a
// new form under it and returns it, for the caller to put in the URL that
// opens the form. It throws when the server refuses, or when the composer
// stopped or started another form meanwhile.
export async function startFormPolling(): Promise<string> {
  stopFormPolling();
  const gen = generation;
  const { key: registered } = await api.registerFormInstance();
  if (gen !== generation) throw new Error('the form was cancelled');
  key = registered;
  polling = true;
  void poll();
  return registered;
}

export function stopFormPolling(): void {
  generation++;
  if (timer) clearTimeout(timer);
  timer = null;
  polling = false;
  key = null;
}

async function poll(): Promise<void> {
  if (!polling || !composerOpen.value || key === null) return;
  let data: Record<string, unknown>;
  try {
    data = await api.pollForm(key);
  } catch {
    // Nothing posted yet.
    if (polling && composerOpen.value) timer = setTimeout(() => void poll(), 1000);
    return;
  }
  if (!polling || !composerOpen.value) return;
  const str = (k: string) => (typeof data[k] === 'string' ? (data[k] as string) : '');
  const d = { ...draft.value, body: str('msg_body') };
  if (str('msg_to')) d.to = split(str('msg_to'));
  if (str('msg_cc')) d.cc = split(str('msg_cc'));
  // A form-based reply keeps the composer's Re: subject when the form sends none.
  if (str('msg_subject')) d.subject = str('msg_subject');
  draft.value = d;
}

// replyFormFor opens the reply form when the message carries a form whose
// definition names a reply template. Only the first form attachment counts.
export async function replyFormFor(msg: Message): Promise<void> {
  const file = (msg.Files ?? []).find((f) => formName(f.Name));
  if (!file) return;
  const url = api.attachmentUrl(msg.Folder, msg.MID, file.Name);
  let xml: string;
  try {
    const res = await fetch(`${url}?rendertohtml=false`);
    if (!res.ok) return;
    xml = await res.text();
  } catch {
    return;
  }
  const doc = new DOMParser().parseFromString(xml, 'text/xml');
  const tmpl = doc.evaluate('/RMS_Express_Form/form_parameters/reply_template', doc, null, XPathResult.STRING_TYPE, null);
  if (!tmpl.stringValue) return;
  let key: string;
  try {
    key = await startFormPolling();
  } catch (err) {
    toast(`Could not open the reply form: ${err instanceof Error ? err.message : String(err)}`, { kind: 'error' });
    return;
  }
  window.open(`${api.attachmentUrl(msg.Folder, msg.MID, file.Name, true)}&in-reply-to=${encodeURIComponent(`${msg.Folder}/${msg.MID}`)}&forminstance=${encodeURIComponent(key)}`);
}
