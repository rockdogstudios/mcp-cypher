import { mount } from 'ripple';
import { Site } from './Site.tsrx';
import './site.scss';

mount(Site, { target: document.getElementById('app')! });
