vi.mock('../../../lib/api', async (orig) => ({
  ...(await orig<typeof import('../../../lib/api')>()),
  pollForm: vi.fn(),
  registerFormInstance: vi.fn(),
}));
import * as api from '../../../lib/api';
import * as store from '../store';
import { formInstanceKey, replyFormFor, startFormPolling, stopFormPolling } from '../../../lib/forms';
import type { Message } from '../../../lib/types';

const poll = api.pollForm as unknown as ReturnType<typeof vi.fn>;
const register = api.registerFormInstance as unknown as ReturnType<typeof vi.fn>;
const KEY = '0123456789abcdef0123456789abcdef';

beforeEach(() => {
  vi.clearAllMocks();
  vi.useFakeTimers();
  store.composerOpen.value = true;
  store.draft.value = { ...store.emptyDraft(), subject: 'Re: ICS-213' };
  register.mockResolvedValue({ key: KEY });
});
afterEach(() => {
  stopFormPolling();
  vi.useRealTimers();
});

test('polling registers a key with the server, asks for it each second, then fills the composer', async () => {
  poll.mockRejectedValueOnce(new Error('404')).mockResolvedValueOnce({
    msg_to: 'EOC-1;N5CALL', msg_cc: '', msg_subject: '', msg_body: 'Form body',
  });
  const key = await startFormPolling();
  expect(register).toHaveBeenCalledTimes(1);
  expect(key).toBe(KEY);
  expect(formInstanceKey()).toBe(key);
  await vi.advanceTimersByTimeAsync(0);
  expect(poll).toHaveBeenCalledTimes(1);
  await vi.advanceTimersByTimeAsync(1000);
  expect(poll).toHaveBeenCalledTimes(2);
  expect(poll.mock.calls).toEqual([[key], [key]]);
  expect(store.draft.value.to).toEqual(['EOC-1', 'N5CALL']);
  expect(store.draft.value.body).toBe('Form body');
  // An empty subject from the form keeps the reply's Re: subject.
  expect(store.draft.value.subject).toBe('Re: ICS-213');
});

test('stopping forgets the key and the retry', async () => {
  poll.mockRejectedValue(new Error('404'));
  await startFormPolling();
  await vi.advanceTimersByTimeAsync(0);
  stopFormPolling();
  expect(formInstanceKey()).toBeNull();
  await vi.advanceTimersByTimeAsync(3000);
  expect(poll).toHaveBeenCalledTimes(1);
});

test('a registration the server refuses opens nothing and keeps no key', async () => {
  register.mockRejectedValueOnce(new Error('cross-origin request detected'));
  await expect(startFormPolling()).rejects.toThrow('cross-origin');
  expect(formInstanceKey()).toBeNull();
  await vi.advanceTimersByTimeAsync(3000);
  expect(poll).not.toHaveBeenCalled();
});

test('a registration that lands after the composer stopped is dropped', async () => {
  let resolve!: (v: { key: string }) => void;
  register.mockReturnValueOnce(new Promise((r) => { resolve = r; }));
  const started = startFormPolling();
  stopFormPolling();
  resolve({ key: KEY });
  await expect(started).rejects.toThrow('cancelled');
  expect(formInstanceKey()).toBeNull();
  expect(poll).not.toHaveBeenCalled();
});

const formMsg = (name: string): Message => ({
  MID: 'm1', Folder: 'in', From: { Addr: 'EOC-1' }, To: [], Cc: null, Subject: 's', Date: '', Size: 1,
  Unread: false, P2POnly: false, Starred: false, Labels: [], Body: '', BodyHTML: '', Files: [{ Name: name, Size: 1 }],
});

test('a form with a reply template opens the reply form and starts polling', async () => {
  vi.useRealTimers();
  const xml = '<RMS_Express_Form><form_parameters><reply_template>ICS213_Reply.txt</reply_template></form_parameters></RMS_Express_Form>';
  vi.stubGlobal('fetch', vi.fn(async () => new Response(xml)));
  const open = vi.fn();
  vi.stubGlobal('open', open);
  poll.mockRejectedValue(new Error('404'));
  await replyFormFor(formMsg('RMS_Express_Form_ICS213_Initial_Viewer.xml'));
  expect(fetch).toHaveBeenCalledWith('/api/mailbox/in/m1/RMS_Express_Form_ICS213_Initial_Viewer.xml?rendertohtml=false');
  expect(register).toHaveBeenCalledTimes(1);
  expect(formInstanceKey()).toBe(KEY);
  expect(open).toHaveBeenCalledWith(`/api/mailbox/in/m1/RMS_Express_Form_ICS213_Initial_Viewer.xml?rendertohtml=true&in-reply-to=in%2Fm1&forminstance=${KEY}`);
  expect(poll).toHaveBeenCalledWith(KEY);
  vi.unstubAllGlobals();
});

test('a reply form whose key the server refuses does not open', async () => {
  vi.useRealTimers();
  const xml = '<RMS_Express_Form><form_parameters><reply_template>ICS213_Reply.txt</reply_template></form_parameters></RMS_Express_Form>';
  vi.stubGlobal('fetch', vi.fn(async () => new Response(xml)));
  const open = vi.fn();
  vi.stubGlobal('open', open);
  register.mockRejectedValueOnce(new Error('refused'));
  await replyFormFor(formMsg('RMS_Express_Form_ICS213_Initial_Viewer.xml'));
  expect(open).not.toHaveBeenCalled();
  expect(formInstanceKey()).toBeNull();
  vi.unstubAllGlobals();
});

test('a form without a reply template opens nothing', async () => {
  vi.useRealTimers();
  vi.stubGlobal('fetch', vi.fn(async () => new Response('<RMS_Express_Form><form_parameters/></RMS_Express_Form>')));
  const open = vi.fn();
  vi.stubGlobal('open', open);
  await replyFormFor(formMsg('RMS_Express_Form_ICS213_Initial_Viewer.xml'));
  expect(open).not.toHaveBeenCalled();
  vi.unstubAllGlobals();
});

test('a message without form attachments fetches nothing', async () => {
  vi.useRealTimers();
  vi.stubGlobal('fetch', vi.fn());
  await replyFormFor(formMsg('photo.jpg'));
  expect(fetch).not.toHaveBeenCalled();
  vi.unstubAllGlobals();
});
