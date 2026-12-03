// One optical language: the room arch, two seats, a purposeful threshold.
export function RoomMark() @{
  <svg class="mark" viewBox="0 0 40 40" aria-hidden="true" fill="none">
    <path d="M5 34V20C5 11.7 11.7 5 20 5s15 6.7 15 15v14" stroke="currentColor" stroke-width="1.8" stroke-linecap="square"/>
    <path d="M11 34V20a9 9 0 0 1 18 0v14M11 28h18" stroke="currentColor" stroke-width="1.35" stroke-linecap="square"/>
    <circle cx="14" cy="28" r="2.6" fill="currentColor"/><circle cx="26" cy="28" r="2.6" fill="currentColor"/>
  </svg>
}
export function ThresholdArrow() @{
  <svg class="arrow" viewBox="0 0 28 28" aria-hidden="true" fill="none">
    <path d="M4 21V9a6 6 0 0 1 12 0v2M9 16h15m-6-6 6 6-6 6" stroke="currentColor" stroke-width="1.6" stroke-linecap="square" stroke-linejoin="miter"/>
  </svg>
}
