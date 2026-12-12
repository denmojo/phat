vi.mock('../../../lib/api', async (orig) => ({
  ...(await orig<typeof import('../../../lib/api')>()),
  send: vi.fn(async () => 'Message posted (0.00 kB)'),
  saveDraft: vi.fn(async () => ({ MID: 'd2' })),
  remove: vi.fn(async (mids: string[]) => ({ ok: mids, failed: {} })),
  list: vi.fn(async () => []),
  folders: vi.fn(async () => []),
  labels: vi.fn(async () => []),
  pollForm: vi.fn(async () => { throw new Error('not yet'); }),
  registerFormInstance: vi.fn(async () => ({ key: '0123456789abcdef0123456789abcdef' })),
}));
vi.mock('../../../ui/Toast', async (orig) => ({ ...(await orig<typeof import('../../../ui/Toast')>()), toast: vi.fn() }));
import { render, screen, fireEvent, waitFor } from '@testing-library/preact';
import { toast } from '../../../ui/Toast';
import * as api from '../../../lib/api';
import * as store from '../store';
import { Composer, compose, editAsNew, editDraft, editOutbox, forward, reply } from '../Composer';
import type { Message } from '../../../lib/types';
import { formInstanceKey, startFormPolling } from '../../../lib/forms';

const msg: Message = {
  MID: 'm1', Folder: 'in', From: { Addr: 'EOC-1' }, To: [{ Addr: 'N0CALL' }, { Addr: 'N5CALL' }], Cc: [{ Addr: 'EOC-1' }, { Addr: 'N6CALL' }],
  Subject: 'Shelter status', Date: '2026-09-30T15:31:00Z', Size: 1, Unread: false, P2POnly: false, Starred: false, Labels: [],
  Body: 'All good.\nTwo cots left.', BodyHTML: '', Files: null,
};

// pickFiles fires a real change event; @testing-library/preact turns
// fireEvent.change into an input event, which a file picker never sends.
function pickFiles(input: HTMLInputElement, files: File[]) {
  Object.defineProperty(input, 'files', { configurable: true, value: files });
  input.dispatchEvent(new Event('change', { bubbles: true }));
}

const sent = () => (api.send as unknown as { mock: { calls: [FormData][] } }).mock.calls[0]![0];

beforeEach(() => {
  vi.clearAllMocks();
  store.mycall.value = 'N0CALL';
  store.composerOpen.value = false;
  store.draft.value = store.emptyDraft();
  vi.stubGlobal('open', vi.fn());
});

test('reply all addresses the sender, copies everyone else but me and the sender, and quotes the body', () => {
  reply(msg, true);
  const d = store.draft.value;
  expect(store.composerOpen.value).toBe(true);
  expect(d.to).toEqual(['EOC-1']);
  expect(d.cc).toEqual(['N5CALL', 'N6CALL']);
  expect(d.subject).toBe('Re: Shelter status');
  expect(d.body).toBe('\n\n--- 2026-09-30T15:31:00Z EOC-1 wrote: ---\n>All good.\n>Two cots left.\n');
  expect(d.inReplyTo).toBe('in/m1');
});

test('reply leaves Cc empty and never doubles Re:', () => {
  reply({ ...msg, Subject: 're: Shelter status' }, false);
  expect(store.draft.value.cc).toEqual([]);
  expect(store.draft.value.subject).toBe('re: Shelter status');
});

test('forward has no recipients, a Fw: subject, the quote, and refetches the attachments', async () => {
  const fetchMock = vi.fn(async () => new Response(new Blob(['x'], { type: 'image/png' })));
  vi.stubGlobal('fetch', fetchMock);
  forward({ ...msg, Files: [{ Name: 'map.png', Size: 1 }] });
  expect(store.draft.value.to).toEqual([]);
  expect(store.draft.value.subject).toBe('Fw: Shelter status');
  expect(store.draft.value.body.startsWith('--- 2026-09-30T15:31:00Z EOC-1 wrote: ---\n>All good.')).toBe(true);
  expect(fetchMock).toHaveBeenCalledWith('/api/mailbox/in/m1/map.png');
  await waitFor(() => expect(store.draft.value.files.map((f) => f.name)).toEqual(['map.png']));
  vi.unstubAllGlobals();
});

