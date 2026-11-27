vi.mock('../../lib/api', async (orig) => ({
  ...(await orig<typeof import('../../lib/api')>()),
  status: vi.fn(),
}));
import { render, screen, fireEvent, waitFor } from '@testing-library/preact';
import * as api from '../../lib/api';
import { AboutDialog } from '../AboutDialog';

const mock = (f: unknown) => f as ReturnType<typeof vi.fn>;
const REPO = 'https://github.com/denmojo/phat';

beforeEach(() => {
  vi.clearAllMocks();
  mock(api.status).mockResolvedValue({ version: '0.1.8' });
});

test('shows the logo, the name and what the name stands for', () => {
  render(<AboutDialog open onClose={() => {}} />);
  const dlg = screen.getByRole('dialog', { name: 'About Phat' });
  expect(dlg.querySelector('img.about-logo')).toHaveAttribute('src', '/dist/static/phat_logo.svg');
  expect(screen.getByRole('heading', { name: 'Phat', level: 3 })).toBeInTheDocument();
  expect(screen.getByText('Polished Ham Airmail Tool')).toBeInTheDocument();
});

test('the version is the one the server reports, with links to its release and to all releases', async () => {
  render(<AboutDialog open onClose={() => {}} />);
  expect(await screen.findByText('Version 0.1.8')).toBeInTheDocument();
  expect(screen.getByRole('link', { name: "What's new in this version" })).toHaveAttribute('href', `${REPO}/releases/tag/v0.1.8`);
  expect(screen.getByRole('link', { name: 'All releases' })).toHaveAttribute('href', `${REPO}/releases`);
});

test('no version line appears until the server has answered', async () => {
  let answer: (v: unknown) => void = () => {};
  mock(api.status).mockReturnValue(new Promise((r) => { answer = r; }));
  render(<AboutDialog open onClose={() => {}} />);
  expect(screen.queryByText(/^Version/)).toBeNull();
  expect(screen.queryByRole('link', { name: 'All releases' })).toBeNull();
  answer({ version: '0.1.8' });
  expect(await screen.findByText('Version 0.1.8')).toBeInTheDocument();
});

test('a server that cannot be reached leaves the version line out', async () => {
  mock(api.status).mockRejectedValue(new Error('down'));
  render(<AboutDialog open onClose={() => {}} />);
  await waitFor(() => expect(api.status).toHaveBeenCalled());
  expect(screen.queryByText(/^Version/)).toBeNull();
  expect(screen.getByRole('link', { name: 'Source code' })).toBeInTheDocument();
});

test('the approved text appears as written, callsign line included', () => {
  render(<AboutDialog open onClose={() => {}} />);
  expect(screen.getByText('Phat is a Winlink mail client with the mailbox you\'d expect from a modern mail program: folders, labels, stars, search, drag and drop, and a layout that works on a phone as well as a desk.')).toBeInTheDocument();
  expect(screen.getByText('It began on September 30, 2026 as a fork of Pat, the Winlink client by Martin Hebnes Pedersen, LA5NTA. Phat keeps Pat\'s radio and protocol core and follows its fixes. The web mailbox is Phat\'s own, rebuilt from scratch.')).toBeInTheDocument();
  expect(screen.getByText('Phat is an independent project. It isn\'t affiliated with Pat, its maintainers or the Winlink Development Team. Please send Phat\'s bugs and ideas to Phat, never to Pat.')).toBeInTheDocument();
  expect(screen.getByText('Pat is copyright Martin Hebnes Pedersen LA5NTA and its contributors. Phat\'s changes are copyright Dennis Mojado. Both are released under the MIT license.')).toBeInTheDocument();
  expect(screen.getByText('73, Dennis AD6DM')).toBeInTheDocument();
});

test('the row of links points at the source, the issue tracker, the changelog and the license', () => {
  render(<AboutDialog open onClose={() => {}} />);
  expect(screen.getByRole('link', { name: 'Source code' })).toHaveAttribute('href', REPO);
  expect(screen.getByRole('link', { name: 'Report a bug' })).toHaveAttribute('href', `${REPO}/issues`);
  expect(screen.getByRole('link', { name: 'Changelog' })).toHaveAttribute('href', `${REPO}/blob/main/CHANGELOG.md`);
  expect(screen.getByRole('link', { name: 'License' })).toHaveAttribute('href', `${REPO}/blob/main/LICENSE`);
  for (const a of screen.getAllByRole('link')) {
    expect(a).toHaveAttribute('target', '_blank');
    expect(a).toHaveAttribute('rel', 'noopener');
  }
});

test('says nothing of how Phat was built or of Winlink approval', () => {
  render(<AboutDialog open onClose={() => {}} />);
  const text = screen.getByRole('dialog').textContent ?? '';
  expect(text).not.toMatch(/\bAI\b|Claude|Anthropic|generated|vibe/i);
  expect(text).not.toMatch(/approv|certif|WDT approval|API key/i);
});

test('Escape and the close button both close it', () => {
  const onClose = vi.fn();
  render(<AboutDialog open onClose={onClose} />);
  fireEvent.keyDown(document, { key: 'Escape' });
  expect(onClose).toHaveBeenCalledTimes(1);
  fireEvent.click(screen.getByRole('button', { name: 'Close' }));
  expect(onClose).toHaveBeenCalledTimes(2);
});

test('closed, it renders nothing and does not ask the server', () => {
  render(<AboutDialog open={false} onClose={() => {}} />);
  expect(screen.queryByRole('dialog')).toBeNull();
  expect(api.status).not.toHaveBeenCalled();
});
