// schedule turns a scheduled job, a cron expression plus the command the
// scheduler runs, into plain words and back. The builder writes only shapes
// it can read back unchanged, so a job saved from the builder reopens in it,
// and anything else stays in the raw Custom boxes. The cron reader mirrors
// gronx, the library cli/schedule.go uses, closely enough to preview the next
// runs; where it cannot be sure it says so rather than guess.
import { build, parse } from '../../lib/connectUrl';

export type Interval =
  | { kind: 'minutes'; every: 15 | 30 }
  | { kind: 'hourly' }
  | { kind: 'hours'; every: number }
  | { kind: 'daily'; time: string }
  | { kind: 'weekdays'; days: number[]; time: string };

export type Mode = 'telnet' | 'ax25+agwpe' | 'ax25+linux' | 'ax25+serial-tnc' | 'varahf' | 'varafm' | 'ardop' | 'pactor';

export type Action =
  | { kind: 'alias'; alias: string }
  | { kind: 'mode'; mode: Mode; gateway: string; freq: string; axport: string };

export type Builder = { interval: Interval; action: Action };

export const MODES: [Mode, string][] = [
  ['telnet', 'Telnet'], ['ax25+agwpe', 'AX.25 through AGWPE'], ['ax25+linux', 'AX.25 through the Linux kernel'],
  ['ax25+serial-tnc', 'AX.25 through a serial TNC'], ['varahf', 'VARA HF'], ['varafm', 'VARA FM'], ['ardop', 'ARDOP'], ['pactor', 'PACTOR'],
];
// The HF modes tune the rig before dialing, so they take a frequency.
export const TUNED: Mode[] = ['varahf', 'ardop', 'pactor'];
export const HOURS = [2, 3, 4, 6, 8, 12];
export const DAY_NAMES = ['Sunday', 'Monday', 'Tuesday', 'Wednesday', 'Thursday', 'Friday', 'Saturday'];

export const DEFAULT_BUILDER: Builder = { interval: { kind: 'hourly' }, action: { kind: 'mode', mode: 'telnet', gateway: '', freq: '', axport: '' } };

// ---- intervals ----

const hm = (time: string) => { const [h, m] = time.split(':').map(Number); return [h ?? 0, m ?? 0] as const; };
const pad = (n: number) => String(n).padStart(2, '0');

export function intervalToCron(iv: Interval): string {
  switch (iv.kind) {
    case 'minutes': return `*/${iv.every} * * * *`;
    case 'hourly': return '0 * * * *';
    case 'hours': return `0 */${iv.every} * * *`;
    case 'daily': { const [h, m] = hm(iv.time); return `${m} ${h} * * *`; }
    case 'weekdays': { const [h, m] = hm(iv.time); return `${m} ${h} * * ${[...iv.days].sort((a, b) => a - b).join(',')}`; }
  }
}

// intervalFromCron reads only the exact text intervalToCron writes.
export function intervalFromCron(expr: string): Interval | null {
  let iv: Interval | null = null;
  let m: RegExpExecArray | null;
  if ((m = /^\*\/(15|30) \* \* \* \*$/.exec(expr))) iv = { kind: 'minutes', every: Number(m[1]) as 15 | 30 };
  else if (expr === '0 * * * *') iv = { kind: 'hourly' };
  else if ((m = /^0 \*\/(\d+) \* \* \*$/.exec(expr)) && HOURS.includes(Number(m[1]))) iv = { kind: 'hours', every: Number(m[1]) };
  else if ((m = /^(\d+) (\d+) \* \* \*$/.exec(expr))) iv = { kind: 'daily', time: `${pad(Number(m[2]))}:${pad(Number(m[1]))}` };
  else if ((m = /^(\d+) (\d+) \* \* ([0-6](?:,[0-6])*)$/.exec(expr))) {
    iv = { kind: 'weekdays', days: m[3]!.split(',').map(Number), time: `${pad(Number(m[2]))}:${pad(Number(m[1]))}` };
  }
  if (!iv || ('time' in iv && !validTime(iv.time))) return null;
  return intervalToCron(iv) === expr ? iv : null;
}

const validTime = (t: string) => { const m = /^(\d\d):(\d\d)$/.exec(t); return !!m && Number(m[1]) < 24 && Number(m[2]) < 60; };

