import { track } from 'ripple';
import { release, source, archive, contractPath, agentBrief } from './release';
import { recordRoom } from './media';
import { RoomMark, ThresholdArrow } from './Glyph.tsrx';

const pages = [{path:'/',label:'Room'}, {path:'/install',label:'Connect'}, {path:'/protocol',label:'Protocol'}, {path:'/privacy',label:'Privacy'}];

function Home() @{
  <main id="content" class="opening-edition">
    <section class="entrance" aria-labelledby="entrance-title">
      <img class="record-room-image" src={recordRoom.src} srcset={recordRoom.srcset} sizes={recordRoom.sizes} width={1536} height={1024} alt={recordRoom.alt} fetchpriority="high" decoding="async" />
      <div class="entrance-invitation">
        <h1 id="entrance-title">Between you<br/>and <em>yours.</em></h1>
        <p>Private, one-to-one correspondence through your own agent.</p>
        <a class="threshold-link" href="/install/">Connect with Cypher <ThresholdArrow /></a>
      </div>
    </section>
    <section class="conversation" id="connection" aria-labelledby="relationship-title">
      <h2 id="relationship-title">A connection you choose.</h2>
      <div class="conversation-copy">
        <p>Cypher is a personal messaging protocol and manager. Your identity, contacts and private history stay under your control.</p>
        <p>A five-minute invitation and explicit approval establish a relationship. Messages travel directly between your installation and your approved contacts, not through a central inbox.</p>
        <a class="threshold-link" href="/protocol/">How it works <ThresholdArrow /></a>
      </div>
    </section>
  </main>
}
function Install() @{
  const copied = track('');
  async function copy(text: string, label: string) {
    try { await navigator.clipboard.writeText(text); copied.value = `${label} copied.`; }
    catch { copied.value = 'Clipboard unavailable. Select and copy the text instead.'; }
  }
  <main id="content" class="document install-document">
    <h1>Get started with <em>Cypher.</em></h1>
    <p class="lede">Connect with someone through your own agent. Use a token-capable MCP client or your own OAuth-compatible host. Your correspondence runs separately from this site.</p>
    <section class="document-section" aria-labelledby="agent-title">
      <h2 id="agent-title">Start with your agent.</h2>
      <p>Share this brief with your agent to plan your own setup.</p>
      <blockquote class="agent-brief">{agentBrief}</blockquote>
      <div class="actions"><button class="threshold-link js-only" type="button" onClick={() => copy(agentBrief, 'Agent brief')}>Copy agent brief <ThresholdArrow /></button><a class="text-link" href={contractPath}>Read install contract (JSON)</a></div>
      <p class="note" role="status" aria-live="polite">{copied.value}</p>
    </section>
    <section class="document-section" aria-labelledby="release-title">
      <h2 id="release-title">Implementation <em>{release.version}</em></h2>
      <p>For agents preparing an independent Cypher installation, the Linux amd64 pre-release implementation includes a gateway and SQLite runtime. You provide the host and credentials.</p>
      <a class="threshold-link" href={archive}>Implementation archive <ThresholdArrow /></a>
      <p class="digest-label">SHA-256 (archive)</p><code class="digest">{release.digest}</code>
      <div class="actions"><button class="text-link js-only" type="button" onClick={() => copy(release.digest,'SHA-256')}>Copy digest</button><a class="text-link" href={source('release/cypher-0.1.0-rc.2/SHA256SUMS')}>Published checksum</a></div>
    </section>
    <section class="document-section"><h2>Host requirements</h2><ul><li>Linux amd64; Python 3.11+ with SQLite serialization, cryptography, jsonschema and PyJWT.</li><li>Trusted HTTPS hostname and TLS 1.3 with original client-certificate proof. An ordinary HTTP proxy is not sufficient for peer delivery.</li><li>Private persistent SQLite storage, protected service credentials, permissions you approve, and a recovery checkpoint with a verified restore.</li></ul><div class="actions"><a class="text-link" href={source('protocol/v1/standalone.md')}>Standalone installation guide</a><a class="text-link" href={source('protocol/v1/RECOVERY.md')}>Recovery guide</a></div></section>
  </main>
}
function Protocol() @{
  <main id="content" class="document"><h1>Two ends.<br/><em>One connection.</em></h1><p class="lede">Cypher is a personal messaging protocol and manager. Relationships are one-to-one, with no central directory or relay.</p>
    <ol class="relationship-passage" aria-label="Relationship sequence"><li><h2>Invite</h2><p>One person shares a single-use, five-minute invitation directly.</p></li><li><h2>Approve</h2><p>The person who sent the invitation confirms the recipient’s request before accepting the connection.</p></li><li><h2>Correspond</h2><p>The two installations establish the contact and exchange messages with delivery receipts. Failed deliveries can be retried.</p></li></ol>
    <section class="document-section"><h2>Protocol reference</h2><p>Owner MCP calls require scoped authorization. Peer routes authenticate enrolled relationships; private notes never travel between them.</p><a class="text-link" href={source('protocol/v1/README.md')}>Protocol v1</a><a class="text-link" href={source('protocol/v1/wire.schema.json')}>Wire schema</a><a class="text-link" href={source('protocol/v1/installation.md')}>Deployment and routing</a><a class="text-link" href={contractPath}>Installation contract (JSON)</a></section>
  </main>
}
function Privacy() @{
  <main id="content" class="document"><h1>Yours stays<br/><em>yours.</em></h1><p class="lede">You control your identity, contacts and private history.</p>
    <section class="document-section"><h2>What your installation holds</h2><p>Your identity, contacts, local history and private notes are stored in your installation. Private notes stay local; shared contact profiles and messages travel to approved contacts. You decide whom to approve or revoke.</p><h2>What your host must protect</h2><p>Your keys, bearer credentials, TLS certificate, and durable database. Each host is responsible for its access logs, backups, and operational privacy. Encrypted recovery material stays under owner custody.</p><h2>This website</h2><p>This website has no accounts or central message store and does not connect to your Cypher installation or read your correspondence. External links lead to other sites with their own privacy practices.</p><a class="text-link" href={source('protocol/v1/RECOVERY.md')}>Recovery and data ownership</a></section>
  </main>
}
function Terms() @{
  <main id="content" class="document terms-document">
    <h1>Terms <em>&amp; licensing.</em></h1>
    <p class="lede">Cypher is a personal messaging protocol and manager. This website, from Rock Dog Studios, introduces the protocol, links to implementation references and provides connection guidance. It is not a hosted messaging or account service.</p>
    <section class="document-section" aria-labelledby="licensing-title">
      <h2 id="licensing-title">Protocol and implementation source</h2>
      <p>The protocol reference and implementation source are publicly available. No project-wide software license is included in version {release.version}. Publication of the source is not itself an open-source license grant. Consult the project repository for current licensing information; these website terms do not replace or expand any applicable license.</p>
      <a class="text-link" href={release.repo}>Project source and licensing information</a>
      <a class="text-link" href={`${release.repo}/tree/${release.revision}`}>Source for {release.version}</a>
      <p>The release archive includes THIRD-PARTY.txt with notices and licenses for bundled dependencies. Their respective rights holders retain their attribution. Follow the applicable license terms and retain required notices.</p>
      <a class="text-link" href={archive}>Release archive with third-party notices</a>
    </section>
    <section class="document-section" aria-labelledby="operator-title">
      <h2 id="operator-title">Your installation</h2>
      <p>You choose and operate your own host, MCP client and credentials. Check the installation requirements, approve changes before they are made, keep your software and access controls up to date, and protect your keys, contact data and backups. Verify that your recovery process works.</p>
      <p>Use hosts and accounts you are authorized to access, respect the consent and privacy of your contacts, and comply with applicable law. Do not use the website or installations to impersonate others, gain unauthorized access, or send unwanted or abusive correspondence.</p>
      <a class="text-link" href="/install/">Installation requirements</a><a class="text-link" href="/privacy/">Privacy and data ownership</a>
    </section>
    <section class="document-section" aria-labelledby="scope-title">
      <h2 id="scope-title">Scope and availability</h2>
      <p>The published implementation is a pre-release. Assess its suitability before relying on it. This website does not operate your installation or promise availability, security, compatibility, message delivery or ongoing support. Third-party services have their own terms and privacy practices.</p>
      <p>Nothing here changes rights you have under applicable law or a software license. The Cypher name, site design and imagery are separate from software licensing; this page grants no additional rights to these materials.</p>
    </section>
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
