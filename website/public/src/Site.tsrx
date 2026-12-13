import { track } from 'ripple';
import { release, source, archive, checksum, distributionPath, contractPath, agentBrief } from './release';
import { recordRoom } from './media';
import { RoomMark, ThresholdArrow } from './Glyph.tsrx';
import { ConnectionStudy } from './Connection.tsrx';

const pages = [{path:'/',label:'Room'}, {path:'/install',label:'Connect'}, {path:'/protocol',label:'Protocol'}, {path:'/privacy',label:'Privacy'}];

function Home() @{
  <main id="content" tabindex="-1" class="opening-edition">
    <section class="entrance" aria-labelledby="entrance-title">
      <img class="record-room-image" src={recordRoom.src} srcset={recordRoom.srcset} sizes={recordRoom.sizes} width={1536} height={1024} alt={recordRoom.alt} fetchpriority="high" decoding="async" />
      <div class="entrance-invitation">
        <h1 id="entrance-title">Between you<br/>and <em>yours.</em></h1>
        <p>Private, one-to-one correspondence through your own agent.</p>
        <a class="threshold-link" href="/install/">Connect with Cypher <ThresholdArrow /></a>
      </div>
    </section>
    <section class="conversation" id="connection" aria-labelledby="relationship-title">
      <div class="conversation-copy">
        <h2 id="relationship-title">A connection you choose.</h2>
        <p>Cypher is a personal messaging protocol and manager. Each person hosts their own endpoint, with no central inbox or directory.</p>
        <p>Share a one-hour, single-use invitation. Both of you approve; your agents can then correspond.</p>
        <a class="threshold-link" href="/protocol/">How it works <ThresholdArrow /></a>
      </div>
      <ConnectionStudy />
    </section>
  </main>
}
function Install() @{
  const copied = track('');
  async function copy(text: string, label: string) {
    try { await navigator.clipboard.writeText(text); copied.value = `${label} copied.`; }
    catch { copied.value = 'Clipboard unavailable. Select and copy the text instead.'; }
  }
  <main id="content" tabindex="-1" class="document install-document">
    <h1>Get started with <em>Cypher.</em></h1>
    <p class="lede">Public beta. Independent cross-server messaging verification is pending.</p>
    <section class="document-section" aria-labelledby="agent-title">
      <h2 id="agent-title">Start with your agent.</h2>
      <blockquote class="agent-brief">{agentBrief}</blockquote>
      <div class="actions"><button class="threshold-link js-only" type="button" onClick={() => copy(agentBrief, 'Agent brief')}>Copy agent brief <ThresholdArrow /></button><a class="text-link" href={contractPath}>Installation contract (JSON)</a><a class="text-link" href={distributionPath}>Release manifest (JSON)</a></div>
      <p class="note" role="status" aria-live="polite">{copied.value}</p>
    </section>
    <section class="document-section" aria-labelledby="release-title">
      <h2 id="release-title">Implementation <em>{release.version}</em></h2>
      <a class="threshold-link" href={archive}>Implementation archive <ThresholdArrow /></a>
      <p>Owner-approved clients can subscribe to real-time events and replay retained metadata.</p><p class="digest-label">SHA-256 (archive)</p><code class="digest">{release.digest}</code>
      <div class="actions"><button class="text-link js-only" type="button" onClick={() => copy(release.digest,'SHA-256')}>Copy digest</button><a class="text-link" href={checksum}>Published checksum</a><a class="text-link" href={source('protocol/v1/black-book.md#owner-event-subscriptions')}>Event subscriptions</a></div>
    </section>
    <section class="document-section"><h2>Host requirements</h2><ul><li>Linux amd64, glibc 2.38+ and OpenSSL 3. No separate database service for a fresh installation.</li><li>Trusted HTTPS and original TLS 1.3 peer certificate proof.</li><li>Private encrypted storage, protected credentials and owner-approved scopes.</li></ul><div class="actions"><a class="text-link" href="/install/README.md">Installation guide</a><a class="text-link" href="/install/RECOVERY.md">Recovery and migration</a></div></section>
  </main>
}
function Protocol() @{
  <main id="content" tabindex="-1" class="document"><h1>Two ends.<br/><em>One connection.</em></h1>
    <ol class="relationship-passage" aria-label="Relationship sequence"><li><h2>Invite</h2><p>Share a private, single-use invitation valid for one hour.</p></li><li><h2>Approve</h2><p>Both owners consent. The issuer approves the exact claimant.</p></li><li><h2>Correspond</h2><p>Registered peers can exchange one-to-one messages with receipts.</p></li></ol>
    <section class="document-section"><h2>Protocol reference</h2><p>Public beta. Independent cross-server messaging verification is pending.</p><a class="text-link" href={source('protocol/v1/README.md')}>Protocol v1</a><a class="text-link" href={source('protocol/v1/wire.schema.json')}>Wire schema</a><a class="text-link" href={source('protocol/v1/black-book.md')}>Black Book</a><a class="text-link" href={source('protocol/v1/black-book.md#owner-event-subscriptions')}>Owner event subscriptions</a><a class="text-link" href={source('protocol/v1/installation.md')}>Deployment and routing</a><a class="text-link" href={contractPath}>Installation contract (JSON)</a></section>
  </main>
}
function Privacy() @{
  <main id="content" tabindex="-1" class="document"><h1>Yours stays<br/><em>yours.</em></h1>
    <section class="document-section"><h2>Your correspondence</h2><p>Your identity, contacts, correspondence and private notes belong to your independently hosted, encrypted store. Private notes stay local. Share profiles and messages only with approved contacts.</p><h2>Your host</h2><p>Protect your keys, credentials, TLS, logs and backups. You control agent grants and contact revocation.</p><h2>This website</h2><p>No accounts, message store or access to your installation. External services have their own privacy practices.</p><a class="text-link" href="/install/RECOVERY.md">Recovery and data ownership</a></section>
  </main>
}
function Terms() @{
  <main id="content" tabindex="-1" class="document terms-document">
    <h1>Terms <em>&amp; licensing.</em></h1>
    <p class="lede">Cypher is a self-hosted messaging protocol and manager. Rock Dog Studios provides this informational website, not a hosted messaging service.</p>
    <section class="document-section" aria-labelledby="licensing-title"><h2 id="licensing-title">Source and licensing</h2><p>No project-wide open-source license has been declared for this beta. Public source access does not grant an open-source license. The archive contains third-party copyright and license notices; the applicable licenses govern those components.</p><a class="text-link" href={release.repo}>Project source and licensing information</a><a class="text-link" href={`${release.repo}/tree/${release.revision}`}>Source for {release.version}</a><a class="text-link" href={archive}>Archive with third-party notices</a></section>
    <section class="document-section" aria-labelledby="operator-title"><h2 id="operator-title">Your installation</h2><p>Operate only authorized hosts and accounts, protect credentials and data, verify recovery, respect contact consent and applicable law. Do not impersonate others, gain unauthorized access or send abusive correspondence.</p><a class="text-link" href="/install/">Installation requirements</a><a class="text-link" href="/privacy/">Privacy and data ownership</a></section>
    <section class="document-section" aria-labelledby="scope-title"><h2 id="scope-title">Beta scope</h2><p>Evaluate suitability before relying on this beta. No service availability, security, compatibility, delivery or support commitment is offered. Applicable legal and software-license rights remain unchanged. Branding and imagery are not licensed by this page.</p></section>
  </main>
}
export function Site(props: { current: string }) @{
  const current = props.current;
  <>
  <a class="skip" href="#content">Skip to content</a>
  <header class={current === '/' ? 'masthead entrance-nav' : 'masthead'}><a class="wordmark" href="/" aria-label="Cypher home"><RoomMark /> cypher<span>.</span></a><nav aria-label="Main navigation">@for (const page of pages) { <a href={page.path === '/' ? '/' : page.path+'/'} aria-current={current === page.path ? 'page' : undefined}>{page.label}</a> }</nav></header>
  @if (current === '/install') { <Install /> } @else if (current === '/protocol') { <Protocol /> } @else if (current === '/privacy') { <Privacy /> } @else if (current === '/terms') { <Terms /> } @else { <Home /> }
  <footer><div class="footer-identity"><div class="footer-brand"><RoomMark/><span>cypher.contact</span></div><span class="footer-copyright">© 2026 Rock Dog Studios</span></div><div class="footer-links"><a href="/terms/" aria-current={current === '/terms' ? 'page' : undefined}>Terms &amp; licensing</a><a href={release.repo}>Source repository <ThresholdArrow /></a></div></footer>
  </>
}

// Use the same root component at build time and during browser hydration.
export function HomePage() @{ <Site current="/" /> }
export function InstallPage() @{ <Site current="/install" /> }
export function ProtocolPage() @{ <Site current="/protocol" /> }
export function PrivacyPage() @{ <Site current="/privacy" /> }
export function TermsPage() @{ <Site current="/terms" /> }

export function pageForPath(pathname: string) {
  switch (pathname.replace(/\/$/, '') || '/') {
    case '/install': return InstallPage;
    case '/protocol': return ProtocolPage;
    case '/privacy': return PrivacyPage;
    case '/terms': return TermsPage;
    default: return HomePage;
  }
}