export function intervalProblem(iv: Interval): string {
  if ('time' in iv && !validTime(iv.time)) return 'Enter a time.';
  if (iv.kind === 'weekdays' && iv.days.length === 0) return 'Pick at least one day.';
  return '';
}

function listWords(xs: string[]): string {
  return xs.length < 2 ? (xs[0] ?? '') : `${xs.slice(0, -1).join(', ')} and ${xs[xs.length - 1]}`;
}

export function describeInterval(iv: Interval): string {
  switch (iv.kind) {
    case 'minutes': return `Every ${iv.every} minutes`;
    case 'hourly': return 'Every hour on the hour';
    case 'hours': return `Every ${iv.every} hours on the hour`;
    case 'daily': return `Every day at ${iv.time}`;
    case 'weekdays': {
      const days = [...iv.days].sort((a, b) => a - b);
      if (days.join() === '1,2,3,4,5') return `Weekdays at ${iv.time}`;
      // The week reads Monday first, so Sunday goes last.
      const order = [...days.filter((d) => d !== 0), ...days.filter((d) => d === 0)];
      return `${listWords(order.map((d) => DAY_NAMES[d]!))} at ${iv.time}`;
    }
  }
}

// ---- actions ----

const GATEWAY = /^[A-Za-z0-9-]+$/;
const FREQ = /^\d+(\.\d+)?$/;

export function actionToCmd(a: Action): string {
  if (a.kind === 'alias') return `connect ${a.alias}`;
  if (a.mode === 'telnet') return 'connect telnet';
  const url = build({
    transport: a.mode, addr: a.mode === 'ax25+linux' ? a.axport.trim() : '', target: a.gateway.trim(),
    freq: TUNED.includes(a.mode) ? a.freq.trim() : '', bw: '', radioOnly: false, connectRequests: '', extra: new URLSearchParams(),
  });
  return `connect ${url}`;
}

// actionFromCmd reads only the exact text actionToCmd writes. telnet is
// always an alias (Phat adds it at load), and the builder shows it as the
// Telnet mode.
export function actionFromCmd(cmd: string, aliases: string[]): Action | null {
  const m = /^connect (\S+)$/.exec(cmd);
  if (!m) return null;
  const arg = m[1]!;
  let a: Action | null = null;
  if (arg === 'telnet') a = { kind: 'mode', mode: 'telnet', gateway: '', freq: '', axport: '' };
  else if (!arg.includes('://')) a = aliases.includes(arg) ? { kind: 'alias', alias: arg } : null;
  else {
    const p = parse(arg);
    const mode = MODES.find(([v]) => v === p.transport && v !== 'telnet')?.[0];
    if (!mode || !GATEWAY.test(p.target) || (p.freq && !FREQ.test(p.freq))) return null;
    a = { kind: 'mode', mode, gateway: p.target, freq: p.freq, axport: mode === 'ax25+linux' ? p.addr : '' };
  }
  return a && actionToCmd(a) === cmd ? a : null;
}

export function actionProblem(a: Action): string {
  if (a.kind === 'alias') return a.alias ? '' : 'Pick a saved connection.';
  if (a.mode === 'telnet') return '';
  const g = a.gateway.trim();
  if (!g) return 'Enter the gateway callsign.';
  if (!GATEWAY.test(g)) return 'A callsign has no spaces or slashes.';
  if (TUNED.includes(a.mode) && a.freq.trim() && !FREQ.test(a.freq.trim())) return 'Enter the frequency in kHz, like 7102.2.';
  if (a.mode === 'ax25+linux' && /[\s/]/.test(a.axport.trim())) return 'A port name has no spaces or slashes.';
  return '';
}

export function describeAction(a: Action): string {
  if (a.kind === 'alias') return `connect with the saved connection ${a.alias}`;
  const g = a.gateway.trim();
  const on = TUNED.includes(a.mode) && a.freq.trim() ? ` on ${a.freq.trim()} kHz` : '';
  switch (a.mode) {
    case 'telnet': return 'connect by telnet to the Winlink CMS';
    case 'ax25+agwpe': return `connect by AX.25 through AGWPE to ${g}`;
    case 'ax25+linux': return `connect by AX.25 through the Linux kernel${a.axport.trim() ? ` (port ${a.axport.trim()})` : ''} to ${g}`;
    case 'ax25+serial-tnc': return `connect by AX.25 through a serial TNC to ${g}`;
    case 'varahf': return `connect by VARA HF to ${g}${on}`;
    case 'varafm': return `connect by VARA FM to ${g}`;
    case 'ardop': return `connect by ARDOP to ${g}${on}`;
    case 'pactor': return `connect by PACTOR to ${g}${on}`;
  }
}

