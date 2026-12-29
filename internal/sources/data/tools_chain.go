package data

import (
	"cmp"
	"context"
	"errors"
	"math"
	"net/http"
	"slices"
	"strings"
	"time"

	"ethertimes/internal/store"
)

// The tools that say why a number moved, and those that read a chain itself.

// thing is the handle as what a tool is asked about.
func (h handle) thing() Thing {
	kind := Address
	if h.tx() {
		kind = Transaction
	}
	return Thing{kind, h.chain + "/" + h.id, cutHash(h.id)}
}

// handleOf is the handle a thing of either kind was made from.
func handleOf(t Thing) (handle, bool) {
	chain, id, _ := strings.Cut(t.Key, "/")
	_, ok := chainNodes[chain]
	return handle{chain: chain, id: id}, handleID.MatchString(id) && (ok || chain == "ethereum")
}

var (
	errNoDays  = errors.New("its days could not be read")
	errNoBlock = errors.New("its blocks could not be read")
)

// chainTools is the tools of this file, asked through client.
func chainTools(client *http.Client, now func() time.Time) []Tool {
	onChain := func(ctx context.Context, q Question) Answer { return handleSays(ctx, client, q, now()) }
	return []Tool{
		{Name: "a transaction", Answers: "What a transaction did, who sent what to whom and what it was worth.", Of: Transaction, Ask: onChain},
		{Name: "an address", Answers: "What an address or a wallet received and sent, when, from whom and what it was worth.", Of: Address, Ask: onChain},
		{Name: "who moved a chain", Answers: "Who made the transactions of a chain rise or fall, which accounts and contracts.", Of: Chain,
			Ask: func(ctx context.Context, q Question) Answer { return whoMoved(ctx, client, q, now()) }},
		{Name: "what moved with a chain", Answers: "Which apps made a chain busier or quieter this week, and which other chains moved the same way.", Of: Chain,
			Ask: func(ctx context.Context, q Question) Answer { return movedWith(ctx, client, q, now()) }},
		{Name: "what filled the blocks", Answers: "Why gas on Ethereum was expensive on a day, what filled its blocks.", Of: Chain,
			Ask: func(ctx context.Context, q Question) Answer { return filledBlocks(ctx, client, q, now()) }},
		{Name: "who bought into a fund", Answers: "Who bought into a fund of tokenized assets or sold out of it in the last month.", Of: App,
			Ask: func(ctx context.Context, q Question) Answer { return whoBought(ctx, client, q, now()) }},
	}
}

// ended is the answer for a reading of a chain that says lines on page, or none:
// how is how it ended, one of the senders kinds.
func ended(how string, lines []string, page, by string, at time.Time) Answer {
	lines = slices.DeleteFunc(lines, func(l string) bool { return strings.TrimSpace(l) == "" })
	if len(lines) == 0 {
		ending, _, _ := strings.Cut(how, ", ")
		switch ending {
		case sendersOtherwise, sendersNobody, sendersRead, "":
			return Answer{Outcome: Nothing}
		}
		return Answer{Outcome: NotRead, Why: how}
	}
	out := Answer{Outcome: Said}
	for _, l := range lines {
		out.Says = append(out.Says, Sentence{l, page, by, at})
	}
	return out
}

// handleSays is what the chain says of a transaction or an address. The words of
// the question say which coins and which other addresses the story speaks of.
func handleSays(ctx context.Context, client *http.Client, q Question, now time.Time) Answer {
	h, ok := handleOf(q.About)
	if !ok || !h.tx() && h.chain != "ethereum" {
		return Answer{Outcome: Nothing}
	}
	within, stop := context.WithTimeout(ctx, namedWait)
	defer stop()
	r := newNamedReader(within, client, coinsNamed([]string{q.Words}))
	r.from, r.among = q.From, map[string]bool{}
	for _, o := range handlesOf([]string{q.Words}, nil, linkIn.FindAllString(q.Words, -1)) {
		r.among[o.id] = true
	}
	r.reach(h.chain)
	page := "https://etherscan.io"
	if h.chain != "ethereum" {
		page = chainNodes[h.chain].explorer
	}
	read, path := r.address, "/address/"
	if h.tx() {
		read, path = r.transaction, "/tx/"
	}
	line, whole := read(h)
	how := OnChainRead
	if !whole {
		how = sendersNoAnswer + r.heard.said()
	}
	return ended(how, []string{line}, page+path+h.id, chainCalled(h.chain), day(now))
}

