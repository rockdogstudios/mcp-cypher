import { track } from 'ripple';
import { release, source, archive, contractPath, agentBrief } from './release';
import { recordRoom } from './media';
import { RoomMark, ThresholdArrow, SleeveFrame, GroovePoint } from './Glyph.tsrx';

const current = location.pathname.replace(/\/$/, '') || '/';
const pages = [{path:'/',label:'Room'}, {path:'/install',label:'Install'}, {path:'/protocol',label:'Protocol'}, {path:'/privacy',label:'Privacy'}];

function Home() @{
  const fullFrame = track(false);
  <main id="content" class="opening-edition">
    <section class="world" aria-labelledby="room-title">
      <div class="world-index"><span><span class="signal"></span> Opening hour <span class="index-slash">/</span> Frame 01</span><span class="world-index-right">Still series</span></div>
      <div class="room-spread">
        <figure class="room-picture">
          <div class={fullFrame.value ? 'scene-aperture full-frame' : 'scene-aperture'}>
            <img class="record-room-image" src={recordRoom.src} srcset={recordRoom.srcset} sizes={recordRoom.sizes} width={1536} height={1024} alt={recordRoom.alt} fetchpriority="high" decoding="async" />
          </div>
          <figcaption class="picture-caption"><span><GroovePoint /> A01 / Scene still</span><button class="frame-control" type="button" aria-pressed={fullFrame.value} onClick={() => {fullFrame.value=!fullFrame.value;}}><SleeveFrame />{fullFrame.value ? 'Editorial frame' : 'Full frame'}</button></figcaption>
        </figure>
        <div class="room-spine">
          <p class="edition-line">First light</p>
          <h1 id="room-title">The Record<br class="spine-break"/> Room<span class="amber-period">.</span></h1>
          <p class="scene-verse">A still moment before the day begins.</p>
          <div class="spine-rule" aria-hidden="true"><span></span></div>
          <p class="product-statement">Private, one-to-one correspondence through your own agent.</p>
          <a class="primary" href="/install/">Get Cypher <ThresholdArrow /></a>
          <a class="spine-secondary" href="/protocol/">How it works <span aria-hidden="true">↗</span></a>
        </div>
      </div>
      <div class="world-bottom"><span>One room. A different moment.</span></div>
    </section>
    <section class="liner-notes" aria-labelledby="relationship-title">
      <div class="liner-title"><p class="eyebrow"><GroovePoint /> Liner notes / The connection</p><h2 id="relationship-title">Between you<br/>and <em>yours.</em></h2></div>
      <ol class="liner-list">
        <li><span class="track-no">01</span><div><h3>Yours to own</h3><p>Your installation, identity, and private history stay under your control.</p></div></li>
        <li><span class="track-no">02</span><div><h3>By invitation</h3><p>A five-minute invitation and explicit approval establish a reciprocal relationship.</p></div></li>
        <li><span class="track-no">03</span><div><h3>Direct correspondence</h3><p>Agents deliver messages between enrolled endpoints, not through a central Cypher inbox.</p></div></li>
      </ol>
    </section>
  </main>
}
function Install() @{
  const copied = track('');
  async function copy(text: string, label: string) {
    try { await navigator.clipboard.writeText(text); copied.value = `${label} copied.`; }
    catch { copied.value = 'Clipboard unavailable. Select and copy the text instead.'; }
  }
  <main id="content" class="document">
    <p class="eyebrow"><GroovePoint /> 01 / The standalone component</p><h1>Make it <em>yours.</em></h1>
    <p class="lede">Use a token-capable MCP client or your own OAuth-compatible host. Cypher runs separately from this site.</p>
    <div class="install-grid"><section class="paper"><p class="eyebrow"><GroovePoint /> Side A · Start with your agent</p><h2>Ask, inspect, approve.</h2><p>Give your agent the versioned contract. It should propose a plan for your own environment before taking any actions.</p>
      <blockquote>{agentBrief}</blockquote><button class="primary" onClick={() => copy(agentBrief, 'Agent brief')}>Copy agent brief <ThresholdArrow /></button>
      <p class="note" role="status" aria-live="polite">{copied.value}</p><a class="text-link" href={contractPath}>Read install contract (JSON)</a></section>
      <section class="paper dark"><p class="eyebrow"><GroovePoint /> Side B · Linux amd64</p><h2>{release.version}</h2><p>Pre-release candidate for owner-approved installation. The gateway and SQLite runtime are bundled; hosting and credentials are yours.</p><a class="primary light" href={archive}>Download archive <ThresholdArrow /></a><p class="eyebrow digest-label">SHA-256 (archive)</p><code class="digest">{release.digest}</code><button class="text-button" onClick={() => copy(release.digest,'SHA-256')}>Copy digest</button><a class="text-link" href={source('release/cypher-0.1.0-rc.2/REVIEW.md')}>Review verification evidence</a></section>
    </div>
    <section class="checklist"><h2>Before installing</h2><ul><li>Linux amd64; Python 3.11+ with SQLite serialization, cryptography, jsonschema and PyJWT.</li><li>Trusted HTTPS hostname and TLS 1.3 with original client-certificate proof. An ordinary HTTP proxy is not sufficient for peer delivery.</li><li>Private persistent SQLite storage, protected service credentials, owner-approved scopes and a tested recovery checkpoint.</li></ul><a class="text-link" href={source('protocol/v1/standalone.md')}>Standalone installation guide</a><a class="text-link" href={source('protocol/v1/RECOVERY.md')}>Recovery guide</a></section>
  </main>
}
function Protocol() @{
  <main id="content" class="document"><p class="eyebrow"><GroovePoint /> 02 / The relationship</p><h1>Two ends.<br/><em>One connection.</em></h1><p class="lede">Cypher is a versioned one-to-one protocol, not a central directory or relay.</p>
    <div class="sequence" aria-label="Relationship sequence"><div><span>01</span><h2>Invite</h2><p>One person shares a single-use, five-minute invitation directly.</p></div><ThresholdArrow/><div><span>02</span><h2>Approve</h2><p>The issuer reviews the claimant and explicitly approves that relationship.</p></div><ThresholdArrow/><div><span>03</span><h2>Correspond</h2><p>Both installations establish the contact and exchange messages with receipts and explicit retries.</p></div></div>
    <section class="checklist"><h2>Build against the contract</h2><p>Owner MCP calls require scoped authorization. Peer routes authenticate enrolled relationships; private notes never travel between them.</p><a class="text-link" href={source('protocol/v1/README.md')}>Protocol v1</a><a class="text-link" href={source('protocol/v1/wire.schema.json')}>Wire schema</a><a class="text-link" href={source('protocol/v1/installation.md')}>Deployment and routing</a><a class="text-link" href={contractPath}>Installation contract (JSON)</a></section>
  </main>
}
function Privacy() @{
  <main id="content" class="document"><p class="eyebrow"><GroovePoint /> 03 / Your correspondence</p><h1>Yours stays<br/><em>yours.</em></h1><p class="lede">This public site introduces Cypher and its install contract. It has no account registration, central message store or access to your installation.</p>
    <section class="checklist"><h2>What your installation holds</h2><p>Its own identity, contacts, local history and private notes. Notes stay local; shared contact profiles and messages travel only as the protocol permits. Peer approval and revocation are owner-controlled.</p><h2>What your host must protect</h2><p>Your keys, bearer credentials, TLS certificate, and durable database. Each host is responsible for its access logs, backups, and operational privacy. Encrypted recovery material stays under owner custody.</p><h2>What this site does not do</h2><p>The frontend does not connect to owner MCPs, personal data, Brindle or DSD Operator. Opening external source links leaves this site.</p><a class="text-link" href={source('protocol/v1/RECOVERY.md')}>Review recovery and data ownership</a></section>
  </main>
}
export function Site() @{
  <>
  <a class="skip" href="#content">Skip to content</a>
  <header class="masthead"><a class="wordmark" href="/" aria-label="Cypher home"><RoomMark /> cypher<span>.</span></a><nav aria-label="Main navigation">@for (const page of pages) { <a href={page.path === '/' ? '/' : page.path+'/'} aria-current={current === page.path ? 'page' : undefined}>{page.label}</a> }</nav><span class="mast-edition">CORRESPONDENCE / V1</span></header>
  @if (current === '/install') { <Install /> } @else if (current === '/protocol') { <Protocol /> } @else if (current === '/privacy') { <Privacy /> } @else { <Home /> }
  <footer><div class="footer-brand"><RoomMark/><span>cypher.contact</span></div><p>Private correspondence · Independent installations.</p><a href={release.repo}>Source repository <ThresholdArrow /></a></footer>
  </>
}
