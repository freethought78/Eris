// Eris Test (DESIGN.md 16.37): the app built as the test track. It installs
// beside Eris (its own id, name and folder) and rolls with every release
// candidate: its updater reads the rolling "test" pre-release's files
// (test.yml, test-linux.yml), which stable apps never read.
//
//   npx electron-builder --config builder-test.cjs ...   (tools/release.sh X.Y.Z-rc.N)
const base = require('./package.json').build

module.exports = {
  ...base,
  appId: 'net.eris.test',
  productName: 'Eris Test',
  extraMetadata: { name: 'eris-test', productName: 'Eris Test', erisTrack: 'test' },
  nsis: { ...base.nsis, artifactName: 'Eris-Test-Setup-${version}.${ext}' },
  linux: { ...base.linux, artifactName: 'Eris-Test-${version}.${ext}' },
  detectUpdateChannel: false,
  publish: [{ provider: 'generic', url: 'https://github.com/freethought78/Eris/releases/download/test', channel: 'test' }],
}
