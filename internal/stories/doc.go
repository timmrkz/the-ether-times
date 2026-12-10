// Package stories is what becomes of the items of a brief before Tim's
// review, see the spec's Stories, Judge and Simulate: the items grouped
// into stories, each story judged by the local model, and the brief
// picked several times by simulated editors, whose votes give each story
// its default and the brief its order. It is the one writer of what the
// model makes of a story: its items, headline, section, judgement,
// votes, default and whether it is covered. What Tim makes of one, his
// decision, its place in the brief and his note, is internal/review's.
//
// The model is asked through Model, so the package knows nothing of how
// it runs, and a test answers for it. Every answer is untrusted text,
// read by a parser made for it and fuzzed.
package stories
