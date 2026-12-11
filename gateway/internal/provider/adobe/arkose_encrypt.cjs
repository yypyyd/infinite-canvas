// Offline computation only. HTTP and account credentials stay in the Go client.
// Persistent NDJSON worker: compiles the Arkose SDK once per sourceKey and
// reuses the warm VM sandbox across requests (~1-2ms instead of 150-350ms).
const vm = require('node:vm');
const readline = require('node:readline');
const { webcrypto } = require('node:crypto');

const MARKER = ',Pn=n(4166),In=n(2389)';
let cached = null; // { sourceKey, publicKey, sandbox, versionHash }

function compileSDK(sourceKey, source, publicKey, userAgent) {
  if (!source || !source.includes(MARKER)) throw Error('unsupported SDK');
  // Resolve the function used by the SDK's own fingerprint submission path.
  // Minified names change between releases (xn became Rn); do not pin one.
  const calls = [...source.matchAll(/,([A-Za-z_$][\w$]*)\([A-Za-z_$][\w$]*,[A-Za-z_$][\w$]*,[A-Za-z_$][\w$]*\.publicKey\);case \d+:if\([^;]*?\.data,[^;]*?\.timestamp,/g)];
  const encryptNames = [...new Set(calls.map(match => match[1]))];
  if (encryptNames.length !== 1) throw Error('unsupported SDK encryption entry');
  // Stop before the UI bootstraps. Only the SDK serialization/encryption is used.
  const isolatedSource = source.replace(
    MARKER,
    `;window.__encrypt=${encryptNames[0]};window.__hash=le.K;window.__build=O.jt;window.__version=O.i8;return;var Pn=n(4166),In=n(2389)`,
  );
  class Element {
    matches() { return false; }
    closest() { return null; }
    getAttribute(key) { return key === 'src' ? this.src : null; }
  }
  const script = Object.assign(new Element(), {
    src: `https://arks-client.adobe.com/v2/${publicKey}/api.js`,
    dataset: { callback: 'setupDetection' },
  });
  const document = {
    currentScript: script,
    getElementsByTagName: name => name === 'script' ? [script] : [],
    querySelector: () => null,
    querySelectorAll: () => [],
    createElement: () => Object.assign(new Element(), { style: {}, setAttribute() {}, appendChild() {} }),
    addEventListener() {}, documentElement: {}, body: {},
  };
  const sandbox = {
    document, Element, location: new URL('https://firefly.adobe.com/generate/image'),
    navigator: { userAgent, language: 'en-US' },
    crypto: webcrypto, TextEncoder, TextDecoder, URL, URLSearchParams, Uint8Array, ArrayBuffer,
    btoa: value => Buffer.from(value, 'binary').toString('base64'),
    atob: value => Buffer.from(value, 'base64').toString('binary'),
    setTimeout, clearTimeout, addEventListener() {}, performance,
    console: { log() {}, warn() {}, error() {} },
  };
  sandbox.window = sandbox;
  sandbox.self = sandbox;
  vm.createContext(sandbox);
  vm.runInContext(isolatedSource, sandbox, { timeout: 5000 });
  if (typeof sandbox.__encrypt !== 'function' || typeof sandbox.__hash !== 'function') {
    throw Error('unsupported SDK exports');
  }
  const versionMatch = source.match(/u="([a-f0-9]{32})",s="script"/);
  cached = {
    sourceKey,
    publicKey,
    sandbox,
    versionHash: versionMatch ? versionMatch[1] : '',
  };
}

function writeLine(payload) {
  return new Promise((resolve, reject) => {
    // Wait for the asynchronous pipe flush callback so responses larger than
    // the OS pipe buffer (e.g. >8 KB on Linux) are never truncated.
    process.stdout.write(JSON.stringify(payload) + '\n', err => (err ? reject(err) : resolve()));
  });
}

async function handleRequest(rawLine) {
  let stage = 'sdk';
  try {
    const req = JSON.parse(rawLine);
    const { sourceKey, source, profile, userAgent, publicKey } = req;
    if (!cached || cached.sourceKey !== sourceKey || cached.publicKey !== publicKey) {
      if (!source) {
        await writeLine({ ok: false, stage: 'need_source' });
        return;
      }
      compileSDK(sourceKey, source, publicKey, userAgent);
    }
    stage = 'encrypt';
    const { sandbox, versionHash } = cached;
    sandbox.navigator.userAgent = userAgent;
    const sessionID = webcrypto.randomUUID();
    const fields = profile.find(item => item.key === 'enhanced_fp').value;
    for (const field of fields) {
      if (field.key === '4b4b269e68') field.value = sessionID;
      if (field.key === 'lfasdgs') field.value = sandbox.__build;
    }
    if (versionHash) {
      const versionField = fields.find(item => item.key === '6a62b2a558');
      if (versionField) versionField.value = versionHash;
    }
    profile.find(item => item.key === 'n').value = Buffer.from(String(Math.floor(Date.now() / 1000))).toString('base64');
    const features = profile.find(item => item.key === 'fe').value;
    profile.find(item => item.key === 'f').value = sandbox.__hash(features.join(';'));
    profile.find(item => item.key === 'ife_hash').value = sandbox.__hash(features.join(', '), 38);
    const encrypted = await sandbox.__encrypt(profile, 'https://arks-client.adobe.com', publicKey);
    if (typeof encrypted?.data !== 'string' || encrypted.data.length < 100 || !encrypted.timestamp) {
      throw Error('invalid SDK result');
    }
    await writeLine({
      ok: true,
      result: { ...encrypted, sessionID, buildID: sandbox.__build, version: sandbox.__version },
    });
  } catch (err) {
    await writeLine({ ok: false, stage, error: err && err.message ? err.message : 'failed' });
  }
}

const rl = readline.createInterface({ input: process.stdin, crlfDelay: Infinity });
let chain = Promise.resolve();
rl.on('line', line => {
  if (!line || line.length > 3 * 1024 * 1024) return;
  chain = chain.then(() => handleRequest(line)).catch(() => process.exit(1));
});
rl.on('close', () => {
  chain.finally(() => process.stdout.write('', () => process.exit(0)));
});
