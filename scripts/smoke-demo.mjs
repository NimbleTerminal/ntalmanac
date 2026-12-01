import assert from 'node:assert/strict';
import crypto from 'node:crypto';
import fs from 'node:fs/promises';
import path from 'node:path';
import vm from 'node:vm';

import { decodeActionStatus } from '../web/booba/action_status.js';
import { encodeKey } from '../web/booba/key_encoder.js';
import { TerminalSequenceObserver } from '../web/booba/terminal_sequences.js';

const webDir = path.resolve(import.meta.dirname, '..', 'web');
const wasmExecCode = await fs.readFile(path.join(webDir, 'wasm_exec.js'), 'utf8');

function parseOSC7501Report(payload) {
  const report = { id: '', state: '', app: '', kind: '', message: '' };
  for (const field of payload.split(':')) {
    const eq = field.indexOf('=');
    if (eq < 0) continue;
    const key = field.slice(0, eq);
    const val = field.slice(eq + 1);
    if (key === 'id') report.id = val;
    else if (key === 'state') report.state = val;
    else if (key === 'app') report.app = val;
    else if (key === 'kind') report.kind = val;
    else if (key === 'msg') report.message = Buffer.from(val, 'base64').toString('utf8');
  }
  return report;
}

const sleep = (ms) => new Promise((resolve) => setTimeout(resolve, ms));

async function smokeDemo(name, steps) {
  const wasmBytes = await fs.readFile(path.join(webDir, 'demos', `${name}.wasm`));

  const timers = new Set();
  const makeTimer = (fn, wrap) => (...args) => {
    const handle = fn(...args);
    timers.add(handle);
    return wrap ? wrap(handle) : handle;
  };

  let exitCode = null;
  const ctx = vm.createContext({
    Object,
    Array,
    Function,
    String,
    Number,
    Boolean,
    Symbol,
    Math,
    Date,
    RegExp,
    Error,
    TypeError,
    RangeError,
    SyntaxError,
    URIError,
    EvalError,
    ReferenceError,
    Map,
    Set,
    WeakMap,
    WeakSet,
    Promise,
    Proxy,
    Reflect,
    JSON,
    Intl,
    ArrayBuffer,
    SharedArrayBuffer,
    DataView,
    Int8Array,
    Uint8Array,
    Uint8ClampedArray,
    Int16Array,
    Uint16Array,
    Int32Array,
    Uint32Array,
    Float32Array,
    Float64Array,
    BigInt,
    BigInt64Array,
    BigUint64Array,
    TextEncoder,
    TextDecoder,
    WebAssembly,
    performance,
    crypto: globalThis.crypto ?? crypto.webcrypto,
    console,
    setTimeout: makeTimer(setTimeout),
    clearTimeout: (h) => {
      timers.delete(h);
      clearTimeout(h);
    },
    setInterval: makeTimer(setInterval),
    clearInterval: (h) => {
      timers.delete(h);
      clearInterval(h);
    },
    queueMicrotask,
  });
  ctx.globalThis = ctx;
  ctx.window = ctx;
  ctx.self = ctx;

  vm.runInContext(wasmExecCode, ctx, { filename: 'wasm_exec.js' });
  const go = vm.runInContext('new Go()', ctx);
  go.exit = (code) => {
    exitCode = code;
  };

  let latestStatus = null;
  let totalOutputBytes = 0;

  const observer = new TerminalSequenceObserver({
    lifecycle: () => {},
    osc: (body) => {
      if (body === '7501;?') {
        ctx.bubbletea_write('\x1b]7501;?:state,msg,app\x1b\\');
        return;
      }
      // Respond to standard CSI/OSC queries gracefully; decode OSC 7501 reports.
      if (body.startsWith('7501;')) {
        const report = parseOSC7501Report(body.slice('7501;'.length));
        if (report.state && report.state !== 'clear') {
          const decoded = decodeActionStatus(report);
          if (decoded) {
            latestStatus = decoded;
          }
        }
      }
    },
  });

  const drain = () => {
    if (ctx.bubbletea_exited === true) {
      if (typeof ctx.bubbletea_final === 'string' && ctx.bubbletea_final.length > 0) {
        totalOutputBytes += ctx.bubbletea_final.length;
        observer.scan(ctx.bubbletea_final);
        ctx.bubbletea_final = '';
      }
      return;
    }
    if (typeof ctx.bubbletea_read === 'function') {
      const chunk = ctx.bubbletea_read();
      if (chunk) {
        totalOutputBytes += chunk.length;
        observer.scan(chunk);
        // Reply to Kitty graphics / DA1 capability probes if emitted by ntpicture so picture init completes promptly.
        if (chunk.includes('\x1b_Gi=') && chunk.includes('a=q')) {
          ctx.bubbletea_write('\x1b_Gi=31;OK\x1b\\');
        }
        if (chunk.includes('\x1b[c')) {
          ctx.bubbletea_write('\x1b[?62;4c');
        }
      }
    }
  };

  const waitFor = async (predicate, desc, timeoutMs = 4000) => {
    const deadline = Date.now() + timeoutMs;
    while (Date.now() < deadline) {
      drain();
      if (predicate()) return;
      await sleep(15);
    }
    throw new Error(`${name}: timed out waiting for ${desc} (last summary=${latestStatus?.summary ?? 'none'})`);
  };

  try {
    const { instance } = await WebAssembly.instantiate(wasmBytes, go.importObject);
    const runPromise = go.run(instance);

    await waitFor(() => typeof ctx.bubbletea_read === 'function' && typeof ctx.bubbletea_resize === 'function', 'WASM bridge registration');
    ctx.bubbletea_resize(110, 32);

    await waitFor(() => latestStatus !== null, 'initial OSC 7501 action snapshot');
    assert.ok(totalOutputBytes > 100, `${name}: expected terminal output`);

    for (const step of steps) {
      const prevSummary = latestStatus?.summary ?? '';
      ctx.bubbletea_write(step.input);
      if (step.expectChanged) {
        await waitFor(() => latestStatus && latestStatus.summary !== prevSummary, 'summary change after input');
      } else {
        await waitFor(() => latestStatus?.summary.includes(step.expect), `summary containing "${step.expect}"`);
      }
    }

    const quit = latestStatus.snapshot.actions.find((a) => a.label === 'Quit');
    assert.ok(quit, `${name}: missing Quit action in snapshot`);
    const gesture = quit.keys[quit.preferred ?? 0];
    const encodedQuit = encodeKey(gesture, {});
    assert.ok(encodedQuit, `${name}: failed to encode Quit gesture`);

    ctx.bubbletea_write(encodedQuit);
    await waitFor(() => ctx.bubbletea_exited === true, 'bubbletea_exited');
    await Promise.race([runPromise, sleep(2000)]);
    assert.equal(ctx.bubbletea_exited, true, `${name}: expected bubbletea_exited === true`);
    assert.equal(exitCode ?? 0, 0, `${name}: expected zero exit code, got ${exitCode}`);

    console.log(`smoke-demo ok: ${name} (${latestStatus.snapshot.actions.length} actions, ${totalOutputBytes} bytes rendered)`);
  } finally {
    for (const h of timers) {
      clearTimeout(h);
      clearInterval(h);
    }
  }
}