test('edit as new copies recipients, subject and body as they were', () => {
  vi.stubGlobal('fetch', vi.fn());
  editAsNew(msg);
  expect(store.draft.value.to).toEqual(['N0CALL', 'N5CALL']);
  expect(store.draft.value.cc).toEqual(['EOC-1', 'N6CALL']);
  expect(store.draft.value.subject).toBe('Shelter status');
  expect(store.draft.value.body).toBe('All good.\nTwo cots left.');
  vi.unstubAllGlobals();
});

test('Send with an empty body and subject posts the defaults, a date, and closes', async () => {
  compose();
  render(<Composer />);
  store.draft.value = { ...store.draft.value, to: ['EOC-1', 'N5CALL'] };
  fireEvent.click(await screen.findByRole('button', { name: 'Send' }));
  await waitFor(() => expect(api.send).toHaveBeenCalled());
  const f = sent();
  expect(f.get('to')).toBe('EOC-1,N5CALL');
  expect(f.get('body')).toBe('<No message body>');
  expect(f.get('subject')).toBe('<No subject>');
  expect(Number.isNaN(Date.parse(String(f.get('date'))))).toBe(false);
  expect(f.get('in_reply_to')).toBeNull();
  expect(f.get('p2ponly')).toBeNull();
  expect(f.get('forminstance')).toBeNull();
  await waitFor(() => expect(store.composerOpen.value).toBe(false));
});

test('Send carries attachments, the reply reference and P2P only', async () => {
  reply(msg, false);
  store.draft.value = { ...store.draft.value, files: [new File(['a'], 'a.txt'), new File(['b'], 'b.txt')] };
  render(<Composer />);
  fireEvent.click(screen.getByRole('checkbox', { name: 'P2P only' }));
  fireEvent.click(screen.getByRole('button', { name: 'Send' }));
  await waitFor(() => expect(api.send).toHaveBeenCalled());
  const f = sent();
  expect((f.getAll('files') as File[]).map((x) => x.name)).toEqual(['a.txt', 'b.txt']);
  expect(f.get('in_reply_to')).toBe('in/m1');
  expect(f.get('p2ponly')).toBe('on');
});

test('Send carries the forminstance key while a form is open, so the server attaches its files', async () => {
  compose();
  const key = await startFormPolling();
  render(<Composer />);
  store.draft.value = { ...store.draft.value, to: ['EOC-1'] };
  fireEvent.click(await screen.findByRole('button', { name: 'Send' }));
  await waitFor(() => expect(api.send).toHaveBeenCalled());
  expect(sent().get('forminstance')).toBe(key);
  // Closing the composer after the send forgets the key.
  await waitFor(() => expect(store.composerOpen.value).toBe(false));
  expect(formInstanceKey()).toBeNull();
});

test('picked files accumulate across picks and each can be removed', async () => {
  compose();
  render(<Composer />);
  const input = document.querySelector<HTMLInputElement>('input[type=file]')!;
  pickFiles(input, [new File(['a'], 'a.txt')]);
  pickFiles(input, [new File(['b'], 'b.txt')]);
  expect(store.draft.value.files.map((f) => f.name)).toEqual(['a.txt', 'b.txt']);
  fireEvent.click(await screen.findByRole('button', { name: 'Remove a.txt' }));
  expect(store.draft.value.files.map((f) => f.name)).toEqual(['b.txt']);
});

