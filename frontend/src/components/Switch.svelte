<script lang="ts">
  // A switch, the way System Settings draws one: a pill whose knob sits at
  // the right and fills in the ink of the text while the thing is on. One
  // press turns it, and another turns it back, so it never asks first.
  let {
    on,
    label,
    onturn,
  }: {
    on: boolean;
    // What the switch turns on, said to the screen reader, since the
    // switch has no words of its own.
    label: string;
    onturn: (on: boolean) => void;
  } = $props();
</script>

<button class={["quiet switch", { on }]} role="switch" aria-checked={on} aria-label={label} onclick={() => onturn(!on)}
></button>

<style>
  .switch {
    position: relative;
    flex: none;
    width: 30px;
    height: 18px;
    padding: 0;
    border: none;
    border-radius: 9px;
    background: var(--ink-3);
    cursor: pointer;
    transition: background 0.12s ease;
  }

  .switch::after {
    content: "";
    position: absolute;
    top: 2px;
    left: 2px;
    width: 14px;
    height: 14px;
    border-radius: 7px;
    background: var(--muted);
    transition:
      transform 0.12s ease,
      background 0.12s ease;
  }

  .switch.on {
    background: var(--text);
  }

  .switch.on::after {
    transform: translateX(12px);
    background: var(--ink-0);
  }
</style>
