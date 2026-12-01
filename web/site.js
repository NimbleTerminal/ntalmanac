import {
  BoobaTerminal,
  installActionBar,
  installRendererHud,
  parseRendererFromURL,
} from './booba/booba.js';

const DEMOS = {
  tidechart: {
    title: 'Tide Chart',
    wasm: 'demos/tidechart.wasm',
    help: 'Arrow keys or drag scrub time, n jumps to the next tide, s selects a station, d cycles its datums, w the window; or click the curve, the Moon card, and the action bar.',
  },
  skydome: {
    title: 'Sky Dome',
    wasm: 'demos/skydome.wasm',
    help: 'Tab selects the Sun, Moon, planets and navigational stars in turn, arrow keys turn the sky in time, p changes the observatory; or click and drag.',
  },
  celnav: {
    title: 'Celestial Nav',
    wasm: 'demos/celnav.wasm',
    help: 'The fix in 3D beside the tables: v switches between circles of equal altitude on a globe and the sky sphere; e changes the globe between a photograph, a toon Earth in day and night, and plain; arrows or drag orbit, + and - zoom. Tab selects a star; n jumps to now; , and . step time.',
  },
  zodiac: {
    title: 'Zodiac',
    wasm: 'demos/zodiac.wasm',
    help: 'z switches between the tropical and sidereal zodiacs; g swaps the wheel for a band; tab selects a body; arrow keys step days; or click.',
  },
};

const params = new URLSearchParams(window.location.search);
const key = Object.hasOwn(DEMOS, params.get('demo')) ? params.get('demo') : 'tidechart';
const demo = DEMOS[key];

document.title = `${demo.title} — ntalmanac`;
document.getElementById('help').textContent = demo.help;
for (const link of document.querySelectorAll('nav a[data-demo]')) {
  link.classList.toggle('active', link.dataset.demo === key);
}
document.getElementById('restart').addEventListener('click', () => window.location.reload());

const status = document.getElementById('status');
const setStatus = (text) => {
  status.textContent = text;
};

async function start() {
  if (typeof Go !== 'function') {
    throw new Error('wasm_exec.js did not load');
  }

  const controls = document.getElementById('controls');
  const booba = new BoobaTerminal('terminal', {
    fontSize: 15,
    renderer: parseRendererFromURL() ?? 'auto',
    allowOSC7501Actions: true,
    theme: {
      background: '#08101c',
      foreground: '#e4e8ee',
    },
  });
  booba.onStatusChange = (_state, text) => setStatus(text);
  booba.onActionError = (err) => console.warn('booba action error:', err);

  setStatus('Initializing terminal…');
  await booba.init();
  booba.setActionKeyEncoder({
    canEncode: (gesture) => booba.encodeKey(gesture) !== null,
    encode: (gesture) => booba.encodeKey(gesture),
  });
  installActionBar(booba.actions, {
    parent: controls,
    openKeyboard: () => booba.focus(),
    onLayout: () => booba.fitAddon?.fit(),
  });
  if (booba.terminal) {
    installRendererHud(booba.terminal, { parent: document.querySelector('main') });
  }

  setStatus(`Fetching ${demo.wasm}…`);
  const go = new Go();
  const result = await WebAssembly.instantiateStreaming(fetch(demo.wasm), go.importObject);

  setStatus('Starting Go runtime…');
  go.run(result.instance).catch((err) => {
    console.error('Go WASM exited with error:', err);
    setStatus(`Exited: ${err.message}`);
  });

  booba.connectWasm();
  booba.focus();
}

start().catch((err) => {
  console.error(err);
  setStatus(`Error: ${err.message}`);
});
