// Words marked over the text a card shows, as a highlight of the page,
// CSS.highlights, never as elements round the words: a field typed into
// keeps its text, and a card cut into sentences its own elements. Safari
// has had it since 17.2. The numbers no source states are marked this
// way, lib/unstated.ts, and what a polish changed, lib/polished.ts.

// highlighter is the action that marks an element's text under name, see
// ::highlight(name) in app.css, where at says, a start and an end for
// each mark: again whenever what it is given changes, and as the text is
// typed into. What is given holds the text too, only so a new text marks
// again. The page has one highlight of each name, so it holds the marks
// of every element shown.
export function highlighter<T extends { text: string }>(name: string, at: (text: string, given: T) => [number, number][]) {
  const marks = new Map<HTMLElement, Range[]>();
  const draw = () => {
    if (typeof CSS === "undefined" || !("highlights" in CSS)) return;
    const all = [...marks.values()].flat();
    if (all.length === 0) CSS.highlights.delete(name);
    else CSS.highlights.set(name, new Highlight(...all));
  };
  return (el: HTMLElement, given: T) => {
    const mark = () => {
      marks.set(el, rangesIn(el, (text) => at(text, given)));
      draw();
    };
    mark();
    el.addEventListener("input", mark);
    return {
      update(next: T) {
        given = next;
        mark();
      },
      destroy() {
        el.removeEventListener("input", mark);
        marks.delete(el);
        draw();
      },
    };
  };
}

// rangesIn is the ranges of el's text that at names, across the text
// nodes it is made of.
function rangesIn(el: HTMLElement, at: (text: string) => [number, number][]): Range[] {
  // Most cards have nothing to mark, and end here.
  const spots = at(el.textContent ?? "");
  if (spots.length === 0) return [];
  const nodes: Text[] = [];
  const walk = document.createTreeWalker(el, NodeFilter.SHOW_TEXT);
  for (let n = walk.nextNode(); n; n = walk.nextNode()) nodes.push(n as Text);
  const starts: number[] = [];
  let length = 0;
  for (const n of nodes) {
    starts.push(length);
    length += n.data.length;
  }
  const place = (at: number): [Text, number] => {
    let i = nodes.length - 1;
    while (i > 0 && starts[i] > at) i--;
    return [nodes[i], at - starts[i]];
  };
  return spots.map(([s, e]) => {
    const r = document.createRange();
    r.setStart(...place(s));
    r.setEnd(...place(e));
    return r;
  });
}
