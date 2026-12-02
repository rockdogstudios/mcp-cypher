import { track } from 'ripple';
import { release, source, archive, contractPath, agentBrief } from './release';

const current = location.pathname.replace(/\/$/, '') || '/';
const pages = [{path:'/',label:'Home'}, {path:'/install',label:'Install'}, {path:'/protocol',label:'Protocol'}, {path:'/privacy',label:'Privacy'}];

function Mark() @{
  <svg class="mark" viewBox="0 0 40 40" aria-hidden="true" fill="none"><path d="M16 5H5v30h11M24 5h11v30H24M13 20h14" stroke="currentColor" stroke-width="2.5" stroke-linecap="square"/><circle cx="13" cy="20" r="3" fill="currentColor"/><circle cx="27" cy="20" r="3" fill="currentColor"/></svg>
}
function Arrow() @{
  <svg class="arrow" viewBox="0 0 24 24" aria-hidden="true" fill="none"><path d="M4 12h15m-6-6 6 6-6 6" stroke="currentColor" stroke-width="1.7" stroke-linecap="square"/></svg>
}
function Home() @{
  <main id="content">
    <section class="opening">
      <div class="opening-copy"><p class="eyebrow"><span class="dot"></span> Opening edition · 01</p>
        <h1>Between<br/>you and<br/><em>yours.</em></h1>
        <p class="lede">Private, one-to-one correspondence through your own agent. A place for the connections you choose—not another social network.</p>
        <a class="primary" href="/install/">Get Cypher <Arrow /></a>
        <a class="quiet" href="/protocol/">How it works <Arrow /></a>
      </div>
      <div class="morning" aria-label="Opening edition, morning light; typographic publication design">
        <div class="light-frame" aria-hidden="true"><span></span><span></span><span></span><span></span></div>
        <div class="folio"><span>Cypher / CONTACT</span><span>06:42</span></div>
        <div class="edition"><span class="edition-line">THE OPENING HOUR</span><p>There's room<br/>for a conversation.</p><div class="rule"></div><span>01 / MORNING</span></div>
        <p class="folio-caption">A quiet moment before the city finds its rhythm.</p>
      </div>
    </section>
    <section class="principles" aria-labelledby="relationship-title"><div><p class="eyebrow">The connection</p><h2 id="relationship-title">No crowd required.</h2></div><ol>
      <li><span>01</span><div><h3>Yours to own</h3><p>Your installation, identity, and private history live under your control.</p></div></li>
      <li><span>02</span><div><h3>By invitation</h3><p>A five-minute invite and explicit approval establish a reciprocal relationship.</p></div></li>
      <li><span>03</span><div><h3>Direct correspondence</h3><p>Agents deliver messages between enrolled endpoints, not through a central Cypher inbox.</p></div></li>
    </ol></section>
  </main>
}
function Install() @{
  const copied = track('');
  async function copy(text: string, label: string) {
    try { await navigator.clipboard.writeText(text); copied.value = `${label} copied.`; }
    catch { copied.value = 'Clipboard unavailable. Select and copy the text instead.'; }
  }
  <main id="content" class="document">
    <p class="eyebrow">01 / The standalone component</p><h1>Make it <em>yours.</em></h1>
    <p class="lede">Use a token-capable MCP client or your own OAuth-compatible host. Cypher runs separately from this site.</p>
    <div class="install-grid"><section class="paper"><p class="eyebrow">Start with your agent</p><h2>Ask, inspect, approve.</h2><p>Give your agent the versioned contract. It should propose a plan for your own environment before taking any actions.</p>
      <blockquote>{agentBrief}</blockquote><button class="primary" onClick={() => copy(agentBrief, 'Agent brief')}>Copy agent brief <Arrow /></button>
      <p class="note" role="status" aria-live="polite">{copied.value}</p><a class="text-link" href={contractPath}>Read install contract (JSON)</a></section>
      <section class="paper dark"><p class="eyebrow">Controlled release / Linux amd64</p><h2>{release.version}</h2><p>Pre-release candidate for owner-approved installation. The gateway and SQLite runtime are bundled; hosting and credentials are yours.</p><a class="primary light" href={archive}>Download archive <Arrow /></a><p class="eyebrow digest-label">SHA-256 (archive)</p><code class="digest">{release.digest}</code><button class="text-button" onClick={() => copy(release.digest,'SHA-256')}>Copy digest</button><a class="text-link" href={source('release/cypher-0.1.0-rc.2/REVIEW.md')}>Review verification evidence</a></section>
    </div>
    <section class="checklist"><h2>Before installing</h2><ul><li>Linux amd64; Python 3.11+ with SQLite serialization, cryptography, jsonschema and PyJWT.</li><li>Trusted HTTPS hostname and TLS 1.3 with original client-certificate proof. An ordinary HTTP proxy is not sufficient for peer delivery.</li><li>Private persistent SQLite storage, protected service credentials, owner-approved scopes and a tested recovery checkpoint.</li></ul><a class="text-link" href={source('protocol/v1/standalone.md')}>Standalone installation guide</a><a class="text-link" href={source('protocol/v1/RECOVERY.md')}>Recovery guide</a></section>
  </main>
}
function Protocol() @{
  <main id="content" class="document"><p class="eyebrow">02 / The relationship</p><h1>Two ends.<br/><em>One connection.</em></h1><p class="lede">Cypher is a versioned one-to-one protocol, not a central directory or relay.</p>
    <div class="sequence" aria-label="Relationship sequence"><div><span>01</span><h2>Invite</h2><p>One person shares a single-use, five-minute invitation directly.</p></div><Arrow/><div><span>02</span><h2>Approve</h2><p>The issuer reviews the claimant and explicitly approves that relationship.</p></div><Arrow/><div><span>03</span><h2>Correspond</h2><p>Both installations establish the contact and exchange messages with receipts and explicit retries.</p></div></div>
    <section class="checklist"><h2>Build against the contract</h2><p>Owner MCP calls require scoped authorization. Peer routes authenticate enrolled relationships; private notes never travel between them.</p><a class="text-link" href={source('protocol/v1/README.md')}>Protocol v1</a><a class="text-link" href={source('protocol/v1/wire.schema.json')}>Wire schema</a><a class="text-link" href={source('protocol/v1/installation.md')}>Deployment and routing</a><a class="text-link" href={contractPath}>Installation contract (JSON)</a></section>
  </main>
}
function Privacy() @{
  <main id="content" class="document"><p class="eyebrow">03 / Your correspondence</p><h1>Yours stays<br/><em>yours.</em></h1><p class="lede">This public site introduces Cypher and its install contract. It has no account registration, central message store or access to your installation.</p>
    <section class="checklist"><h2>What your installation holds</h2><p>Its own identity, contacts, local history and private notes. Notes stay local; shared contact profiles and messages travel only as the protocol permits. Peer approval and revocation are owner-controlled.</p><h2>What your host must protect</h2><p>Your keys, bearer credentials, TLS certificate, and durable database. Each host is responsible for its access logs, backups, and operational privacy. Encrypted recovery material stays under owner custody.</p><h2>What this site does not do</h2><p>The frontend does not connect to owner MCPs, personal data, Brindle or DSD Operator. Opening external source links leaves this site.</p><a class="text-link" href={source('protocol/v1/RECOVERY.md')}>Review recovery and data ownership</a></section>
  </main>
}
export function Site() @{
  <>
  <a class="skip" href="#content">Skip to content</a>
  <header class="masthead"><a class="wordmark" href="/" aria-label="Cypher home"><Mark /> cypher<span>.</span></a><nav aria-label="Main navigation">@for (const page of pages) { <a href={page.path === '/' ? '/' : page.path+'/'} aria-current={current === page.path ? 'page' : undefined}>{page.label}</a> }</nav><span class="mast-edition">CORRESPONDENCE / V1</span></header>
  @if (current === '/install') { <Install /> } @else if (current === '/protocol') { <Protocol /> } @else if (current === '/privacy') { <Privacy /> } @else { <Home /> }
  <footer><div class="footer-brand"><Mark/><span>cypher.contact</span></div><p>Independent installations. Meaningful connections.</p><a href={release.repo}>Source repository <Arrow /></a></footer>
  </>
}