await smokeDemo('tidechart', [
  // SGR right-click pauses; SGR wheel-down scrubs time; SGR left-click on Moon card cycles datum to MSL.
  { input: '\x1b[<2;55;16M\x1b[<2;55;16m', expect: 'TideChart [PAUSED]:' },
  { input: '\x1b[<65;55;16M\x1b[<65;55;16M', expectChanged: true },
  { input: '\x1b[<0;86;3M\x1b[<0;86;3m', expect: 'datum=MSL' },
  { input: 'w', expect: 'window=72h' },
  { input: 'g', expect: 'view=cells' },
  { input: 's', expect: 'Station search:' },
  { input: '8764311', expect: 'Station search: 1 matches' },
  { input: '\r', expect: 'station=8764311' },
  { input: 'd', expect: 'datum=MSL' },
]);

await smokeDemo('skydome', [
  // SGR right-click pauses; SGR left-click on observatory card cycles to Greenwich; clicking star row selects target.
  { input: '\x1b[<2;30;16M\x1b[<2;30;16m', expect: 'SkyDome [PAUSED]:' },
  { input: '\x1b[<0;75;3M\x1b[<0;75;3m', expect: 'site=Greenwich' },
  { input: '\x1b[<0;75;16M\x1b[<0;75;16m', expect: 'sel=' },
  { input: 'm', expect: 'mag=6.5' },
  { input: 'g', expect: 'view=cells' },
]);

await smokeDemo('celnav', [
  // SGR left-click header pauses. The 3D chart fills the left of the screen and the tables the
  // right, from column 61: the stars header is terminal row 14 (cycles the filter) and the first
  // star is row 15 (selects its sight reduction). e changes the globe from the photograph to the
  // map, and v switches the chart from the globe to the sky.
  { input: '\x1b[<0;10;1M\x1b[<0;10;1m', expect: 'CelNav [PAUSED]:' },
  { input: '\x1b[<0;70;14M\x1b[<0;70;14m', expect: 'filter=horizon' },
  { input: '\x1b[<0;70;15M\x1b[<0;70;15m', expect: 'sel=' },
  { input: 'e', expect: 'earth=toon' },
  { input: 'v', expect: 'view=sphere' },
  { input: 'v', expect: 'view=globe' },
]);

await smokeDemo('zodiac', [
  // SGR left-click header pauses. The wheel is terminal rows 3-23, columns 1-47 (clicking it
  // cycles the zodiac); the body table is to its right, with the Moon on row 5.
  { input: '\x1b[<0;10;1M\x1b[<0;10;1m', expect: 'Zodiac [PAUSED]:' },
  { input: '\x1b[<0;10;3M\x1b[<0;10;3m', expect: 'zodiac=sidereal-Lahiri' },
  { input: 'z', expect: 'zodiac=tropical' },
  { input: '\x1b[<0;60;5M\x1b[<0;60;5m', expect: 'sel=Moon' },
  { input: 'g', expect: 'view=band' },
  { input: 'a', expect: 'zodiac=sidereal-Fagan-Bradley' },
]);
