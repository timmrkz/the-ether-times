package stories

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"slices"
	"strings"
	"unicode/utf8"

	"ethertimes/engine"
	"ethertimes/engine/runes"
	"ethertimes/internal/store"
)

// Ask is one question to the model: the system turn, the user's turn,
// the JSON Schema the answer is held to, and how it samples.
type Ask struct {
	// Name says which ask it is in the app's log, in the app's own words
	// and never a story's: "the drafts of a story".
	Name string
	// Try is which ask for one answer it is, from 1: a second one says the
	// first did not do.
	Try int
	// Fits says why an answer is none its caller can use, nil when it is
	// one, so the log's line of the ask says how it went, see Fitted. The
	// caller still reads the answer itself.
	Fits func(answer string) error

	System, User string
	// Then is a second question on a User the model has just read for
	// another ask, "" for none, see Messages.
	Then      string
	Schema    string
	MaxTokens int
	// Think is the most tokens the model may think for before its
	// answer, 0 for none. Only the few asks that decide what Tim reads
	// think: thinking costs about a second for every 60 tokens on his
	// Mac, too much for a question asked of every story.
	Think int
	// Seed and Temperature sample the answer, the model's own when Seed
	// is 0 and Temperature nil.
	Seed        int64
	Temperature *float64
	// Choices are the words the answer is made of, when what is wanted is
	// how likely each of them was wherever one stands, not which was
	// written. The Model then gives those odds in place of the answer, a
	// JSON list of a list for each place, in the order of Choices.
	Choices []string
	// Learned has it answered with what the model learned from the stories the
	// user sent, where there is any, see internal/learning. Only the drafts of a
	// story are, since that is what it learns, see Editor.Learns. Wrote is told
	// what it was answered with, "" for the model as it came, and nil tells nobody.
	Learned bool
	Wrote   func(layer string)
	// yields are the parts of User that give way, in order, when the ask
	// is bigger than the model as it is loaded, see fit.
	yields []yield
	// last is the end of User that stays its end, Tim's note in a
	// redraft, see add.
	last string
	// news is the news a drafting's drafts tell, see News, and unstated the
	// numbers of a draft no source states, see unstatedRule. Empty for every
	// other ask.
	news     string
	unstated func(d store.Draft) string
	// tied says each draft was given an answer or a mover to tell, see
	// anglesList and echoed.
	tied bool
}

// Print is a short print of the ask's system turn: two asks of one name
// with one print were given the same standing instructions, the user's
// words from Settings in them too. It says nothing of what they are, so
// the log can hold it. The rest of an ask's wording is the build's.
func (a Ask) Print() string {
	sum := sha256.Sum256([]byte(a.System))
	return hex.EncodeToString(sum[:4])
}

// Fitted is a held to parse, how its caller reads the answer, as try
// number try.
func Fitted[T any](a Ask, try int, parse func(answer string) (T, error)) Ask {
	a.Try = try
	a.Fits = func(answer string) error {
		_, err := parse(answer)
		return err
	}
	return a
}

// thenRead is what the model is taken to have said between User and Then.
const thenRead = "Read."

// Messages is the ask as the language model gets it. Then comes as a turn
// of its own after User, so the server goes on from the copy it kept as
// User ended. Put at the end of User itself, it had the last 512 tokens of
// User read again: the server's copies stand there and at the very end of
// a prompt, and Gemma's window can be cut back to nothing else, see
// checkpoints in engine/language.go.
func (a Ask) Messages() []engine.Message {
	m := []engine.Message{{Role: "system", Content: a.System}, {Role: "user", Content: a.User}}
	if a.Then != "" {
		m = append(m, engine.Message{Role: "assistant", Content: thenRead}, engine.Message{Role: "user", Content: a.Then})
	}
	return m
}

// add is a with more in its user turn, put before last, so what an ask
// again adds, the drafts written already, the copies and echoes left out,
// never comes after Tim's note. Added after it, the note was
// no longer the last the model read before it wrote, issue 208.
func (a Ask) add(more string) Ask {
	// The last place last stands, so an ask whose note was cut or
	// changed still puts what it adds before what is left of it, never
	// after: with last not in User at all, at the end.
	at := strings.LastIndex(a.User, a.last)
	if a.last == "" || at < 0 {
		a.User += more
		return a
	}
	// What is added starts on a line of its own, as it does at the end,
	// and the note keeps the empty line before it.
	a.User = strings.TrimRight(a.User[:at], "\n") + strings.TrimRight(more, "\n") + "\n" + a.User[at:]
	return a
}

