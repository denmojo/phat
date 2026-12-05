import {
  type Action, type Interval, actionFromCmd, actionProblem, actionToCmd, checkCron, describeAction, describeJob,
  intervalFromCron, intervalToCron, intervalProblem, describeInterval, nextRuns, formatRun, builderFor, scheduleErrors,
} from '../schedule';

describe('intervals', () => {
  const cases: [Interval, string, string][] = [
    [{ kind: 'minutes', every: 15 }, '*/15 * * * *', 'Every 15 minutes'],
    [{ kind: 'minutes', every: 30 }, '*/30 * * * *', 'Every 30 minutes'],
    [{ kind: 'hourly' }, '0 * * * *', 'Every hour on the hour'],
    [{ kind: 'hours', every: 3 }, '0 */3 * * *', 'Every 3 hours on the hour'],
    [{ kind: 'daily', time: '06:30' }, '30 6 * * *', 'Every day at 06:30'],
    [{ kind: 'weekdays', days: [1, 3, 5], time: '18:05' }, '5 18 * * 1,3,5', 'Monday, Wednesday and Friday at 18:05'],
    [{ kind: 'weekdays', days: [1, 2, 3, 4, 5], time: '07:00' }, '0 7 * * 1,2,3,4,5', 'Weekdays at 07:00'],
    [{ kind: 'weekdays', days: [0, 6], time: '09:00' }, '0 9 * * 0,6', 'Saturday and Sunday at 09:00'],
    [{ kind: 'weekdays', days: [2], time: '00:00' }, '0 0 * * 2', 'Tuesday at 00:00'],
  ];
  test.each(cases)('%o writes %s and reads back', (iv, cron, words) => {
    expect(intervalToCron(iv)).toBe(cron);
    expect(intervalFromCron(cron)).toEqual(iv);
    expect(describeInterval(iv)).toBe(words);
  });

  test('expressions the builder cannot write stay custom', () => {
    for (const e of ['@hourly', '0 0 * * *  ', '*/5 * * * *', '0 */5 * * *', '15 * * * *', '0 7 1 * *', '00 7 * * *', '0 7 * * 5,1', '0 7 * * 1-5', '* * * * * *']) {
      expect(intervalFromCron(e)).toBeNull();
    }
  });
});

