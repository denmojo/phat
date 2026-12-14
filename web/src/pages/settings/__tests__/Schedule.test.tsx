vi.mock('../../../lib/api', async (orig) => ({
  ...(await orig<typeof import('../../../lib/api')>()),
  config: vi.fn(),
  saveConfig: vi.fn(async () => ''),
  reload: vi.fn(async () => ''),
  status: vi.fn(async () => ({})),
  registration: vi.fn(async () => ({ exists: true })),
}));
import { render, screen, fireEvent, waitFor, within } from '@testing-library/preact';
import * as api from '../../../lib/api';
import { App } from '../App';
import { change } from '../../../test/events';

const mock = (f: unknown) => f as ReturnType<typeof vi.fn>;
const base = (schedule: Record<string, string> | null = null) => ({
  mycall: 'N0CALL', secure_login_password: '', auxiliary_addresses: null, locator: 'FN31', auto_download_size_limit: -1,
  ui: { appearance: '' }, connect_aliases: { telnet: 'telnet://{mycall}:CMSTelnet@cms.winlink.org:8772/wl2k', eoc: 'ardop:///EOC-1?freq=7102.2' },
  listen: ['telnet'], hamlib_rigs: null,
  ax25: { engine: 'agwpe', rig: '', beacon: { every: 0, message: '', destination: '' } }, ax25_linux: { port: 'wl2k' },
  agwpe: { addr: 'localhost:8000', radio_port: 0 }, 'serial-tnc': { path: '', serial_baud: 9600, hbaud: 1200, type: '' },
  ardop: { addr: '', arq_bandwidth: { Forced: false, Max: 0 }, connect_requests: 10, rig: '', ptt_ctrl: false, beacon_interval: 0, cwid_enabled: false },
  pactor: { path: '', baudrate: 57600, rig: '', custom_init_script: '' }, telnet: { listen_addr: ':8774', password: '' },
  varahf: { addr: 'localhost:8300', rig: '', ptt_ctrl: false }, varafm: { addr: 'localhost:8300', rig: '', ptt_ctrl: false },
  gpsd: { enable_http: false, allow_forms: false, use_server_time: false, update_locator: false, addr: 'localhost:2947' },
  schedule,
});

const job = (n: number) => screen.getByRole('group', { name: `Job ${n}` });
const save = () => fireEvent.click(screen.getByRole('button', { name: 'Save' }));

beforeEach(() => {
  vi.clearAllMocks();
  history.replaceState(null, '', '/ui/config');
});

test('a new job is built in words and saves as the cron and command the scheduler reads', async () => {
  mock(api.config).mockResolvedValue(base());
  render(<App />);
  await screen.findByLabelText(/Callsign/);
  fireEvent.click(screen.getByRole('button', { name: /Add job/ }));
  const j = job(1);
  expect(within(j).getByText('Every hour on the hour, connect by telnet to the Winlink CMS')).toBeInTheDocument();
  expect(within(j).getByText(/^Next: /)).toBeInTheDocument();

  change(within(j).getByLabelText('When'), 'weekdays');
  fireEvent.input(within(j).getByLabelText('At'), { target: { value: '18:05' } });
  fireEvent.click(within(j).getByLabelText('Tuesday'));
  fireEvent.click(within(j).getByLabelText('Thursday'));
  change(within(j).getByLabelText('Connect by'), 'ax25+agwpe');
  expect(within(j).queryByLabelText('Frequency (kHz)')).toBeNull();
  fireEvent.input(within(j).getByLabelText('Gateway callsign'), { target: { value: 'w6sar-10' } });
  expect(within(j).getByText('Monday, Wednesday and Friday at 18:05, connect by AX.25 through AGWPE to W6SAR-10')).toBeInTheDocument();

  save();
  await waitFor(() => expect(api.saveConfig).toHaveBeenCalledWith(base({ '5 18 * * 1,3,5': 'connect ax25+agwpe:///W6SAR-10' })));
});

test('an HF mode asks for a frequency, and a saved connection can be picked instead', async () => {
  mock(api.config).mockResolvedValue(base());
  render(<App />);
  await screen.findByLabelText(/Callsign/);
  fireEvent.click(screen.getByRole('button', { name: /Add job/ }));
  const j = job(1);
  change(within(j).getByLabelText('When'), 'hours');
  change(within(j).getByLabelText('Every'), '6');
  change(within(j).getByLabelText('Connect by'), 'varahf');
  fireEvent.input(within(j).getByLabelText('Gateway callsign'), { target: { value: 'LA1B' } });
  fireEvent.input(within(j).getByLabelText('Frequency (kHz)'), { target: { value: '7102.2' } });
  expect(within(j).getByText('Every 6 hours on the hour, connect by VARA HF to LA1B on 7102.2 kHz')).toBeInTheDocument();
  const options = within(within(j).getByLabelText('Connect by') as HTMLElement).getAllByRole('option').map((o) => o.textContent);
  expect(options).toContain('Saved connection: eoc');
  expect(options).not.toContain('Saved connection: telnet');
  change(within(j).getByLabelText('Connect by'), 'alias:eoc');
  expect(within(j).queryByLabelText('Gateway callsign')).toBeNull();
  save();
  await waitFor(() => expect(api.saveConfig).toHaveBeenCalledWith(base({ '0 */6 * * *': 'connect eoc' })));
});

