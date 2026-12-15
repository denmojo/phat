vi.mock('../../../lib/api', async (orig) => ({
  ...(await orig<typeof import('../../../lib/api')>()),
  newReleaseCheck: vi.fn(async () => ({ version: '0.2.0', release_url: 'https://github.com/denmojo/phat/releases/tag/v0.2.0' })),
}));
import { render, screen, fireEvent, waitFor } from '@testing-library/preact';
import { VersionDialog, offerNewVersion, versionOffer } from '../VersionDialog';

const r = { version: '0.2.0', release_url: 'https://github.com/denmojo/phat/releases/tag/v0.2.0' };

beforeEach(() => {
  localStorage.clear();
  versionOffer.value = r;
});

test('offers the release with a link to its notes', () => {
  render(<VersionDialog />);
  expect(screen.getByText('Version 0.2.0 is available.')).toBeInTheDocument();
  expect(screen.getByRole('link', { name: 'View release details' })).toHaveAttribute('href', r.release_url);
});

test('Ignore this version stores it and closes', () => {
  render(<VersionDialog />);
  fireEvent.click(screen.getByRole('button', { name: 'Ignore this version' }));
  expect(localStorage.getItem('pat_ignored_version')).toBe('0.2.0');
  expect(versionOffer.value).toBeNull();
});

test('Remind me later snoozes and closes', () => {
  render(<VersionDialog />);
  fireEvent.click(screen.getByRole('button', { name: 'Remind me later' }));
  expect(Number(localStorage.getItem('pat_version_check_time'))).toBeGreaterThan(0);
  expect(versionOffer.value).toBeNull();
});

const page = 'https://github.com/denmojo/phat/releases';
test.each([
  [r.release_url, r.release_url],
  ['javascript:alert(1)', page],
  ['https://example.invalid/denmojo/phat/releases/tag/v0.2.0', page],
  ['http://github.com/denmojo/phat/releases/tag/v0.2.0', page],
  ['https://github.com/denmojo/phat/releases-other/tag/v0.2.0', page],
  ['https://github.com/denmojo/phat/releases/%2e%2e/issues', page],
])('checks %s for the link and Download', (release_url, expected) => {
  versionOffer.value = { ...r, release_url };
  const open = vi.fn();
  vi.stubGlobal('open', open);
  render(<VersionDialog />);
  expect(screen.getByRole('link')).toHaveAttribute('href', expected);
  fireEvent.click(screen.getByRole('button', { name: 'Download' }));
  expect(open).toHaveBeenCalledWith(expected, '_blank', 'noopener');
  vi.unstubAllGlobals();
});

test('the startup check offers a newer release', async () => {
  sessionStorage.clear();
  versionOffer.value = null;
  offerNewVersion();
  await waitFor(() => expect(versionOffer.value).toEqual(r));
});

test('with no notice the dialog shows no notice section', () => {
  render(<VersionDialog />);
  expect(screen.queryByText('Before you upgrade')).toBeNull();
  expect(document.querySelector('.vd-notice')).toBeNull();
});

test('a notice shows under the version line as text with its line breaks', () => {
  versionOffer.value = { ...r, notice: '- Reopen open forms.\n- Back up first.' };
  render(<VersionDialog />);
  expect(screen.getByRole('heading', { name: 'Before you upgrade' })).toBeInTheDocument();
  const text = document.querySelector('.vd-notice-text') as HTMLElement;
  expect(text.textContent).toBe('- Reopen open forms.\n- Back up first.');
  expect(text.children).toHaveLength(0);
  const version = screen.getByText('Version 0.2.0 is available.');
  expect(version.compareDocumentPosition(text) & Node.DOCUMENT_POSITION_FOLLOWING).toBeTruthy();
});

test('a notice holding HTML and a script is shown as characters and nothing runs', () => {
  const ran = vi.fn();
  (window as unknown as { __ran: () => void }).__ran = ran;
  const notice = '<script>window.__ran()</script><img src=x onerror="window.__ran()"><b>bold</b>';
  versionOffer.value = { ...r, notice };
  render(<VersionDialog />);
  const text = document.querySelector('.vd-notice-text') as HTMLElement;
  expect(text.textContent).toBe(notice);
  expect(text.children).toHaveLength(0);
  expect(document.querySelector('.vd-notice script, .vd-notice img, .vd-notice b')).toBeNull();
  expect(ran).not.toHaveBeenCalled();
});

test('the buttons behave as before when there is a notice', () => {
  versionOffer.value = { ...r, notice: 'Back up first.' };
  render(<VersionDialog />);
  fireEvent.click(screen.getByRole('button', { name: 'Ignore this version' }));
  expect(localStorage.getItem('pat_ignored_version')).toBe('0.2.0');
  expect(versionOffer.value).toBeNull();
});
