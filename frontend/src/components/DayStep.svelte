<script lang="ts">
  // The day of the brief on Today, between the arrows to the brief before
  // and after, and the calendar the date opens: the way back to an
  // earlier brief, as Tim asked on 11 December 2026 in place of the
  // Briefs page. The arrows step from brief to brief, H and L on the
  // keyboard, and the calendar goes to the brief of any day there was
  // one. An earlier brief shows on Today read only, see review.Today's
  // Earlier. The date is the day of the brief, the day of its latest
  // collection, see store.Brief's Day, and a click on it opens the
  // calendar, as Tim asked on 12 December 2026 in place of an icon of a
  // calendar beside it.
  //
  // It stands first in the head of Today's list, left of the search, and
  // nowhere else, as Tim asked on 12 December 2026: in the title bar it
  // stood over every page, Sources and Settings too, and a Mac hides the
  // title bar in full screen.
  //
  // The calendar is bits-ui's, which brings the grid, the roles and the
  // arrow keys, the way the date picker of the Mac moves, and no look.
  // Everything seen here is this file and the tokens in app.css, the
  // panel the lists wear, see Pick.svelte.
  import { onMount } from "svelte";
  import { Calendar, Popover } from "bits-ui";
  import { parseDate, type DateValue } from "@internationalized/date";
  import Icon from "./Icon.svelte";
  import { api, errorText, type Day } from "../lib/api";
  import { briefDate, dayOf } from "../lib/day";
  import { toasts } from "../lib/toast.svelte";
  import { today } from "../lib/today.svelte";

  const t = $derived(today.now);

  // Before the first brief it says today's date, read again each minute
  // so it turns over at midnight.
  let now = $state(new Date());
  onMount(() => {
    const tick = setInterval(() => (now = new Date()), 60_000);
    return () => clearInterval(tick);
  });
  const date = $derived(t?.date || briefDate(now));

  // The group, which the calendar hangs from by its left edge, the edge
  // of the column it stands in.
  let group = $state<HTMLElement | null>(null);

  // The briefs there are, read when the calendar opens, the oldest first.
  let days = $state<Day[]>([]);
  let open = $state(false);
  function opens(next: boolean) {
    open = next;
    if (!next) return;
    api
      .days()
      .then((d) => (days = d))
      .catch((e) => toasts.say("today", errorText(e), { report: true }));
  }

  // The brief of each day, the newest of a day that had two.
  const byDate = $derived(new Map(days.map((d) => [d.date, d.id])));
  const shown = $derived(days.find((d) => d.id === t?.brief));
  const value = $derived(shown ? parseDate(shown.date) : undefined);

  function pick(d: DateValue | undefined) {
    if (!d) return;
    const id = byDate.get(d.toString());
    open = false;
    if (id && id !== t?.brief) today.go(id);
  }
</script>

