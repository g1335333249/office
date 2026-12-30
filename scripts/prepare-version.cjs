// A workflow run has one version, even when a failed job is retried.
const fs = require('node:fs')
const line = fs.readFileSync('VERSION', 'utf8').trim()
const version = line + '.' + process.env.GITHUB_RUN_NUMBER
if (
  !/^(0|[1-9]\d*)\.(0|[1-9]\d*)\.(0|[1-9]\d*)$/.test(version) ||
  version.split('.').some((n) => Number(n) > 65535)
)
  throw Error('Invalid Windows product version ' + version)
const config = JSON.parse(fs.readFileSync('desktop/tauri.conf.json', 'utf8'))
config.version = version
fs.writeFileSync('desktop/tauri.conf.json', JSON.stringify(config, null, 2) + '\n')
const manifest = 'desktop/Cargo.toml'
fs.writeFileSync(
  manifest,
  fs.readFileSync(manifest, 'utf8').replace(/^version = ".*"$/m, 'version = "' + version + '"'),
)
fs.appendFileSync(process.env.GITHUB_ENV, 'APP_VERSION=' + version + '\n')
console.log('LanChat v' + version)
