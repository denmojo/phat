import { signal } from '@preact/signals';
import { type Release, checkNewVersion, ignoreVersion, releaseURL, remindLater } from '../../lib/version';
import { Button } from '../../ui/Button';
import { Dialog } from '../../ui/Dialog';
import './VersionDialog.css';

// versionOffer holds a newer release to tell the user about.
export const versionOffer = signal<Release | null>(null);
const dismiss = () => { versionOffer.value = null; };

// offerNewVersion runs the release check once at startup, as the old
// client did, and raises the dialog when there is something newer.
export function offerNewVersion(): void {
  void checkNewVersion().then((r) => { if (r) versionOffer.value = r; });
}

export function VersionDialog() {
  const r = versionOffer.value;
  if (!r) return null;
  const url = releaseURL(r.release_url);
  return (
    <Dialog open title="A new version is available" onClose={dismiss}
      footer={(
        <>
          <Button onClick={() => { ignoreVersion(r.version); dismiss(); }}>Ignore this version</Button>
          <span class="spacer" />
          <Button onClick={() => { remindLater(); dismiss(); }}>Remind me later</Button>
          <Button variant="primary" onClick={() => { window.open(url, '_blank', 'noopener'); dismiss(); }}>Download</Button>
        </>
      )}>
      <div class="dialog-pad">
        <p>{`Version ${r.version} is available.`}</p>
        {r.notice ? (
          <section class="vd-notice" aria-labelledby="vd-notice-label">
            <h3 id="vd-notice-label">Before you upgrade</h3>
            {/* Release notes come from GitHub: shown as a text node, never as HTML. */}
            <div class="vd-notice-text">{r.notice}</div>
          </section>
        ) : null}
        <p><a href={url} target="_blank" rel="noopener">View release details</a></p>
      </div>
    </Dialog>
  );
}