test('Escape on a typed draft asks before discarding, and Keep editing keeps it', async () => {
  compose();
  render(<Composer />);
  store.draft.value = { ...store.draft.value, subject: 'Net check-in' };
  fireEvent.keyDown(document, { key: 'Escape' });
  expect(await screen.findByText('Discard this message?')).toBeInTheDocument();
  expect(store.composerOpen.value).toBe(true);
  fireEvent.click(screen.getByRole('button', { name: 'Keep editing' }));
  await waitFor(() => expect(screen.queryByText('Discard this message?')).not.toBeInTheDocument());
  expect(store.composerOpen.value).toBe(true);
  expect(store.draft.value.subject).toBe('Net check-in');
});

test('Cancel on a typed draft discards only after Discard is pressed', async () => {
  compose();
  render(<Composer />);
  store.draft.value = { ...store.draft.value, body: 'Two cots left.' };
  fireEvent.click(screen.getByRole('button', { name: 'Cancel' }));
  fireEvent.click(await screen.findByRole('button', { name: 'Discard' }));
  expect(store.composerOpen.value).toBe(false);
  expect(store.draft.value.body).toBe('');
});

test('an untouched reply closes on Escape without asking', async () => {
  reply(msg, false);
  render(<Composer />);
  fireEvent.keyDown(document, { key: 'Escape' });
  expect(store.composerOpen.value).toBe(false);
  expect(screen.queryByText('Discard this message?')).not.toBeInTheDocument();
});

test('a refused send keeps the composer open and shows the server error', async () => {
  (api.send as unknown as { mockRejectedValueOnce: (e: unknown) => void })
    .mockRejectedValueOnce(new api.ApiError(400, 'Validation error: no recipients'));
  compose();
  render(<Composer />);
  fireEvent.click(screen.getByRole('button', { name: 'Send' }));
  expect(await screen.findByRole('alert')).toHaveTextContent('Validation error: no recipients');
  expect(store.composerOpen.value).toBe(true);
});

describe('editing a message in the Outbox', () => {
  const queued: Message = { ...msg, MID: 'q1', Folder: 'out', From: { Addr: 'N0CALL' }, To: [{ Addr: 'EOC-1' }], Cc: null, P2POnly: true };
  afterEach(() => { store.openMessage.value = null; });

  test('opens the message as it is, titled Edit message', async () => {
    editOutbox(queued);
    render(<Composer />);
    const d = store.draft.value;
    expect(d.to).toEqual(['EOC-1']);
    expect(d.subject).toBe('Shelter status');
    expect(d.body).toBe('All good.\nTwo cots left.');
    expect(d.p2pOnly).toBe(true);
    expect(d.replaces).toBe('q1');
    expect(await screen.findByRole('dialog', { name: 'Edit message' })).toBeInTheDocument();
  });

  test('Send posts the new version, then deletes the original and closes it', async () => {
    store.openMessage.value = queued as never;
    editOutbox(queued);
    render(<Composer />);
    store.draft.value = { ...store.draft.value, body: 'Three cots left.' };
    fireEvent.click(screen.getByRole('button', { name: 'Send' }));
    await waitFor(() => expect(api.remove).toHaveBeenCalledWith(['q1']));
    expect(sent().get('body')).toBe('Three cots left.');
    expect(sent().get('p2ponly')).toBe('on');
    const postedFirst = (api.send as unknown as { mock: { invocationCallOrder: number[] } }).mock.invocationCallOrder[0]!;
    const removedAfter = (api.remove as unknown as { mock: { invocationCallOrder: number[] } }).mock.invocationCallOrder[0]!;
    expect(postedFirst).toBeLessThan(removedAfter);
    await waitFor(() => expect(store.composerOpen.value).toBe(false));
    expect(store.openMessage.value).toBeNull();
  });

  test('a refused post leaves the original in place and the composer open', async () => {
    (api.send as unknown as { mockRejectedValueOnce: (e: unknown) => void })
      .mockRejectedValueOnce(new api.ApiError(400, 'Validation error: no recipients'));
    editOutbox(queued);
    render(<Composer />);
    fireEvent.click(screen.getByRole('button', { name: 'Send' }));
    expect(await screen.findByRole('alert')).toHaveTextContent('Validation error: no recipients');
    expect(api.remove).not.toHaveBeenCalled();
    expect(store.composerOpen.value).toBe(true);
  });

  test('Discard leaves the original alone', async () => {
    editOutbox(queued);
    render(<Composer />);
    store.draft.value = { ...store.draft.value, body: 'Changed my mind.' };
    fireEvent.click(screen.getByRole('button', { name: 'Cancel' }));
    fireEvent.click(await screen.findByRole('button', { name: 'Discard' }));
    expect(store.composerOpen.value).toBe(false);
    expect(api.send).not.toHaveBeenCalled();
    expect(api.remove).not.toHaveBeenCalled();
  });

  test('when the post succeeds but the original cannot be deleted, the toast says why in words', async () => {
    (api.remove as unknown as { mockRejectedValueOnce: (e: unknown) => void })
      .mockRejectedValueOnce(new api.ApiError(207, '{"ok":[],"failed":{"q1":"not found"}}', { ok: [], failed: { q1: 'not found' } }));
    editOutbox(queued);
    render(<Composer />);
    fireEvent.click(screen.getByRole('button', { name: 'Send' }));
    await waitFor(() => expect(toast).toHaveBeenCalledWith(
      'The edit is queued, but the original could not be removed: not found', { kind: 'error' }));
    expect(store.composerOpen.value).toBe(false);
  });

  test('a new message and edit as new replace nothing', () => {
    compose();
    expect(store.draft.value.replaces).toBeNull();
    editAsNew(queued);
    expect(store.draft.value.replaces).toBeNull();
  });
});

