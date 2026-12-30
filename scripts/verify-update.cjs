// Verify the release bytes and signed comment with the same public key shipped in the client.
// The Tauri CLI emits a base64-wrapped minisign detached signature (ED, BLAKE2b prehash).
const { createHash, verify, createPublicKey } = require('node:crypto')
const { readFileSync } = require('node:fs')
const assert = require('node:assert/strict')
const config = require('../desktop/tauri.conf.json')
const file = process.argv[2]
const unwrap = (value) => Buffer.from(value.trim(), 'base64').toString().trimEnd().split(/\r?\n/)
const pk = Buffer.from(unwrap(config.plugins.updater.pubkey)[1], 'base64')
const [, line, comment, globalSig] = unwrap(readFileSync(file + '.sig', 'utf8'))
const sig = Buffer.from(line, 'base64')
assert.equal(pk.length, 42)
assert.equal(sig.length, 74)
assert.equal(sig.subarray(0, 2).toString(), 'ED')
assert.deepEqual(sig.subarray(2, 10), pk.subarray(2, 10))
const key = createPublicKey({
  format: 'jwk',
  key: { kty: 'OKP', crv: 'Ed25519', x: pk.subarray(10).toString('base64url') },
})
const digest = createHash('blake2b512').update(readFileSync(file)).digest()
const signature = sig.subarray(10)
assert(verify(null, digest, key, signature), 'Invalid installer signature')
const prefix = 'trusted comment: '
assert(comment.startsWith(prefix))
const trusted = comment.slice(prefix.length)
assert(
  verify(null, Buffer.concat([signature, Buffer.from(trusted)]), key, Buffer.from(globalSig, 'base64')),
  'Invalid version signature',
)
assert.deepEqual(
  trusted.split('\t').filter((s) => s.startsWith('version:')),
  ['version:' + config.version],
)
console.log('Verified signed installer v' + config.version)