// yield is a part of an ask's user turn that may give way so the ask
// fits the model as it is loaded.
type yield struct {
	text string
	// lines gives way a whole line at a time, the last first, and its
	// first line, the head that says what the lines are, once none of
	// the rest is left. A part without lines gives way from its end,
	// letter by letter.
	lines bool
}

// shorter is the part in at most n letters.
func (y yield) shorter(n int) string {
	if runes.Len(y.text) <= n {
		return y.text
	}
	if n < 2 {
		return ""
	}
	if !y.lines {
		return runes.Prefix(y.text, n-2) + "…\n"
	}
	lines := strings.SplitAfter(y.text, "\n")
	keep, size := 0, 0
	for keep < len(lines) && size+runes.Len(lines[keep]) <= n {
		size += runes.Len(lines[keep])
		keep++
	}
	if keep < 2 {
		return ""
	}
	return strings.Join(lines[:keep], "")
}

// fit holds a to the context the model is kept loaded with, giving way
// its yields in order, as far as each must. An ask bigger than that
// loads the model again with twice the room, or finds no memory for it,
// issue 72. What has no yield never gives way: an ask still too big
// once all of them have is asked as it is.
func fit(a Ask) Ask { return fitTo(a, engine.PromptRoom(a.MaxTokens, a.Think)) }

// fitTo is fit with room for that many letters.
func fitTo(a Ask, room int) Ask {
	a.yields = slices.Clone(a.yields)
	for i, y := range a.yields {
		over := runes.Len(a.System) + runes.Len(a.User) + runes.Len(a.Then) - room
		if over <= 0 {
			break
		}
		at := strings.Index(a.User, y.text)
		if y.text == "" || at < 0 {
			continue
		}
		short := y.shorter(runes.Len(y.text) - over)
		a.User = a.User[:at] + short + a.User[at+len(y.text):]
		a.yields[i].text = short
	}
	return a
}

// Model asks the local model and gives what it wrote, engine.Ask in the
// app. What it gives is untrusted text.
type Model func(ctx context.Context, a Ask) (string, error)

// tries is how often the model is asked for an answer that fits, as
// Speaker Trail's judge asks.
const tries = 2

// choiceTokens is the room for an answer that is one of a few choices. It ends
// by itself, and what it takes varies with the white space the model puts
// around it: 15 to 20 tokens as a rule. With room for 20 one answer in twelve
// was cut off before its end, and has no odds then.
const choiceTokens = 80

// ErrNoFit is an answer that did not fit as often as it was asked for:
// twice for a judgement, draftAsks times for a round of drafts.
var ErrNoFit = errors.New("the language model's answer did not fit")

// askFor asks m until parse takes its answer, at most times times.
func askFor[T any](ctx context.Context, m Model, a Ask, parse func(string) (T, error), times int) (T, error) {
	var zero T
	var last error
	for i := range times {
		text, err := m(ctx, Fitted(a, i+1, parse))
		if err != nil {
			return zero, err
		}
		v, err := parse(text)
		if err == nil {
			return v, nil
		}
		last = err
	}
	return zero, fmt.Errorf("%w: %w", ErrNoFit, last)
}

// decode reads answer as the one JSON value into v, with no field v does
// not have and nothing after it.
func decode(answer string, v any) error {
	dec := json.NewDecoder(strings.NewReader(strings.TrimSpace(answer)))
	dec.DisallowUnknownFields()
	if err := dec.Decode(v); err != nil {
		return errors.New("it is not the JSON the schema asks for")
	}
	if dec.More() {
		return errors.New("it wrote more after the JSON")
	}
	return nil
}

// oneLine is text on one line: every run of white space one space, and
// no characters that cannot be written.
func oneLine(s string) string {
	var b strings.Builder
	for _, f := range strings.Fields(s) {
		f = strings.Map(func(r rune) rune {
			if r < ' ' || r == 0x7f || r == utf8.RuneError || (r >= 0x200b && r <= 0x200f) || (r >= 0x2028 && r <= 0x202e) || r == 0xfeff {
				return -1
			}
			return r
		}, f)
		if f == "" {
			continue
		}
		if b.Len() > 0 {
			b.WriteByte(' ')
		}
		b.WriteString(f)
	}
	return b.String()
}

// cut is text on one line, cut at most letters.
func cut(s string, most int) string {
	s = oneLine(s)
	if utf8.RuneCountInString(s) <= most {
		return s
	}
	return string([]rune(s)[:most-1]) + "…"
}

// fingerprint is a short hash of parts, to tell whether what a step read
// changed since.
func fingerprint(parts ...string) string {
	sum := sha256.Sum256([]byte(strings.Join(parts, "\x00")))
	return hex.EncodeToString(sum[:8])
}
