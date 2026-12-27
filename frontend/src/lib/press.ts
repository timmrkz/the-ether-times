// onePress is the click handler of a button that starts work and stops
// it again, Collect, Find sources, Dictate, Research, Write and Connect,
// and of Cancel where it takes the place of Download. A double
// click is two clicks, and the second would stop, or ask to stop, what
// the first had just started: on Tim's Mac Dictate started and stopped
// 10 ms apart, issue 341, and Collect did the same, issue 227. Report is
// pressed through it too, since the second click would make a second
// report. So only the first click of one presses, and a press from the
// keyboard, whose detail is 0. The browser counts the clicks of one in
// detail, as the Mac counts them, so a second click comes with 2 however
// fast it follows.
export function onePress(act: () => void): (e: { detail: number }) => void {
  return (e) => {
    if (e.detail < 2) act();
  };
}
