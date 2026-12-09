<script lang="ts">
  // The Controls and motion artboard, docs/mockups/motion.py, built from
  // the app's own components and stylesheet, so the two can be laid side
  // by side: the buttons in every state, and the four marks of work in
  // hand, the waiting rule, the working rule, the ring and the count, with
  // the run-down of a toast beside them. Work lands here the way the
  // artboard's script lands it, unevenly, and starts over once it is done.
  //
  // This is preview material. It is never built into the app.
  import { onMount } from "svelte";
  import Count from "../../src/components/Count.svelte";
  import Ring from "../../src/components/Ring.svelte";
  import Rule from "../../src/components/Rule.svelte";
  import RunDown from "../../src/components/RunDown.svelte";

  let share = $state(0);
  let done = $state(false);
  // A new run-down each time the last one ran out.
  let round = $state(0);

  // Mostly small steps, sometimes a pause, now and then a big jump, as
  // the artboard's step() does. Full, it rests and starts over.
  onMount(() => {
    let timer = 0;
    const step = () => {
      if (done) {
        share = 0;
        done = false;
        timer = window.setTimeout(step, 500);
        return;
      }
      const r = Math.random();
      const gain = r < 0.15 ? 0 : r < 0.85 ? 0.02 + Math.random() * 0.07 : 0.12 + Math.random() * 0.1;
      share = Math.min(1, share + gain);
      done = share >= 1;
      timer = window.setTimeout(step, done ? 2200 : r < 0.15 ? 900 + Math.random() * 700 : 220 + Math.random() * 520);
    };
    timer = window.setTimeout(step, 600);
    return () => clearTimeout(timer);
  });

  const count = $derived(Math.round(share * 138));
  const left = $derived(Math.max(1, Math.round((1 - share) * 40)));
</script>

<main>
  <h1>Controls and motion</h1>

  <h2>Buttons, one word each</h2>
  <div class="states">
    <div class="state">
      <span>Rest</span><button class="primary">Publish</button><button>Redraft</button>
    </div>
    <div class="state">
      <span>Hover, pressed and focus</span><button class="primary">Publish</button><button>Redraft</button>
    </div>
    <div class="state">
      <span>Disabled</span><button class="primary" disabled>Publish</button><button disabled>Redraft</button>
    </div>
    <div class="state">
      <span>Working</span><button class="primary" disabled><Ring />Publish</button><button disabled
        ><Ring />Redraft</button
      >
    </div>
    <div class="state">
      <span>Done</span><button><Ring done />Sent</button>
    </div>
  </div>

  <h2>Progress, where the life is</h2>
  <div class="progress">
    <section>
      <h3>Rule, waiting</h3>
      <div class="card"><div class="item"><span>ethresear.ch</span><span class="muted">Waiting</span><Rule /></div></div>
    </section>
    <section>
      <h3>Rule, working</h3>
      <div class="card">
        <div class="item">
          <span>Simulations</span><span class="muted"
            >{#key done}<Count text={done ? "Done" : `${Math.round(share * 8)} of 8`} />{/key}</span
          ><Rule fraction={share} />
        </div>
      </div>
    </section>
    <section>
      <h3>Ring</h3>
      <div class="rings">
        <span><Ring size={18} /> waiting</span>
        <span><Ring size={18} fraction={share} done={done} /> <Count text={done ? "Done" : `${Math.round(share * 100)} %`} /></span>
      </div>
    </section>
    <section>
      <h3>Count</h3>
      <p>
        {#if done}All 138 collected{:else}<Count text="Collecting {count} of 138" />
          <span class="muted"><Count text="· {left} s left" /></span>{/if}
      </p>
    </section>
    <section>
      <h3>Run-down</h3>
      <div class="card">
        {#key round}
          <div class="item">
            <span>A toast</span><RunDown drain={10} onend={() => round++} />
          </div>
        {/key}
      </div>
    </section>
  </div>
</main>

<style>
  main {
    display: flex;
    flex-direction: column;
    gap: 22px;
    padding: 32px;
  }

  h1 {
    margin: 0;
    font: 700 28px/1.1 "Libre Caslon Text", serif;
  }

  h2 {
    margin: 0;
    font: 600 11px var(--sans, inherit);
    letter-spacing: 0.06em;
    text-transform: uppercase;
    color: var(--faint);
  }

  h3 {
    margin: 0 0 12px;
    font-size: 13px;
  }

  .states {
    display: flex;
    gap: 32px;
  }

  .state {
    display: flex;
    flex-direction: column;
    gap: 10px;
    align-items: flex-start;
    font-size: 12px;
    color: var(--muted);
  }

  .progress {
    display: grid;
    grid-template-columns: repeat(5, minmax(0, 1fr));
    gap: 16px;
  }

  .item {
    display: flex;
    justify-content: space-between;
    padding: 12px 14px;
  }

  .muted {
    color: var(--faint);
  }

  .rings {
    display: flex;
    gap: 22px;
    align-items: center;
    font-size: 12px;
  }

  .rings span {
    display: flex;
    gap: 8px;
    align-items: center;
  }
</style>
