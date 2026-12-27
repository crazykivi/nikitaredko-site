import { Storage } from 'happy-dom'

// Node 25+ enables the WebStorage API by default. Without --localstorage-file
// the native `localStorage` getter returns `undefined`, and vitest's happy-dom
// environment does not install its own Storage (the native properties already
// exist on globalThis, so vitest skips them). That breaks tests relying on
// localStorage/sessionStorage, and the native sessionStorage persists across
// test files within a worker.
//
// On Node < 25 WebStorage is off by default, so vitest installs happy-dom's
// Storage itself and nothing needs to be done here.
const nodeMajor = Number(process.versions.node.split('.')[0])

if (nodeMajor >= 25) {
  Object.defineProperty(globalThis, 'localStorage', {
    value: new Storage(),
    configurable: true,
    writable: true,
    enumerable: true,
  })
  Object.defineProperty(globalThis, 'sessionStorage', {
    value: new Storage(),
    configurable: true,
    writable: true,
    enumerable: true,
  })
}
