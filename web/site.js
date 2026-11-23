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
    help: 'Stamford Harbor harmonic tide curve, twilight bands, datum switching (MLLW/MSL/MHW/NAVD88), and Kitty/cell rendering.',
  },
  skydome: {
    title: 'Sky Dome',
    wasm: 'demos/skydome.wasm',
    help: 'Interactive SKY2000 stereographic planisphere (8,884 stars, B-V colors, Sun/Moon/planets) across four observatories.',
  },
  celnav: {
    title: 'Celestial Nav',
    wasm: 'demos/celnav.wasm',
    help: 'Coastal sextant workbench combining NOAA tide state, Aries GHA, navigational planets, and optimal 3-star fixes.',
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
  booba.setActionKeyEncoder((gesture) => booba.encodeKey(gesture));
  installActionBar(booba.actions, {
    parent: controls,
    openKeyboard: () => booba.focus(),
    onLayout: () => booba.fit(),
  });
  if (booba.term) {
    installRendererHud(booba.term, { parent: document.querySelector('main') });
  }

  setStatus(`Fetching ${demo.wasm}…`);
  const go = new Go();
  const result = await WebAssembly.instantiateStreaming(fetch(demo.wasm), go.importObject);

  setStatus('Starting Go runtime…');
  go.run(result.instance).catch((err) => {
    console.error('Go WASM exited with error:', err);
    setStatus(`Exited: ${err.message}`);
  });

  await booba.connectWasm();
  booba.focus();
}

start().catch((err) => {
  console.error(err);
  setStatus(`Error: ${err.message}`);
});