// ---- jobs ----

export function builderFor(expr: string, cmd: string, aliases: string[]): Builder | null {
  const interval = intervalFromCron(expr);
  const action = actionFromCmd(cmd, aliases);
  return interval && action ? { interval, action } : null;
}

export function describeJob(expr: string, cmd: string, aliases: string[]): string {
  const e = expr.trim();
  const iv = intervalFromCron(MACROS[e.toLowerCase()] ?? e);
  const a = actionFromCmd(cmd.trim(), aliases);
  return `${iv ? describeInterval(iv) : `On the schedule ${e}`}, ${a ? describeAction(a) : `run ${cmd.trim()}`}`;
}

type Row = { expr: string; cmd: string; builder: Builder | null };

// scheduleErrors checks the rows the save would write. config.json keys
// jobs by their schedule, so two jobs on one schedule would lose one.
export function scheduleErrors(rows: Row[]): Record<string, string> {
  const e: Record<string, string> = {};
  const seen = new Map<string, number>();
  rows.forEach((r, i) => {
    const key = `schedule-${i}`;
    const expr = r.expr.trim();
    const cmd = r.cmd.trim();
    if (r.builder) {
      const p = intervalProblem(r.builder.interval) || actionProblem(r.builder.action);
      if (p) { e[key] = p; return; }
    } else {
      if (!expr && !cmd) return;
      const c = checkCron(expr);
      if (c.error) { e[key] = c.error; return; }
      if (!cmd) { e[key] = 'Enter the command to run.'; return; }
    }
    const first = seen.get(expr);
    if (first !== undefined) e[key] = `Job ${first + 1} already runs on this schedule. Pick another time; only one job can use a schedule.`;
    else seen.set(expr, i);
  });
  return e;
}

// ---- cron reading, after gronx ----

const MACROS: Record<string, string> = {
  '@yearly': '0 0 1 1 *', '@annually': '0 0 1 1 *', '@monthly': '0 0 1 * *', '@weekly': '0 0 * * 0', '@daily': '0 0 * * *',
  '@hourly': '0 * * * *', '@always': '* * * * *', '@5minutes': '*/5 * * * *', '@10minutes': '*/10 * * * *',
  '@15minutes': '*/15 * * * *', '@30minutes': '0,30 * * * *', '@everysecond': '* * * * * *',
};
const NAMES: Record<string, string> = {
  SUN: '0', MON: '1', TUE: '2', WED: '3', THU: '4', FRI: '5', SAT: '6',
  JAN: '1', FEB: '2', MAR: '3', APR: '4', MAY: '5', JUN: '6', JUL: '7', AUG: '8', SEP: '9', OCT: '10', NOV: '11', DEC: '12',
};
const FIELDS: [string, number, number][] = [['minute', 0, 59], ['hour', 0, 23], ['day of month', 1, 31], ['month', 1, 12], ['day of week', 0, 7]];

type Spec = { sets: Set<number>[]; dom: string; dow: string };

class CronError extends Error {}

function field(raw: string, typed: string, [name, lo, hi]: [string, number, number]): Set<number> {
  const out = new Set<number>();
  const int = (s: string) => {
    if (!/^\d+$/.test(s)) throw new CronError(`The ${name} field does not read as cron: ${typed}.`);
    const n = Number(s);
    if (n < lo || n > hi) throw new CronError(`The ${name} field takes ${lo} to ${hi}.`);
    return n;
  };
  for (const part of raw.split(',')) {
    const [range, stepS] = part.split('/') as [string, string | undefined];
    let step = 1;
    if (stepS !== undefined) {
      if (!/^\d+$/.test(stepS)) throw new CronError(`The ${name} field does not read as cron: ${typed}.`);
      step = Number(stepS);
      if (step === 0) throw new CronError(`The ${name} field has a step of 0.`);
    }
    let a: number, b: number;
    if (range === '*' || range === '?') { a = lo; b = hi; }
    else if (range.includes('-')) {
      const [x, y] = range.split('-') as [string, string];
      a = int(x); b = int(y);
      if (a > b) throw new CronError(`The ${name} field has a range that runs backwards: ${typed}.`);
    } else { a = int(range); b = stepS !== undefined ? hi : a; }
    for (let v = a; v <= b; v += step) out.add(name === 'day of week' && v === 7 ? 0 : v);
  }
  return out;
}

