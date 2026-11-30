import { mount } from 'svelte'
import './app.css'
import App from './App.svelte'
import TableWindow from './TableWindow.svelte'

// "#table?a=server&r=room": a room's table in a window of its own.
const table = location.hash.startsWith('#table?')
mount(table ? TableWindow : App, { target: document.getElementById('app') })
