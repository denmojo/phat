import { useEffect, useState } from 'preact/hooks';
import * as api from '../lib/api';
import { Dialog } from './Dialog';
import './AboutDialog.css';

const REPO = 'https://github.com/denmojo/phat';

const TEXT = [
  'Phat is a Winlink mail client with the mailbox you\'d expect from a modern mail program: folders, labels, stars, search, drag and drop, and a layout that works on a phone as well as a desk.',
  'It began on September 30, 2026 as a fork of Pat, the Winlink client by Martin Hebnes Pedersen, LA5NTA. Phat keeps Pat\'s radio and protocol core and follows its fixes. The web mailbox is Phat\'s own, rebuilt from scratch.',
  'Phat is an independent project. It isn\'t affiliated with Pat, its maintainers or the Winlink Development Team. Please send Phat\'s bugs and ideas to Phat, never to Pat.',
  'Pat is copyright Martin Hebnes Pedersen LA5NTA and its contributors. Phat\'s changes are copyright Dennis Mojado. Both are released under the MIT license.',
  '73, Dennis AD6DM',
];

const LINKS: [string, string][] = [
  ['Source code', REPO],
  ['Report a bug', `${REPO}/issues`],
  ['Changelog', `${REPO}/blob/main/CHANGELOG.md`],
  ['License', `${REPO}/blob/main/LICENSE`],
];

// AboutDialog says what Phat is and which version is running. The version
// comes from the server's status, so a cached page cannot name a release the
// server is not running; until the server answers the Version line is absent.
export function AboutDialog({ open, onClose }: { open: boolean; onClose: () => void }) {
  const [version, setVersion] = useState('');

  useEffect(() => {
    if (!open) return;
    let live = true;
    api.status().then((s) => { if (live && s?.version) setVersion(s.version); }).catch(() => { /* no version line */ });
    return () => { live = false; };
  }, [open]);

  return (
    <Dialog open={open} title="About Phat" onClose={onClose}>
      <div class="about">
        <img class="about-logo" src="/dist/static/phat_logo.svg" alt="" width="72" height="72" />
        <h3 class="about-name">Phat</h3>
        <p class="about-tag">Polished Ham Airmail Tool</p>
        {version && (
          <p class="about-version">
            <span>Version {version}</span>
            <a href={`${REPO}/releases/tag/v${version}`} target="_blank" rel="noopener">What's new in this version</a>
            <a href={`${REPO}/releases`} target="_blank" rel="noopener">All releases</a>
          </p>
        )}
        <div class="about-text">{TEXT.map((t) => <p key={t}>{t}</p>)}</div>
        <p class="about-links">
          {LINKS.map(([name, href]) => <a key={name} href={href} target="_blank" rel="noopener">{name}</a>)}
        </p>
      </div>
    </Dialog>
  );
}