// weekMoved is how the transactions of a chain moved in the week q asks about,
// and false with the answer where there is no move worth asking who made it.
func weekMoved(fetch func(string) ([]byte, error), q Question, now time.Time) (asked, Course, Answer, bool) {
	if !slug.MatchString(q.About.Key) {
		return asked{}, Course{}, Answer{Outcome: Nothing}, false
	}
	k := growthepie.kinds["txcount"]
	body, err := fetch(k.address(q.About.Key))
	if err != nil {
		return asked{}, Course{}, failed(err), false
	}
	points, err := k.parse(body)
	if err != nil {
		return asked{}, Course{}, failed(err), false
	}
	s := Daily(points, k.unit)
	at := q.lastDay(now)
	v, ok := lastDays(s, at, 2*week)
	if !ok {
		// The dashboard has a day a little after it is over.
		at = at.AddDate(0, 0, -1)
		if v, ok = lastDays(s, at, 2*week); !ok {
			return asked{}, Course{}, notRead(errNoDays), false
		}
	}
	was, is := total(v[:week]), total(v[week:])
	if was <= 0 || math.Abs(is/was-1) < courseLeast {
		return asked{}, Course{}, Answer{Outcome: Nothing}, false
	}
	m := asked{at: at, days: week, share: is/was - 1, up: is > was, chain: q.About.Name}
	return m, courseOfDays(s, m), Answer{}, true
}

func whoMoved(ctx context.Context, client *http.Client, q Question, now time.Time) Answer {
	get, _ := askers(ctx, client)
	fetch := once(get)
	m, course, none, ok := weekMoved(fetch, q, now)
	if !ok {
		return none
	}
	says, how := senders(ctx, client, fetch, "growthepie.com", "txcount", q.About.Key, m, course)
	if how == sendersFewRead {
		return notRead(errNoBlock)
	}
	lines := strings.Split(cmp.Or(says.who, says.nobody), "\n")
	for i, l := range lines {
		// Each has to stand without the others.
		if l != "" && !strings.Contains(l, q.About.Name) {
			lines[i] = "On " + q.About.Name + ": " + l
		}
	}
	return ended(how, lines, says.page.URL, "the chain's own blocks", m.at)
}

func movedWith(ctx context.Context, client *http.Client, q Question, now time.Time) Answer {
	get, _ := askers(ctx, client)
	m, _, none, ok := weekMoved(once(get), q, now)
	if !ok {
		return none
	}
	pages, read := movers(anyMost(ctx, client), "txcount", q.About.Key, m)
	if len(pages) == 0 && len(read.byDay) == 0 {
		return notRead(errNoDays)
	}
	return pagesSaid(pages, growthepie.Name, m.at)
}

func filledBlocks(ctx context.Context, client *http.Client, q Question, now time.Time) Answer {
	if q.About.Key != "ethereum" {
		return Answer{Outcome: Nothing}
	}
	get, _ := askers(ctx, client)
	at := day(now)
	if !q.To.IsZero() && q.To.Before(at) {
		at = day(q.To)
	}
	page, ok := spikeBreakdown(once(get), tracing(ctx, client), at)
	if !ok {
		return Answer{Outcome: Nothing}
	}
	return pagesSaid([]store.Linked{page}, "ultrasound.money", at)
}

func whoBought(ctx context.Context, client *http.Client, q Question, now time.Time) Answer {
	get, _ := askers(ctx, client)
	says, how := fundOf(ctx, client, once(get), anyMost(ctx, client), "protocol-fees", q.About.Key, asked{at: q.lastDay(now), days: monthDays, up: true})
	return ended(how, append(strings.Split(says.who, "\n"), says.size), llamaProtocolPage(q.About.Key), "the chain", q.lastDay(now))
}

// pagesSaid is what pages say, a paragraph each.
func pagesSaid(pages []store.Linked, by string, at time.Time) Answer {
	out := Answer{Outcome: Nothing}
	for _, p := range pages {
		for line := range strings.SplitSeq(p.Text, "\n") {
			if line != "" {
				out.Outcome, out.Says = Said, append(out.Says, Sentence{line, p.URL, by, at})
			}
		}
	}
	return out
}
