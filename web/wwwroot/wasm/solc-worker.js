/* Smelt Browser Compiler Web Worker (solc-js 0.8.28 + smelt.wasm)
 * Runs 100% client-side in a dedicated worker thread — zero backend required.
 */

const SOLC_URLS = [
  'https://binaries.soliditylang.org/bin/soljson-v0.8.28+commit.7893614a.js',
  'https://cdn.jsdelivr.net/npm/solc@0.8.28/soljson.js',
];

let initPromise = null;
let solcCompile = null;

function postStatus(msg) {
  self.postMessage({ type: 'status', message: msg });
}

async function initSmeltWasm() {
  postStatus('loading smelt.wasm…');
  importScripts('./wasm_exec.js');
  const go = new Go();

  const ready = new Promise((resolve) => {
    self.__onSmeltWasmReady = resolve;
  });

  const resp = await fetch('./smelt.wasm');
  if (!resp.ok) {
    throw new Error('Failed to fetch smelt.wasm (HTTP ' + resp.status + ')');
  }

  let inst;
  try {
    const res = await WebAssembly.instantiateStreaming(resp.clone(), go.importObject);
    inst = res.instance;
  } catch (_) {
    const buf = await resp.arrayBuffer();
    const res = await WebAssembly.instantiate(buf, go.importObject);
    inst = res.instance;
  }

  // Run Go WASM runtime (stays alive via select{})
  go.run(inst).catch((err) => {
    self.postMessage({ type: 'fatal', error: String(err) });
  });
  await ready;
}

async function initSolc() {
  postStatus('loading solc 0.8.28 (browser)…');
  let lastErr = null;
  for (const url of SOLC_URLS) {
    try {
      let resolveInit;
      const runtimeReady = new Promise((res) => { resolveInit = res; });
      self.Module = {
        onRuntimeInitialized() {
          resolveInit();
        },
      };
      importScripts(url);
      if (self.Module && !self.Module.calledRun) {
        await runtimeReady;
      }
      if (self.Module && typeof self.Module.cwrap === 'function') {
        solcCompile = self.Module.cwrap('solidity_compile', 'string', ['string', 'number']);
        return;
      }
    } catch (e) {
      lastErr = e;
    }
  }
  throw new Error('Could not load solc-js compiler: ' + (lastErr ? lastErr.message : 'unknown error'));
}

async function ensureReady() {
  if (!initPromise) {
    initPromise = (async () => {
      await Promise.all([initSmeltWasm(), initSolc()]);
      postStatus('ready (solc 0.8.28 + smelt.wasm)');
    })().catch((err) => {
      initPromise = null;
      throw err;
    });
  }
  return initPromise;
}

self.onmessage = async (ev) => {
  const msg = ev.data || {};
  if (msg.type === 'warmup') {
    try {
      await ensureReady();
      self.postMessage({ type: 'ready' });
    } catch (err) {
      self.postMessage({ type: 'error', id: msg.id, error: String(err && err.message || err) });
    }
    return;
  }

  if (msg.type === 'compile') {
    const t0 = performance.now();
    try {
      await ensureReady();
      postStatus('parsing Solidity AST…');

      const prepRaw = self.__smeltWasm.prepareInput(msg.filename || 'Contract.sol', msg.source || '');
      const prep = JSON.parse(prepRaw);
      if (prep.error) {
        throw new Error(prep.error);
      }

      const solcOut = solcCompile(prep.inputJSON, 0);
      postStatus('running IR passes & Gno codegen…');

      const resRaw = self.__smeltWasm.transpile(
        solcOut,
        prep.metaJSON,
        JSON.stringify(msg.opts || {})
      );
      const res = JSON.parse(resRaw);
      const elapsedMs = Math.round(performance.now() - t0);

      self.postMessage({
        type: 'result',
        id: msg.id,
        elapsedMs,
        report: res.report || null,
        reportText: res.reportText || '',
        files: res.files || [],
        error: res.error || '',
      });
    } catch (err) {
      self.postMessage({
        type: 'result',
        id: msg.id,
        error: String(err && err.message || err),
      });
    }
  }
};
