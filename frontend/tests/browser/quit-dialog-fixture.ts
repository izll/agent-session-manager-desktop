import { mount, tick } from 'svelte';
import QuitDialogHost from './QuitDialogHost.svelte';

mount(QuitDialogHost, { target: document.getElementById('fixture')! });
await tick();
document.body.dataset.fixtureReady = 'true';