describe('actions', () => {
  const aliases = ['telnet', 'eoc'];
  const cases: [Action, string, string][] = [
    [{ kind: 'mode', mode: 'telnet', gateway: '', freq: '', axport: '' }, 'connect telnet', 'connect by telnet to the Winlink CMS'],
    [{ kind: 'mode', mode: 'ax25+agwpe', gateway: 'W6SAR-10', freq: '', axport: '' }, 'connect ax25+agwpe:///W6SAR-10', 'connect by AX.25 through AGWPE to W6SAR-10'],
    [{ kind: 'mode', mode: 'ax25+linux', gateway: 'W6SAR-10', freq: '', axport: 'wl2k' }, 'connect ax25+linux://wl2k/W6SAR-10', 'connect by AX.25 through the Linux kernel (port wl2k) to W6SAR-10'],
    [{ kind: 'mode', mode: 'ax25+linux', gateway: 'W6SAR-10', freq: '', axport: '' }, 'connect ax25+linux:///W6SAR-10', 'connect by AX.25 through the Linux kernel to W6SAR-10'],
    [{ kind: 'mode', mode: 'ax25+serial-tnc', gateway: 'K6ABC-10', freq: '', axport: '' }, 'connect ax25+serial-tnc:///K6ABC-10', 'connect by AX.25 through a serial TNC to K6ABC-10'],
    [{ kind: 'mode', mode: 'varahf', gateway: 'LA1B', freq: '7102.2', axport: '' }, 'connect varahf:///LA1B?freq=7102.2', 'connect by VARA HF to LA1B on 7102.2 kHz'],
    [{ kind: 'mode', mode: 'varafm', gateway: 'K6ABC-10', freq: '', axport: '' }, 'connect varafm:///K6ABC-10', 'connect by VARA FM to K6ABC-10'],
    [{ kind: 'mode', mode: 'ardop', gateway: 'LA3F', freq: '', axport: '' }, 'connect ardop:///LA3F', 'connect by ARDOP to LA3F'],
    [{ kind: 'mode', mode: 'pactor', gateway: 'LA3F', freq: '3594', axport: '' }, 'connect pactor:///LA3F?freq=3594', 'connect by PACTOR to LA3F on 3594 kHz'],
    [{ kind: 'alias', alias: 'eoc' }, 'connect eoc', 'connect with the saved connection eoc'],
  ];
  test.each(cases)('%o writes %s and reads back', (a, cmd, words) => {
    expect(actionToCmd(a)).toBe(cmd);
    expect(actionFromCmd(cmd, aliases)).toEqual(a);
    expect(describeAction(a)).toBe(words);
  });

  test('commands the builder cannot write stay custom', () => {
    for (const c of ['connect nope', 'connect ardop:///LA3F?freq=3594&bw=500MAX', 'connect ardop://host/LA3F', 'connect ax25+agwpe:///W6SAR-10?freq=145050',
      'connect ax25:///W6SAR-10', 'connect  telnet', 'connect ardop:///LA3F/DIGI', 'connect ardop:///', 'freq ardop:7101', 'connect varahf:///LA1B?freq=abc']) {
      expect(actionFromCmd(c, aliases)).toBeNull();
    }
  });

  test('an incomplete action names what is missing', () => {
    expect(actionProblem({ kind: 'mode', mode: 'ardop', gateway: ' ', freq: '', axport: '' })).toBe('Enter the gateway callsign.');
    expect(actionProblem({ kind: 'mode', mode: 'ardop', gateway: 'LA3F', freq: '7.1.2', axport: '' })).toBe('Enter the frequency in kHz, like 7102.2.');
    expect(actionProblem({ kind: 'mode', mode: 'ardop', gateway: 'LA 3F', freq: '', axport: '' })).toBe('A callsign has no spaces or slashes.');
    expect(actionProblem({ kind: 'alias', alias: '' })).toBe('Pick a saved connection.');
    expect(actionProblem({ kind: 'mode', mode: 'telnet', gateway: '', freq: '', axport: '' })).toBe('');
  });

  test('describeJob puts the schedule and the command in words, raw where it must', () => {
    expect(describeJob('0 7 * * 1', 'connect telnet', ['telnet'])).toBe('Monday at 07:00, connect by telnet to the Winlink CMS');
    expect(describeJob('@hourly', 'connect eoc', ['eoc'])).toBe('Every hour on the hour, connect with the saved connection eoc');
    expect(describeJob('0 9 * dec mon-fri', 'freq ardop:7101', [])).toBe('On the schedule 0 9 * dec mon-fri, run freq ardop:7101');
  });

  test('an interval with no weekdays or a bad time is a problem', () => {
    expect(intervalProblem({ kind: 'weekdays', days: [], time: '07:00' })).toBe('Pick at least one day.');
    expect(intervalProblem({ kind: 'daily', time: '' })).toBe('Enter a time.');
    expect(intervalProblem({ kind: 'hourly' })).toBe('');
  });
});

