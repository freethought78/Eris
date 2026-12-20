// After packing for Windows: Eris.exe's product version in the same words as
// every other program's and the installer's ("0.22.0"). electron-builder
// writes it as four numbers ("0.22.0.0"), and what SignPath signs has to say
// the same everywhere (DESIGN.md 16.32). Runs before the installer is made.
const fs = require('node:fs')
const path = require('node:path')

module.exports = async ({ electronPlatformName, appOutDir, packager }) => {
  if (electronPlatformName !== 'win32') return
  const { NtExecutable, NtExecutableResource, Resource } = require('resedit')
  const file = path.join(appOutDir, packager.appInfo.productFilename + '.exe')
  const exe = NtExecutable.from(fs.readFileSync(file))
  const res = NtExecutableResource.from(exe)
  const vi = Resource.VersionInfo.fromEntries(res.entries)[0]
  vi.setStringValues(vi.getAllLanguagesForStringValues()[0], { ProductVersion: packager.appInfo.version })
  vi.outputToResourceEntries(res.entries)
  res.outputResource(exe)
  fs.writeFileSync(file, Buffer.from(exe.generate()))
}
