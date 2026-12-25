<script>
  // What's in Settings' own window (windows.js): Settings, with the
  // right-click menu and the question box its panels use.
  import Settings from './Settings.svelte'
  import ContextMenu from './ContextMenu.svelte'
  import AskBox from './AskBox.svelte'

  let { win, rest } = $props() // rest: Settings' own (App.svelte)
</script>

<Settings {...rest} own />
<ContextMenu {win} />
<AskBox {win} />