test('a job missing its gateway, or two jobs on one schedule, block the save', async () => {
  mock(api.config).mockResolvedValue(base({ '0 * * * *': 'connect telnet' }));
  render(<App />);
  await screen.findByLabelText(/Callsign/);
  fireEvent.click(screen.getByRole('button', { name: /Add job/ }));
  expect(within(job(2)).getByText(/Job 1 already runs on this schedule/)).toBeInTheDocument();
  change(within(job(2)).getByLabelText('Connect by'), 'ardop');
  change(within(job(2)).getByLabelText('When'), 'minutes30');
  expect(within(job(2)).getByText('Enter the gateway callsign.')).toBeInTheDocument();
  save();
  expect(await screen.findByText('Fix the marked fields first.')).toBeInTheDocument();
  expect(api.saveConfig).not.toHaveBeenCalled();
});

test('a job the builder cannot write opens in Custom, says what is wrong, and survives a trip through the builder', async () => {
  mock(api.config).mockResolvedValue(base({ '@every 1h': 'connect telnet' }));
  render(<App />);
  await screen.findByLabelText(/Callsign/);
  const j = job(1);
  expect((within(j).getByLabelText('Custom') as HTMLInputElement).checked).toBe(true);
  expect(within(j).getByText('Phat does not know @every 1h. Try @hourly, @daily, or five fields like 0 * * * *.')).toBeInTheDocument();

  fireEvent.click(within(j).getByLabelText('Builder'));
  expect(within(j).getByText(/did not fit the builder/)).toBeInTheDocument();
  fireEvent.click(within(j).getByLabelText('Custom'));
  expect((within(j).getByLabelText('Schedule') as HTMLInputElement).value).toBe('@every 1h');

  fireEvent.input(within(j).getByLabelText('Schedule'), { target: { value: '@hourly' } });
  expect(within(j).getByText('Every hour on the hour, connect by telnet to the Winlink CMS')).toBeInTheDocument();
  fireEvent.input(within(j).getByLabelText('Schedule'), { target: { value: '0 0 * * 5L' } });
  expect(within(j).getByText('Phat accepts this schedule, but the page cannot preview its run times.')).toBeInTheDocument();
  save();
  await waitFor(() => expect(api.saveConfig).toHaveBeenCalledWith(base({ '0 0 * * 5L': 'connect telnet' })));
});

test('an untouched schedule saves back exactly as it was read', async () => {
  const sched = { '30 6 * * 1,3,5': 'connect ardop:///LA3F?freq=3594', '0 9 * dec mon-fri': 'connect eoc' };
  mock(api.config).mockResolvedValue(base(sched));
  render(<App />);
  await screen.findByLabelText(/Callsign/);
  expect((within(job(1)).getByLabelText('Builder') as HTMLInputElement).checked).toBe(true);
  expect((within(job(2)).getByLabelText('Custom') as HTMLInputElement).checked).toBe(true);
  expect(within(job(2)).getByText('On the schedule 0 9 * dec mon-fri, connect with the saved connection eoc')).toBeInTheDocument();
  fireEvent.input(screen.getByLabelText(/Maidenhead locator/), { target: { value: 'FN31pr' } });
  save();
  await waitFor(() => expect(api.saveConfig).toHaveBeenCalledWith({ ...base(sched), locator: 'FN31pr' }));
});

test('with connect_via set, the section says scheduled connects go through Pat', async () => {
  mock(api.config).mockResolvedValue({ ...base(), connect_via: 'http://localhost:8080' });
  render(<App />);
  await screen.findByLabelText(/Callsign/);
  expect(screen.getByText(/Scheduled connects go through Pat at http:\/\/localhost:8080, never directly/)).toBeTruthy();
});

test('with connect_via empty, the section says nothing about Pat', async () => {
  mock(api.config).mockResolvedValue(base());
  render(<App />);
  await screen.findByLabelText(/Callsign/);
  expect(screen.queryByText(/Scheduled connects go through Pat/)).toBeNull();
});