describe('drafts', () => {
  const saved = () => (api.saveDraft as unknown as { mock: { calls: [FormData][] } }).mock.calls[0]![0];
  const draftMsg: Message = { ...msg, MID: 'd1', Folder: 'drafts', From: { Addr: 'N0CALL' }, To: [{ Addr: 'EOC-1' }], Cc: null, Subject: '', Body: 'Half a thought', P2POnly: true };
  afterEach(() => { store.openMessage.value = null; });

  test('Save draft posts what was typed as it is, with no placeholder subject or body, and closes', async () => {
    compose();
    render(<Composer />);
    store.draft.value = { ...store.draft.value, body: 'Started a reply' };
    fireEvent.click(screen.getByRole('button', { name: 'Save draft' }));
    await waitFor(() => expect(api.saveDraft).toHaveBeenCalled());
    const f = saved();
    expect(f.get('subject')).toBe('');
    expect(f.get('body')).toBe('Started a reply');
    expect(f.get('to')).toBe('');
    expect(Number.isNaN(Date.parse(String(f.get('date'))))).toBe(false);
    expect(api.send).not.toHaveBeenCalled();
    await waitFor(() => expect(store.composerOpen.value).toBe(false));
    expect(toast).toHaveBeenCalledWith('Draft saved');
  });

  test('Save draft carries attachments and P2P only', async () => {
    compose();
    store.draft.value = { ...store.draft.value, p2pOnly: true, files: [new File(['a'], 'a.txt')] };
    render(<Composer />);
    fireEvent.click(screen.getByRole('button', { name: 'Save draft' }));
    await waitFor(() => expect(api.saveDraft).toHaveBeenCalled());
    expect((saved().getAll('files') as File[]).map((x) => x.name)).toEqual(['a.txt']);
    expect(saved().get('p2ponly')).toBe('on');
  });

  test('closing a typed message offers Save draft beside Discard', async () => {
    compose();
    render(<Composer />);
    store.draft.value = { ...store.draft.value, subject: 'Net check-in' };
    fireEvent.click(screen.getByRole('button', { name: 'Cancel' }));
    expect(await screen.findByText('Discard this message?')).toBeInTheDocument();
    const buttons = screen.getAllByRole('button', { name: 'Save draft' });
    fireEvent.click(buttons[buttons.length - 1]!);
    await waitFor(() => expect(api.saveDraft).toHaveBeenCalled());
    expect(saved().get('subject')).toBe('Net check-in');
    await waitFor(() => expect(store.composerOpen.value).toBe(false));
  });

  test('a refused save keeps the composer open and shows why', async () => {
    (api.saveDraft as unknown as { mockRejectedValueOnce: (e: unknown) => void })
      .mockRejectedValueOnce(new api.ApiError(500, 'disk full'));
    compose();
    render(<Composer />);
    store.draft.value = { ...store.draft.value, body: 'x' };
    fireEvent.click(screen.getByRole('button', { name: 'Save draft' }));
    expect(await screen.findByRole('alert')).toHaveTextContent('disk full');
    expect(store.composerOpen.value).toBe(true);
  });

  test('a draft opens as it was, titled Draft', async () => {
    editDraft(draftMsg);
    render(<Composer />);
    const d = store.draft.value;
    expect(d.to).toEqual(['EOC-1']);
    expect(d.subject).toBe('');
    expect(d.body).toBe('Half a thought');
    expect(d.p2pOnly).toBe(true);
    expect(d.replaces).toBe('d1');
    expect(await screen.findByRole('dialog', { name: 'Draft' })).toBeInTheDocument();
  });

  test('saving a draft again writes the new version, then removes the old one', async () => {
    store.openMessage.value = draftMsg as never;
    editDraft(draftMsg);
    render(<Composer />);
    store.draft.value = { ...store.draft.value, body: 'A whole thought' };
    fireEvent.click(screen.getByRole('button', { name: 'Save draft' }));
    await waitFor(() => expect(api.remove).toHaveBeenCalledWith(['d1']));
    const savedFirst = (api.saveDraft as unknown as { mock: { invocationCallOrder: number[] } }).mock.invocationCallOrder[0]!;
    const removedAfter = (api.remove as unknown as { mock: { invocationCallOrder: number[] } }).mock.invocationCallOrder[0]!;
    expect(savedFirst).toBeLessThan(removedAfter);
    expect(store.openMessage.value).toBeNull();
  });

  test('sending a draft queues it, then removes it from Drafts, so it goes out once', async () => {
    editDraft(draftMsg);
    render(<Composer />);
    store.draft.value = { ...store.draft.value, subject: 'Shelter status' };
    fireEvent.click(screen.getByRole('button', { name: 'Send' }));
    await waitFor(() => expect(api.remove).toHaveBeenCalledWith(['d1']));
    expect(sent().get('subject')).toBe('Shelter status');
    expect(api.saveDraft).not.toHaveBeenCalled();
    await waitFor(() => expect(store.composerOpen.value).toBe(false));
  });

  test('when a sent draft cannot be removed, the toast says the message is queued and the draft stayed', async () => {
    (api.remove as unknown as { mockRejectedValueOnce: (e: unknown) => void })
      .mockRejectedValueOnce(new api.ApiError(404, '{"ok":[],"failed":{"d1":"not found"}}', { ok: [], failed: { d1: 'not found' } }));
    editDraft(draftMsg);
    render(<Composer />);
    fireEvent.click(screen.getByRole('button', { name: 'Send' }));
    await waitFor(() => expect(toast).toHaveBeenCalledWith(
      'The message is queued, but the draft could not be removed: not found', { kind: 'error' }));
  });

  test('discarding changes to a draft leaves the saved draft alone', async () => {
    editDraft(draftMsg);
    render(<Composer />);
    store.draft.value = { ...store.draft.value, body: 'Changed my mind.' };
    fireEvent.click(screen.getByRole('button', { name: 'Cancel' }));
    fireEvent.click(await screen.findByRole('button', { name: 'Discard' }));
    expect(store.composerOpen.value).toBe(false);
    expect(api.saveDraft).not.toHaveBeenCalled();
    expect(api.remove).not.toHaveBeenCalled();
  });
});

