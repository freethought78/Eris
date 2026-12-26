<script>
  // What's in a settings window (windows.js): Settings, or one server's
  // (server), with the right-click menu and the question box its panels use.
  import Settings from './Settings.svelte'
  import ServerSettings from './ServerSettings.svelte'
  import ContextMenu from './ContextMenu.svelte'
  import AskBox from './AskBox.svelte'

  let { win, rest, server = false } = $props() // rest: what it's given (App.svelte)
</script>

{#if server}<ServerSettings {...rest} own {win} />{:else}<Settings {...rest} own {win} />{/if}
<ContextMenu {win} />
<AskBox {win} />
