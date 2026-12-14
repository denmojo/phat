import { Plus, Trash2 } from 'lucide-preact';
import { Button } from '../../../ui/Button';
import { IconButton } from '../../../ui/IconButton';
import type { FormState, ScheduleRow } from '../configForm';
import {
  type Action, type Builder, type Interval, DAY_NAMES, DEFAULT_BUILDER, HOURS, MODES, TUNED,
  actionToCmd, builderFor, describeJob, formatRun, intervalToCron, nextRuns, scheduleErrors,
} from '../schedule';
import type { Edit } from './General';
import { Field, Section, Select } from './fields';

const WHEN: [Interval['kind'] | 'minutes30', string][] = [
  ['minutes', 'Every 15 minutes'], ['minutes30', 'Every 30 minutes'], ['hourly', 'Every hour'],
  ['hours', 'Every few hours'], ['daily', 'Every day'], ['weekdays', 'On chosen days'],
];
// The week reads Monday first.
const WEEK = [1, 2, 3, 4, 5, 6, 0];

const whenValue = (iv: Interval) => (iv.kind === 'minutes' && iv.every === 30 ? 'minutes30' : iv.kind);
const timeOf = (iv: Interval) => ('time' in iv ? iv.time : '07:00');

function intervalFor(kind: string, prev: Interval): Interval {
  switch (kind) {
    case 'minutes': return { kind: 'minutes', every: 15 };
    case 'minutes30': return { kind: 'minutes', every: 30 };
    case 'hours': return { kind: 'hours', every: prev.kind === 'hours' ? prev.every : 2 };
    case 'daily': return { kind: 'daily', time: timeOf(prev) };
    case 'weekdays': return { kind: 'weekdays', days: prev.kind === 'weekdays' ? prev.days : [1, 2, 3, 4, 5], time: timeOf(prev) };
    default: return { kind: 'hourly' };
  }
}

const aliasNames = (s: FormState) => s.aliases.map((a) => a.name.trim()).filter((n) => n && n !== 'telnet');

// setBuilder stores a builder edit and rewrites the row's cron and command
// from it, so the save always writes what the preview shows.
function setBuilder(r: ScheduleRow, b: Builder) {
  r.builder = b;
  r.expr = intervalToCron(b.interval);
  r.cmd = actionToCmd(b.action);
  delete r.stash;
}

// Schedule runs Phat commands on a cron schedule, such as a connect every
// hour. Each job is built in plain words, or typed raw under Custom.
export function Schedule({ s, edit }: { s: FormState; edit: Edit }) {
  const errors = scheduleErrors(s.schedule);
  const names = aliasNames(s);
  const add = () => edit((d) => { const r: ScheduleRow = { expr: '', cmd: '', builder: null }; setBuilder(r, DEFAULT_BUILDER); d.schedule.push(r); });
  const via = s.connectVia.trim();
  return (
    <Section id="schedule" title="Schedule"
      action={<Button size="sm" onClick={add}><Plus /><span>Add job</span></Button>}>
      <p class="st-hint">Jobs Phat runs on its own, such as checking for mail every hour. Changes take effect after a restart.</p>
      {via && <p class="st-hint">Scheduled connects go through Pat at {via}, never directly; if Pat is down, the job is skipped.</p>}
      {s.schedule.length === 0 && <p class="st-empty">No scheduled jobs.</p>}
      <div class="st-rows">
        {s.schedule.map((r, i) => (
          <Job key={i} n={i + 1} r={r} names={names} error={errors[`schedule-${i}`] ?? ''}
            change={(fn) => edit((d) => { fn(d.schedule[i]!); })}
            remove={() => edit((d) => { d.schedule.splice(i, 1); })} />
        ))}
      </div>
    </Section>
  );
}

type JobProps = { n: number; r: ScheduleRow; names: string[]; error: string; change: (fn: (r: ScheduleRow) => void) => void; remove: () => void };

