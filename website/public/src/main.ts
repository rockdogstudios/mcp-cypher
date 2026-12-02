import { hydrate, mount } from 'ripple';
import { pageForPath } from './Site.tsrx';
import './site.scss';

const target = document.getElementById('app')!;
const page = pageForPath(location.pathname);
// Static builds carry Ripple's HTML and hydration markers; dev can still mount.
if (target.hasChildNodes()) hydrate(page, { target });
else mount(page, { target });