describe('cron check and next runs', () => {
  // A Wednesday, 10:07 local time.
  const from = new Date(2026, 10, 25, 10, 7, 30);
  const fmt = (ds: Date[] | null) => ds?.map(formatRun);

  test('builder expressions', () => {
    expect(fmt(nextRuns('*/15 * * * *', from, 3))).toEqual(['Wed 25 Nov 10:15', 'Wed 25 Nov 10:30', 'Wed 25 Nov 10:45']);
    expect(fmt(nextRuns('0 */3 * * *', from, 3))).toEqual(['Wed 25 Nov 12:00', 'Wed 25 Nov 15:00', 'Wed 25 Nov 18:00']);
    expect(fmt(nextRuns('5 18 * * 1,3,5', from, 3))).toEqual(['Wed 25 Nov 18:05', 'Fri 27 Nov 18:05', 'Mon 30 Nov 18:05']);
    expect(fmt(nextRuns('30 6 * * *', from, 1))).toEqual(['Thu 26 Nov 06:30']);
  });

  test('custom syntax gronx reads', () => {
    expect(fmt(nextRuns('@daily', from, 1))).toEqual(['Thu 26 Nov 00:00']);
    expect(fmt(nextRuns('@30minutes', from, 2))).toEqual(['Wed 25 Nov 10:30', 'Wed 25 Nov 11:00']);
    expect(fmt(nextRuns('0 9 * dec mon-fri', from, 1))).toEqual(['Tue 1 Dec 09:00']);
    expect(fmt(nextRuns('0 12 29 2 *', from, 1))).toEqual(['Tue 29 Feb 12:00']);
    expect(fmt(nextRuns('10-20/5 10 * * *', from, 3))).toEqual(['Wed 25 Nov 10:10', 'Wed 25 Nov 10:15', 'Wed 25 Nov 10:20']);
    expect(fmt(nextRuns('0 0 * * 7', from, 1))).toEqual(['Sun 29 Nov 00:00']);
    // Day of month and day of week both set: either one matches, as gronx reads it.
    expect(fmt(nextRuns('0 0 1 * 5', from, 2))).toEqual(['Fri 27 Nov 00:00', 'Tue 1 Dec 00:00']);
    // A stepped day of week intersects instead.
    expect(fmt(nextRuns('0 0 1-7 * */7', from, 1))).toEqual(['Sun 6 Dec 00:00']);
  });

  test('valid syntax with no preview', () => {
    for (const e of ['0 0 L * *', '0 0 * * 5L', '0 0 * * 1#2', '0 0 15W * *', '*/10 * * * * *', '0 0 0 1 1 * 2027']) {
      expect(checkCron(e)).toEqual({ error: '', preview: false });
      expect(nextRuns(e, from, 3)).toBeNull();
    }
  });

  test('errors', () => {
    expect(checkCron('').error).toBe('Enter a schedule.');
    expect(checkCron('@every 1h').error).toBe('Phat does not know @every 1h. Try @hourly, @daily, or five fields like 0 * * * *.');
    expect(checkCron('* * *').error).toBe('A schedule has five fields: minute, hour, day of month, month and day of week.');
    expect(checkCron('60 * * * *').error).toBe('The minute field takes 0 to 59.');
    expect(checkCron('0 24 * * *').error).toBe('The hour field takes 0 to 23.');
    expect(checkCron('0 0 0 * *').error).toBe('The day of month field takes 1 to 31.');
    expect(checkCron('0 0 * 13 *').error).toBe('The month field takes 1 to 12.');
    expect(checkCron('0 0 * * 8').error).toBe('The day of week field takes 0 to 7.');
    expect(checkCron('*/0 * * * *').error).toBe('The minute field has a step of 0.');
    expect(checkCron('x * * * *').error).toBe('The minute field does not read as cron: x.');
    expect(checkCron('5-1 * * * *').error).toBe('The minute field has a range that runs backwards: 5-1.');
    expect(checkCron('0 0 31 2 *')).toEqual({ error: 'That date never comes, so the job would never run.', preview: false });
  });
});

describe('rows', () => {
  test('builderFor reads a row the builder can show, else null', () => {
    expect(builderFor('0 * * * *', 'connect eoc', ['eoc'])).toEqual({ interval: { kind: 'hourly' }, action: { kind: 'alias', alias: 'eoc' } });
    expect(builderFor('@hourly', 'connect telnet', [])).toBeNull();
    expect(builderFor('0 * * * *', 'connect eoc', [])).toBeNull();
  });

  test('scheduleErrors flags bad rows and duplicate schedules', () => {
    const rows = [
      { expr: '0 * * * *', cmd: 'connect telnet', builder: null },
      { expr: '0 * * * *', cmd: 'connect eoc', builder: null },
      { expr: '61 * * * *', cmd: 'connect telnet', builder: null },
      { expr: '5 * * * *', cmd: '', builder: null },
      { expr: '', cmd: '', builder: null },
      { expr: '0 7 * * *', cmd: '', builder: { interval: { kind: 'daily', time: '07:00' } as Interval, action: { kind: 'mode', mode: 'ardop', gateway: '', freq: '', axport: '' } as Action } },
    ];
    expect(scheduleErrors(rows)).toEqual({
      'schedule-1': 'Job 1 already runs on this schedule. Pick another time; only one job can use a schedule.',
      'schedule-2': 'The minute field takes 0 to 59.',
      'schedule-3': 'Enter the command to run.',
      'schedule-5': 'Enter the gateway callsign.',
    });
  });
});