describe('minimizing the composer', () => {
  afterEach(() => { store.composerMinimized.value = false; });

  test('Minimize hides the dialog and shows a bar named for the message, with nothing lost', async () => {
    reply(msg, false);
    render(<Composer />);
    store.draft.value = { ...store.draft.value, body: 'Typed so far', files: [new File(['a'], 'a.txt')] };
    fireEvent.click(screen.getByRole('button', { name: 'Minimize' }));
    expect(screen.queryByRole('dialog', { name: 'Reply' })).not.toBeInTheDocument();
    expect(document.querySelector('[aria-modal="true"]')).toBeNull();
    const bar = screen.getByRole('region', { name: 'Minimized message' });
    expect(bar).toHaveTextContent('Re: Shelter status');
    expect(store.composerOpen.value).toBe(true);
    fireEvent.click(screen.getByRole('button', { name: 'Restore Re: Shelter status' }));
    expect(await screen.findByRole('dialog', { name: 'Reply' })).toBeInTheDocument();
    expect(store.draft.value.body).toBe('Typed so far');
    expect(store.draft.value.files.map((f) => f.name)).toEqual(['a.txt']);
    expect(store.draft.value.to).toEqual(['EOC-1']);
  });

  test('a message with no subject shows as New message on the bar', () => {
    compose();
    render(<Composer />);
    fireEvent.click(screen.getByRole('button', { name: 'Minimize' }));
    expect(screen.getByRole('button', { name: 'Restore New message' })).toBeInTheDocument();
  });

  test('closing a typed message from the bar asks first and can save it as a draft', async () => {
    compose();
    render(<Composer />);
    store.draft.value = { ...store.draft.value, subject: 'Net check-in' };
    fireEvent.click(screen.getByRole('button', { name: 'Minimize' }));
    fireEvent.click(screen.getByRole('button', { name: 'Close Net check-in' }));
    expect(await screen.findByText('Discard this message?')).toBeInTheDocument();
    fireEvent.click(screen.getByRole('button', { name: 'Save draft' }));
    await waitFor(() => expect(api.saveDraft).toHaveBeenCalled());
    await waitFor(() => expect(store.composerOpen.value).toBe(false));
    expect(screen.queryByRole('region', { name: 'Minimized message' })).not.toBeInTheDocument();
  });

  test('closing an untouched message from the bar closes it without asking', () => {
    compose();
    render(<Composer />);
    fireEvent.click(screen.getByRole('button', { name: 'Minimize' }));
    fireEvent.click(screen.getByRole('button', { name: 'Close New message' }));
    expect(store.composerOpen.value).toBe(false);
    expect(store.composerMinimized.value).toBe(false);
  });

  test('Reply while a typed message is minimized brings that one back instead of replacing it', async () => {
    compose();
    render(<Composer />);
    store.draft.value = { ...store.draft.value, body: 'Do not lose me' };
    fireEvent.click(screen.getByRole('button', { name: 'Minimize' }));
    reply(msg, false);
    expect(store.composerMinimized.value).toBe(false);
    expect(store.draft.value.body).toBe('Do not lose me');
    expect(toast).toHaveBeenCalledWith('Finish, save or close the message you are writing first.');
  });

  test('an untouched minimized message is simply replaced by a new one', () => {
    compose();
    render(<Composer />);
    fireEvent.click(screen.getByRole('button', { name: 'Minimize' }));
    reply(msg, false);
    expect(store.composerMinimized.value).toBe(false);
    expect(store.draft.value.subject).toBe('Re: Shelter status');
  });

  test('a new composer always opens full size', () => {
    compose();
    render(<Composer />);
    fireEvent.click(screen.getByRole('button', { name: 'Minimize' }));
    fireEvent.click(screen.getByRole('button', { name: 'Close New message' }));
    compose();
    expect(store.composerMinimized.value).toBe(false);
  });
});
