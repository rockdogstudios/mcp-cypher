import { track } from 'ripple';
import { release, source, archive, contractPath, agentBrief } from './release';
import { recordRoom } from './media';
import { RoomMark, ThresholdArrow } from './Glyph.tsrx';

const current = location.pathname.replace(/\/$/, '') || '/';
const pages = [{path:'/',label:'Room'}, {path:'/install',label:'Install'}, {path:'/protocol',label:'Protocol'}, {path:'/privacy',label:'Privacy'}];

function Home() @{
  <main id="content" class="opening-edition">
    <section class="entrance" aria-labelledby="entrance-title">
      <img class="record-room-image" src={recordRoom.src} srcset={recordRoom.srcset} sizes={recordRoom.sizes} width={1536} height={1024} alt={recordRoom.alt} fetchpriority="high" decoding="async" />
      <div class="entrance-invitation">
        <h1 id="entrance-title">Between you<br/>and <em>yours.</em></h1>
        <p>Private, one-to-one correspondence through your own agent.</p>
        <a class="threshold-link" href="/install/">Install Cypher <ThresholdArrow /></a>
      </div>
    </section>
    <section class="conversation" id="connection" aria-labelledby="relationship-title">
      <h2 id="relationship-title">A connection you choose.</h2>
      <div class="conversation-copy">
        <p>Your installation, identity and private history stay under your control. A five-minute invitation and explicit approval establish a reciprocal relationship.</p>
        <p>Correspondence passes between enrolled endpoints, not through a central Cypher inbox.</p>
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
    <h1>Install <em>Cypher.</em></h1>
    <p class="lede">Use a token-capable MCP client or your own OAuth-compatible host. Cypher runs separately from this site.</p>
    <section class="document-section" aria-labelledby="agent-title">
      <h2 id="agent-title">Start with your agent.</h2>
      <p>Give your agent the versioned contract. It should propose a plan for your own environment before taking any actions.</p>
      <blockquote class="agent-brief">{agentBrief}</blockquote>
      <div class="actions"><button class="threshold-link" type="button" onClick={() => copy(agentBrief, 'Agent brief')}>Copy agent brief <ThresholdArrow /></button><a class="text-link" href={contractPath}>Read install contract (JSON)</a></div>
      <p class="note" role="status" aria-live="polite">{copied.value}</p>
    </section>
    <section class="document-section" aria-labelledby="release-title">
      <h2 id="release-title">Standalone release <em>{release.version}</em></h2>
      <p>Pre-release candidate for owner-approved installation. Linux amd64; gateway and SQLite runtime included. Hosting and credentials are yours.</p>
      <a class="threshold-link" href={archive}>Download archive <ThresholdArrow /></a>
      <p class="digest-label">SHA-256 (archive)</p><code class="digest">{release.digest}</code>
      <div class="actions"><button class="text-link" type="button" onClick={() => copy(release.digest,'SHA-256')}>Copy digest</button><a class="text-link" href={source('release/cypher-0.1.0-rc.2/REVIEW.md')}>Review verification evidence</a></div>
    </section>
    <section class="document-section"><h2>Before installing</h2><ul><li>Linux amd64; Python 3.11+ with SQLite serialization, cryptography, jsonschema and PyJWT.</li><li>Trusted HTTPS hostname and TLS 1.3 with original client-certificate proof. An ordinary HTTP proxy is not sufficient for peer delivery.</li><li>Private persistent SQLite storage, protected service credentials, owner-approved scopes and a tested recovery checkpoint.</li></ul><div class="actions"><a class="text-link" href={source('protocol/v1/standalone.md')}>Standalone installation guide</a><a class="text-link" href={source('protocol/v1/RECOVERY.md')}>Recovery guide</a></div></section>
  </main>
}
function Protocol() @{
  <main id="content" class="document"><h1>Two ends.<br/><em>One connection.</em></h1><p class="lede">Cypher is a versioned one-to-one protocol, not a central directory or relay.</p>
    <ol class="relationship-passage" aria-label="Relationship sequence"><li><h2>Invite</h2><p>One person shares a single-use, five-minute invitation directly.</p></li><li><h2>Approve</h2><p>The issuer reviews the claimant and explicitly approves that relationship.</p></li><li><h2>Correspond</h2><p>Both installations establish the contact and exchange messages with receipts and explicit retries.</p></li></ol>
    <section class="document-section"><h2>Build against the contract</h2><p>Owner MCP calls require scoped authorization. Peer routes authenticate enrolled relationships; private notes never travel between them.</p><a class="text-link" href={source('protocol/v1/README.md')}>Protocol v1</a><a class="text-link" href={source('protocol/v1/wire.schema.json')}>Wire schema</a><a class="text-link" href={source('protocol/v1/installation.md')}>Deployment and routing</a><a class="text-link" href={contractPath}>Installation contract (JSON)</a></section>
  </main>
}
function Privacy() @{
  <main id="content" class="document"><h1>Yours stays<br/><em>yours.</em></h1><p class="lede">This public site introduces Cypher and its install contract. It has no account registration, central message store or access to your installation.</p>
    <section class="document-section"><h2>What your installation holds</h2><p>Its own identity, contacts, local history and private notes. Notes stay local; shared contact profiles and messages travel only as the protocol permits. Peer approval and revocation are owner-controlled.</p><h2>What your host must protect</h2><p>Your keys, bearer credentials, TLS certificate, and durable database. Each host is responsible for its access logs, backups, and operational privacy. Encrypted recovery material stays under owner custody.</p><h2>What this site does not do</h2><p>The frontend does not connect to owner MCPs, personal data, Brindle or DSD Operator. Opening external source links leaves this site.</p><a class="text-link" href={source('protocol/v1/RECOVERY.md')}>Review recovery and data ownership</a></section>
  </main>
}
export function Site() @{
  <>
  <a class="skip" href="#content">Skip to content</a>
  <header class={current === '/' ? 'masthead entrance-nav' : 'masthead'}><a class="wordmark" href="/" aria-label="Cypher home"><RoomMark /> cypher<span>.</span></a><nav aria-label="Main navigation">@for (const page of pages) { <a href={page.path === '/' ? '/' : page.path+'/'} aria-current={current === page.path ? 'page' : undefined}>{page.label}</a> }</nav></header>
  @if (current === '/install') { <Install /> } @else if (current === '/protocol') { <Protocol /> } @else if (current === '/privacy') { <Privacy /> } @else { <Home /> }
  <footer><div class="footer-brand"><RoomMark/><span>cypher.contact</span></div><a href={release.repo}>Source repository <ThresholdArrow /></a></footer>
  </>
}
