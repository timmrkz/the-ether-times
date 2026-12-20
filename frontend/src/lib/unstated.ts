// The numbers of a model's draft that none of its sources states, marked
// in red where the card shows them, so Tim takes the rest of the draft
// and leaves them, as he asked on 20 December 2026. Go finds them, see
// unstatedRule in internal/stories, and the card names them as the draft
// writes them.
//
// They are marked as a highlight of the page, CSS.highlights, never as
// elements round the words: the card picked is a field typed into, whose
// text is Tim's to change letter by letter, and a card not picked may be
// cut into sentences of its own. A highlight lies over whatever text
// there is and changes none of it. Safari has had it since 17.2.

// unstatedAt is where each of numbers stands in text, a start and an end
// for each, in the order they come. A number counts only where it stands
// alone: 40,000 is not marked inside 140,000 or 40,000.5.
export function unstatedAt(text: string, numbers: readonly string[]): [number, number][] {
  const out: [number, number][] = [];
  for (const n of numbers) {
    if (!n) continue;
    for (let at = text.indexOf(n); at >= 0; at = text.indexOf(n, at + n.length)) {
      if (alone(text, at, at + n.length)) out.push([at, at + n.length]);
    }
  }
  return out.sort((a, b) => a[0] - b[0]);
}

const wordy = /[\p{L}\p{N}]/u;

function alone(text: string, start: number, end: number): boolean {
  const before = text[start - 1] ?? "";
  const after = text[end] ?? "";
  if (wordy.test(before) || wordy.test(after)) return false;
  // A point or a comma between digits keeps the number going.
  if ((before === "." || before === ",") && /\d/.test(text[start - 2] ?? "")) return false;
  if ((after === "." || after === ",") && /\d/.test(text[end + 1] ?? "")) return false;
  return true;
}

// The marks of every field and card shown, one highlight for all, since
// the page has one of each name.
const marks = new Map<HTMLElement, Range[]>();

function draw() {
  if (typeof CSS === "undefined" || !("highlights" in CSS)) return;
  const all = [...marks.values()].flat();
  if (all.length === 0) CSS.highlights.delete("unstated");
  else CSS.highlights.set("unstated", new Highlight(...all));
}

// rangesIn is the ranges of el's text where numbers stand, across the
// text nodes it is made of.
function rangesIn(el: HTMLElement, numbers: readonly string[]): Range[] {
  if (numbers.length === 0) return [];
  const nodes: Text[] = [];
  const walk = document.createTreeWalker(el, NodeFilter.SHOW_TEXT);
  for (let n = walk.nextNode(); n; n = walk.nextNode()) nodes.push(n as Text);
  const starts: number[] = [];
  let text = "";
  for (const n of nodes) {
    starts.push(text.length);
    text += n.data;
  }
  const place = (at: number): [Text, number] => {
    let i = nodes.length - 1;
    while (i > 0 && starts[i] > at) i--;
    return [nodes[i], at - starts[i]];
  };
  return unstatedAt(text, numbers).map(([s, e]) => {
    const r = document.createRange();
    r.setStart(...place(s));
    r.setEnd(...place(e));
    return r;
  });
}

// unstated is the action that marks numbers in an element's text: again
// whenever what it is given changes, and as it is typed into. text is
// only there so a new text marks again.
export function unstated(el: HTMLElement, given: { numbers: readonly string[]; text: string }) {
  let numbers = given.numbers;
  const mark = () => {
    marks.set(el, rangesIn(el, numbers));
    draw();
  };
  mark();
  el.addEventListener("input", mark);
  return {
    update(next: { numbers: readonly string[]; text: string }) {
      numbers = next.numbers;
      mark();
    },
    destroy() {
      el.removeEventListener("input", mark);
      marks.delete(el);
      draw();
    },
  };
}