<div class="step-day" bind:this={group}>
  <button
    class="quiet step"
    aria-label="The brief before"
    title="Show the brief before this one"
    disabled={!t?.prev}
    onclick={() => t?.prev && today.go(t.prev)}><Icon name="back-day" size={14} /></button
  >
  {#if !t?.brief}
    <span class="date num">{date}</span>
  {:else}
    <Popover.Root bind:open={() => open, opens}>
      <Popover.Trigger>
        {#snippet child({ props })}
          <button {...props} class="quiet date num" title="Go to the brief of a day">{date}</button>
        {/snippet}
      </Popover.Trigger>
      <Popover.Portal>
        <!-- Closed, the calendar leaves the keyboard on the page rather
             than give it back to the date, which would then wear the ring
             of focus, as Tim saw and asked away, 12 December 2026. -->
        <Popover.Content sideOffset={6} align="start" customAnchor={group} onCloseAutoFocus={(e) => e.preventDefault()}>
          {#snippet child({ props, wrapperProps, open: shownNow })}
            {#if shownNow}
              <div {...wrapperProps}>
                <!-- Keys pressed in the calendar are the calendar's: none
                     reaches Today behind it, where X would reject the story
                     open. Escape and Tab go on, to close it and leave it. -->
                <div {...props} class="panel days" onkeydown={(e) => e.key !== "Escape" && e.key !== "Tab" && e.stopPropagation()}>
                  <Calendar.Root
                    type="single"
                    {value}
                    onValueChange={pick}
                    placeholder={value}
                    locale="en-GB"
                    weekStartsOn={1}
                    weekdayFormat="short"
                    calendarLabel="The briefs by day"
                    isDateDisabled={(d) => !byDate.has(d.toString())}
                  >
                    {#snippet children({ months, weekdays })}
                      <Calendar.Header>
                        {#snippet child({ props: head })}
                          <div {...head} class="head">
                            <Calendar.PrevButton>
                              {#snippet child({ props: b })}
                                <button {...b} class="quiet step" aria-label="The month before"><Icon name="back-day" size={14} /></button>
                              {/snippet}
                            </Calendar.PrevButton>
                            <Calendar.Heading>
                              {#snippet child({ props: h, headingValue })}<span {...h} class="month">{headingValue}</span>{/snippet}
                            </Calendar.Heading>
                            <Calendar.NextButton>
                              {#snippet child({ props: b })}
                                <button {...b} class="quiet step" aria-label="The month after"><Icon name="next-day" size={14} /></button>
                              {/snippet}
                            </Calendar.NextButton>
                          </div>
                        {/snippet}
                      </Calendar.Header>
                      {#each months as month (month.value.toString())}
                        <Calendar.Grid>
                          {#snippet child({ props: grid })}
                            <table {...grid} class="grid">
                              <Calendar.GridHead>
                                <Calendar.GridRow>
                                  {#each weekdays as w (w)}
                                    <Calendar.HeadCell>
                                      {#snippet child({ props: hc })}<th {...hc} class="weekday">{w.slice(0, 2)}</th>{/snippet}
                                    </Calendar.HeadCell>
                                  {/each}
                                </Calendar.GridRow>
                              </Calendar.GridHead>
                              <Calendar.GridBody>
                                {#each month.weeks as week, i (i)}
                                  <Calendar.GridRow>
                                    {#each week as date (date.toString())}
                                      <Calendar.Cell {date} month={month.value}>
                                        <Calendar.Day>
                                          {#snippet child({ props: d })}
                                            <span {...d} class="day num" title={byDate.has(date.toString()) ? `The brief of ${dayOf(date.toString())}` : undefined}
                                              >{date.day}</span
                                            >
                                          {/snippet}
                                        </Calendar.Day>
                                      </Calendar.Cell>
                                    {/each}
                                  </Calendar.GridRow>
                                {/each}
                              </Calendar.GridBody>
                            </table>
                          {/snippet}
                        </Calendar.Grid>
                      {/each}
                    {/snippet}
                  </Calendar.Root>
                </div>
              </div>
            {/if}
          {/snippet}
        </Popover.Content>
      </Popover.Portal>
    </Popover.Root>
  {/if}
  <button
    class="quiet step"
    aria-label="The brief after"
    title="Show the brief after this one. Today in the sidebar goes to the newest"
    disabled={!t?.next}
    onclick={() => t?.next && today.go(t.next)}><Icon name="next-day" size={14} /></button
  >
</div>

<style>
  /* One control of the head's row, as tall as the others: the arrows
     square, and the date as wide as its words, held together, since the
     three say one thing. */
  .step-day {
    flex: none;
    display: flex;
    align-items: center;
  }

  .step {
    width: var(--control-h);
    padding: 0;
    display: inline-flex;
    align-items: center;
    justify-content: center;
    flex: none;
    color: var(--muted);
  }

  /* The date is a button only by its wash under the pointer and while
     the calendar is open. With no brief it is the words alone, in the
     same room. */
  .date {
    box-sizing: border-box;
    height: var(--control-h);
    display: inline-flex;
    align-items: center;
    padding: 0 var(--control-pad);
    font-weight: 600;
    white-space: nowrap;
  }

  /* No ring of focus on the date, as Tim asked: the wash under the
     pointer and while the calendar is open says it is a button. */
  .date:focus-visible {
    outline: none;
  }

  .date[data-state="open"] {
    background: var(--ink-3);
  }

  .days {
    padding: var(--gap);
  }

  .head {
    display: flex;
    align-items: center;
    justify-content: space-between;
    gap: 8px;
    padding-bottom: 8px;
  }

  /* The arrows of the month are the size of the calendar's own glyphs. */
  .head .step {
    width: 20px;
    height: 20px;
  }

  .month {
    font-weight: 600;
  }

  .grid {
    border-collapse: collapse;
  }

  .weekday {
    width: 28px;
    height: 20px;
    font-size: 11px;
    font-weight: 500;
    color: var(--faint);
    text-align: center;
  }

  .day {
    width: 28px;
    height: 28px;
    display: flex;
    align-items: center;
    justify-content: center;
    border-radius: var(--radius-s);
    font-size: var(--size-s);
    font-weight: 600;
    color: var(--text);
    cursor: default;
  }

  .day:hover:not([data-disabled]) {
    background: var(--lift);
  }

  /* A day with no brief is only the number, in ink 3, the way a button
     that cannot be pressed says so. */
  .day[data-disabled] {
    font-weight: 400;
    color: var(--faint);
  }

  .day[data-outside-month] {
    visibility: hidden;
  }

  /* The day of the brief on Today, chosen the way a row is. */
  .day[data-selected] {
    background: var(--ink-3);
  }

  .day[data-today] {
    box-shadow: inset 0 0 0 1px var(--line);
  }

  .day:focus-visible {
    outline: 2px solid var(--accent);
    outline-offset: -2px;
  }
</style>