type Read = { error: string; preview: false } | { error: ''; preview: true; spec: Spec };

function read(expr: string): Read {
  const e = expr.trim();
  if (!e) return { error: 'Enter a schedule.', preview: false };
  let text = e;
  if (e.startsWith('@')) {
    const m = MACROS[e.toLowerCase()];
    if (!m) return { error: `Phat does not know ${e}. Try @hourly, @daily, or five fields like 0 * * * *.`, preview: false };
    text = m;
  }
  const typed = text.split(/\s+/);
  const segs = typed.map((s) => s.toUpperCase()).map((s) => s.replace(/[A-Z]{3}/g, (w) => NAMES[w] ?? w));
  if (segs.length < 5 || segs.length > 7) return { error: 'A schedule has five fields: minute, hour, day of month, month and day of week.', preview: false };
  if (segs.length > 5 || segs.some((s) => /[LW#]/.test(s))) return { error: '', preview: false };
  try {
    const sets = segs.map((s, i) => field(s, typed[i]!, FIELDS[i]!));
    return { error: '', preview: true, spec: { sets, dom: segs[2]!, dow: segs[4]! } };
  } catch (err) {
    if (err instanceof CronError) return { error: err.message, preview: false };
    throw err;
  }
}

function dayDue(spec: Spec, d: Date): boolean {
  const [, , doms, , dows] = spec.sets as [Set<number>, Set<number>, Set<number>, Set<number>, Set<number>];
  const domOk = doms.has(d.getDate());
  const dowOk = dows.has(d.getDay());
  if (spec.dow === '*' || spec.dow === '?') return domOk;
  // gronx intersects when either side is open or the weekday is stepped,
  // and otherwise lets either one match.
  if (spec.dow.startsWith('*/') || spec.dom.startsWith('*') || spec.dom === '?') return domOk && dowOk;
  return domOk || dowOk;
}

// Eight years covers a Feb 29 job even across a skipped leap year.
const HORIZON_DAYS = 8 * 366;

function next(spec: Spec, from: Date, n: number): Date[] {
  const [mins, hours, , months] = spec.sets as [Set<number>, Set<number>, Set<number>, Set<number>];
  const out: Date[] = [];
  const t = new Date(from);
  t.setSeconds(0, 0);
  t.setMinutes(t.getMinutes() + 1);
  const end = from.getTime() + HORIZON_DAYS * 86400000;
  while (out.length < n && t.getTime() <= end) {
    if (!months.has(t.getMonth() + 1)) { t.setMonth(t.getMonth() + 1, 1); t.setHours(0, 0, 0, 0); continue; }
    if (!dayDue(spec, t)) { t.setDate(t.getDate() + 1); t.setHours(0, 0, 0, 0); continue; }
    if (!hours.has(t.getHours())) { t.setHours(t.getHours() + 1, 0, 0, 0); continue; }
    if (!mins.has(t.getMinutes())) { t.setMinutes(t.getMinutes() + 1, 0, 0); continue; }
    out.push(new Date(t));
    t.setMinutes(t.getMinutes() + 1, 0, 0);
  }
  return out;
}

// checkCron says whether the scheduler would take the expression and
// whether the page can preview its runs.
export function checkCron(expr: string, now = new Date()): { error: string; preview: boolean } {
  const r = read(expr);
  if (r.error || !r.preview) return { error: r.error, preview: false };
  if (next(r.spec, now, 1).length === 0) return { error: 'That date never comes, so the job would never run.', preview: false };
  return { error: '', preview: true };
}

export function nextRuns(expr: string, from: Date, n: number): Date[] | null {
  const r = read(expr);
  if (r.error || !r.preview) return null;
  return next(r.spec, from, n);
}

const WD = ['Sun', 'Mon', 'Tue', 'Wed', 'Thu', 'Fri', 'Sat'];
const MO = ['Jan', 'Feb', 'Mar', 'Apr', 'May', 'Jun', 'Jul', 'Aug', 'Sep', 'Oct', 'Nov', 'Dec'];
export function formatRun(d: Date): string {
  return `${WD[d.getDay()]} ${d.getDate()} ${MO[d.getMonth()]} ${pad(d.getHours())}:${pad(d.getMinutes())}`;
}
