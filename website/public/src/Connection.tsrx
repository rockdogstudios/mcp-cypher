// A static, scannable illustrative QR; its only content is the harmless sentence below.
// Generated offline once with existing qrencode 4.1.1, M correction, four-module quiet zone.
export const exampleQRText = 'CYPHER EXAMPLE ONLY. NO LIVE INVITATION.';

function ExampleQR() @{
  <svg class="example-qr" viewBox="0 0 37 37" role="img" aria-label="Example QR code. Scanning reveals example-only text, not a live invitation." shape-rendering="crispEdges">
    <rect width="37" height="37" fill="#ffffff"/>
    <path d="M0,0h7M8,0h1M12,0h1M15,0h3M20,0h1M22,0h7M0,1h1M6,1h1M8,1h2M11,1h2M16,1h1M19,1h1M22,1h1M28,1h1M0,2h1M2,2h3M6,2h1M8,2h1M11,2h2M15,2h2M18,2h3M22,2h1M24,2h3M28,2h1M0,3h1M2,3h3M6,3h1M9,3h1M16,3h2M22,3h1M24,3h3M28,3h1M0,4h1M2,4h3M6,4h1M8,4h1M10,4h1M12,4h1M14,4h4M20,4h1M22,4h1M24,4h3M28,4h1M0,5h1M6,5h1M9,5h2M12,5h1M15,5h2M18,5h1M22,5h1M28,5h1M0,6h7M8,6h1M10,6h1M12,6h1M14,6h1M16,6h1M18,6h1M20,6h1M22,6h7M9,7h1M11,7h3M15,7h3M20,7h1M0,8h1M3,8h7M13,8h1M17,8h2M20,8h2M24,8h1M26,8h3M0,9h4M5,9h1M9,9h3M13,9h1M16,9h2M20,9h1M22,9h1M24,9h3M0,10h1M3,10h1M6,10h1M9,10h3M13,10h1M15,10h2M19,10h1M22,10h2M26,10h3M1,11h1M4,11h2M12,11h2M16,11h1M18,11h1M22,11h4M28,11h1M0,12h2M4,12h1M6,12h3M12,12h2M15,12h3M22,12h3M3,13h1M9,13h1M13,13h2M16,13h1M20,13h1M23,13h4M28,13h1M1,14h1M5,14h4M10,14h1M12,14h2M16,14h1M18,14h2M21,14h1M26,14h1M1,15h3M7,15h3M12,15h1M15,15h1M17,15h2M20,15h5M26,15h1M28,15h1M3,16h2M6,16h2M10,16h3M14,16h1M16,16h1M18,16h1M21,16h2M25,16h4M0,17h1M3,17h1M9,17h1M12,17h3M16,17h4M21,17h5M0,18h5M6,18h1M8,18h2M15,18h1M17,18h2M21,18h1M26,18h1M0,19h4M7,19h2M10,19h3M14,19h1M17,19h1M20,19h1M22,19h2M27,19h2M0,20h2M3,20h2M6,20h2M9,20h3M13,20h12M27,20h2M8,21h2M14,21h1M17,21h2M20,21h1M24,21h3M0,22h7M8,22h4M14,22h1M17,22h2M20,22h1M22,22h1M24,22h2M27,22h1M0,23h1M6,23h1M8,23h1M10,23h3M14,23h2M17,23h4M24,23h2M28,23h1M0,24h1M2,24h3M6,24h1M8,24h1M10,24h2M13,24h2M17,24h2M20,24h5M28,24h1M0,25h1M2,25h3M6,25h1M8,25h3M12,25h1M17,25h2M21,25h3M27,25h1M0,26h1M2,26h3M6,26h1M9,26h2M12,26h1M14,26h2M17,26h1M19,26h1M21,26h1M23,26h1M25,26h4M0,27h1M6,27h1M14,27h1M16,27h3M22,27h1M25,27h1M0,28h7M8,28h1M10,28h1M12,28h4M17,28h1M19,28h1M21,28h2M27,28h1" transform="translate(4,4.5)" stroke="#111711" stroke-width="1" fill="none"/>
  </svg>
}

// Two moments in the same person's agent conversation. No actual controls or live state.
export function ConnectionStudy() @{
  <figure class="connection-study" aria-label="Illustrative personal agent connection and correspondence">
    <figcaption>Two moments, one connection. <span>Illustrative screens.</span></figcaption>
    <div class="phone-passage">
      <div class="phone-device invitation-phone" role="group" aria-label="First moment: a private invitation">
        <div class="phone-screen">
          <div class="phone-camera" aria-hidden="true"></div>
          <p class="phone-heading">Your agent <span>Example</span></p>
          <div class="phone-transcript">
            <p class="phone-utterance"><span>You</span>Show my invitation.</p>
            <div class="invitation-display">
              <p class="invitation-clock">5:00 <span>At creation · single use</span></p>
              <ExampleQR />
              <p class="qr-disclaimer">Example QR<br/>No live invitation</p>
            </div>
            <p class="phone-quiet">Share it privately.</p>
          </div>
          <div class="phone-home" aria-hidden="true"></div>
        </div>
      </div>
      <div class="phone-device exchange-phone" role="group" aria-label="Later moment: approval and direct correspondence">
        <div class="phone-screen">
          <div class="phone-camera" aria-hidden="true"></div>
          <p class="phone-heading">Your agent <span>Example</span></p>
          <div class="phone-transcript">
            <p class="phone-utterance"><span>Agent</span>Alex wants to connect.</p>
            <p class="phone-utterance yours"><span>You</span>Approve Alex.</p>
            <p class="phone-receipt"><span aria-hidden="true">✓</span> Connected</p>
            <p class="phone-utterance yours"><span>You</span>Tell Alex I saved a seat.</p>
            <p class="phone-receipt"><span aria-hidden="true">✓</span> Delivered</p>
            <p class="phone-utterance"><span>Alex</span>On my way.</p>
          </div>
          <div class="phone-home" aria-hidden="true"></div>
        </div>
      </div>
    </div>
  </figure>
}