function Job({ n, r, names, error, change, remove }: JobProps) {
  const toBuilder = () => change((d) => {
    if (d.builder) return;
    const b = builderFor(d.expr.trim(), d.cmd.trim(), [...names, 'telnet']);
    if (b) { setBuilder(d, b); return; }
    const stash = { expr: d.expr, cmd: d.cmd };
    setBuilder(d, DEFAULT_BUILDER);
    d.stash = stash;
  });
  const toCustom = () => change((d) => {
    if (!d.builder) return;
    if (d.stash) { d.expr = d.stash.expr; d.cmd = d.stash.cmd; delete d.stash; }
    d.builder = null;
  });
  const runs = !error && r.expr.trim() ? nextRuns(r.expr.trim(), new Date(), 3) : null;
  return (
    <fieldset class="st-job">
      <legend class="st-job-head">Job {n}</legend>
      <div class="st-job-bar">
        <div class="st-radios" role="radiogroup" aria-label={`Job ${n} editor`}>
          <label class="st-radio"><input type="radio" name={`job-${n}-editor`} checked={!!r.builder} onChange={toBuilder} />Builder</label>
          <label class="st-radio"><input type="radio" name={`job-${n}-editor`} checked={!r.builder} onChange={toCustom} />Custom</label>
        </div>
        <IconButton icon={Trash2} label={`Remove job ${n}`} onClick={remove} />
      </div>
      {r.builder
        ? <BuilderFields b={r.builder} names={names} set={(b) => change((d) => setBuilder(d, b))} />
        : (
          <div class="st-job-fields">
            <Field label="Schedule" value={r.expr} placeholder="0 * * * *"
              hint="Five cron fields (minute, hour, day of month, month, day of week) or a shortcut such as @hourly or @daily."
              onInput={(v) => change((d) => { d.expr = v; })} />
            <Field label="Command" value={r.cmd} placeholder="connect telnet" onInput={(v) => change((d) => { d.cmd = v; })} />
          </div>
        )}
      {r.stash && <p class="st-hint">This job did not fit the builder, so the builder starts it over. Switch back to Custom to get the old job back.</p>}
      <div class="st-preview" aria-live="polite">
        {error
          ? <p class="st-error">{error}</p>
          : r.expr.trim() && r.cmd.trim() && (
            <>
              <p class="st-preview-line">{describeJob(r.expr, r.cmd, [...names, 'telnet'])}</p>
              {runs
                ? <p class="st-hint">Next: {runs.map(formatRun).join(' · ')} <span class="st-faint">(this computer's clock)</span></p>
                : <p class="st-hint">Phat accepts this schedule, but the page cannot preview its run times.</p>}
            </>
          )}
      </div>
    </fieldset>
  );
}

function BuilderFields({ b, names, set }: { b: Builder; names: string[]; set: (b: Builder) => void }) {
  const iv = b.interval;
  const a = b.action;
  const setIv = (interval: Interval) => set({ ...b, interval });
  const setA = (action: Action) => set({ ...b, action });
  const connectOptions: [string, string][] = [...MODES, ...names.map((nm): [string, string] => [`alias:${nm}`, `Saved connection: ${nm}`])];
  const connectValue = a.kind === 'alias' ? `alias:${a.alias}` : a.mode;
  const pickConnect = (v: string) => {
    if (v.startsWith('alias:')) setA({ kind: 'alias', alias: v.slice(6) });
    else {
      const prev = a.kind === 'mode' ? a : { gateway: '', freq: '', axport: '' };
      setA({ kind: 'mode', mode: v as typeof MODES[number][0], gateway: prev.gateway, freq: prev.freq, axport: prev.axport });
    }
  };
  return (
    <div class="st-job-fields">
      <div class="st-job-line">
        <Select label="When" value={whenValue(iv)} options={WHEN} onChange={(v) => setIv(intervalFor(v, iv))} />
        {iv.kind === 'hours' && (
          <Select label="Every" value={String(iv.every)} options={HOURS.map((h): [string, string] => [String(h), `${h} hours`])}
            onChange={(v) => setIv({ ...iv, every: Number(v) })} />
        )}
        {'time' in iv && <Field label="At" type="time" value={iv.time} onInput={(time) => setIv({ ...iv, time })} />}
      </div>
      {iv.kind === 'weekdays' && (
        <div class="st-radios" role="group" aria-label="Days">
          {WEEK.map((d) => {
            const on = iv.days.includes(d);
            return (
              <label class="st-radio" key={d}>
                <input type="checkbox" checked={on} aria-label={DAY_NAMES[d]}
                  onChange={() => setIv({ ...iv, days: on ? iv.days.filter((x) => x !== d) : [...iv.days, d] })} />
                {DAY_NAMES[d]!.slice(0, 3)}
              </label>
            );
          })}
        </div>
      )}
      <div class="st-job-line">
        <Select label="Connect by" value={connectValue} options={connectOptions} onChange={pickConnect} />
        {a.kind === 'mode' && a.mode !== 'telnet' && (
          <Field label="Gateway callsign" value={a.gateway} placeholder="W6SAR-10" onInput={(v) => setA({ ...a, gateway: v.toUpperCase() })} />
        )}
        {a.kind === 'mode' && TUNED.includes(a.mode) && (
          <Field label="Frequency (kHz)" value={a.freq} placeholder="Optional" onInput={(v) => setA({ ...a, freq: v })} />
        )}
        {a.kind === 'mode' && a.mode === 'ax25+linux' && (
          <Field label="AX.25 port" value={a.axport} placeholder="Optional" onInput={(v) => setA({ ...a, axport: v })} />
        )}
      </div>
    </div>
  );
}
