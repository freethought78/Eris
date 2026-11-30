import { mount } from 'svelte'
import './app.css'
import App from './App.svelte'
import TableWindow from './TableWindow.svelte'
import { applyPalette } from './lib/palette.js'

applyPalette() // the chosen colours, before anything is drawn

// "#table?a=server&r=room": a room's table in a window of its own.
const table = location.hash.startsWith('#table?')
mount(table ? TableWindow : App, { target: document.getElementById('app') })
