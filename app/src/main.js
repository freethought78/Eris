import { mount } from 'svelte'
import './app.css'
import App from './App.svelte'
import { applyPalette } from './lib/palette.js'

applyPalette() // the chosen colours, before anything is drawn

// "#table?a=server&r=room": a room's table in a window of its own.
// The table (and its drawing engine, PixiJS) loads only when one is opened,
// not with every start.
const table = location.hash.startsWith('#table?')
const target = document.getElementById('app')
if (table) import('./TableWindow.svelte').then((m) => mount(m.default, { target }))
else mount(App, { target })
