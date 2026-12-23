package data

import (
	"encoding/json"
	"fmt"
	"strconv"
	"strings"
	"time"

	"ethertimes/internal/store"
)

// The addresses of Blobscan's answers the reader reads, and its page of
// statistics. One answer holds every day since blobs began on 13 March
// 2024 of the three numbers the reader reads, so the three places of
// the site read it once a walk. Blobscan serves a day a point over all
// that time only for every blob together, and each rollup's by the day
// for 180 days at most, too short for the rules of a chart, so the
// rollups are a board, from their last 90 days.
const (
	blobscanDays = "https://api.blobscan.com/stats/timeseries?timeFrame=All&granularity=day&metrics=totalBlobs,totalBlobBaseFee,blobSpaceTargetUtilization"
	blobscanPage = "https://blobscan.com/stats"
	// blobscanRollups is the blobs of each rollup a day, over the last
	// 90 days, about 22 KB.
	blobscanRollups = "https://api.blobscan.com/stats/timeseries?timeFrame=90d&granularity=day&metrics=totalBlobs&rollups=all"
)

// blobscanChart is a kind of place of Blobscan: one metric of its days,
// in Ethereum's blobs together, each value times scale, so wei are ETH
// and a share is a percent.
func blobscanChart(metric string, scale float64, unit, flow string, floor float64, name string) kind {
	return kind{address: fixedAddress(blobscanDays), page: fixedAddress(blobscanPage),
		name: named(name), unit: unit, flow: flow, least: floor, parse: parseBlobscan(metric, scale)}
}

// blobscanRead is blobscanChart read by the rules r.
func blobscanRead(r rules, metric string, scale float64, unit, flow string, floor float64, name string) kind {
	k := blobscanChart(metric, scale, unit, flow, floor, name)
	k.rules = &r
	return k
}

// burnRules is how the rules read the ETH blob fees burn: as a
// dashboard's number, but a move only from half an ETH a week, since a
// week of near nothing makes any week a rise of millions of percent.
var burnRules = rules{spans: dashboard.spans, from: 0.5}

// shareRules is how the rules read the share of the target used: only
// where it rose to, a record, a year's high or a round number passed,
// and never a move. A fork that raises the target cuts the share the
// same day, which a fall or a record low would tell as demand that
// fell. A week over 100 % after a year under it is its highest in a
// year.
var shareRules = rules{rises: true}

// blobscan is Blobscan, which indexes every blob posted to Ethereum: the
// blobs posted, the ETH their fees burned, how much of the blob space
// Ethereum aims for they used, and the rollups by the blobs they
// posted, every place on every walk, as the
// user asked on 21 December 2026, since blobs are a measure of what
// Ethereum is asked to do. Its places are named as growthepie names
// those of Ethereum's blobs, kind and subject, so the week growthepie
// shows too is one story with the numbers of both, which confirm each
// other, as the user asked on 21 December 2026, see stories.keys.
var blobscan = site{
	Address: "https://blobscan.com",
	Name:    "Blobscan",
	Section: "protocol",
	kinds: map[string]kind{
		"da_blob_count": blobscanChart("totalBlobs", 1, Count, Sum, 0,
			"Weekly blobs posted to Ethereum"),
		// The fee of a blob is burned whole. It was 0.45 to 11.45 ETH a
		// week from 8 November to 17 December 2026, and over 90 ETH on a
		// few days of 2024 and 2025, while blobs filled their target.
		"da_fees_paid": blobscanRead(burnRules, "totalBlobBaseFee", 1e-18, ETH, Sum, 1,
			"Weekly ETH burned by blob fees"),
		// The share of the target the blobs of a day filled: the fee of a
		// blob rises while blocks hold more than the target, so a week
		// over 100 % is a week blob space is in demand.
		"da_target_used": blobscanRead(shareRules, "blobSpaceTargetUtilization", 100, Percent, Mean, 1,
			"Share of the blob target used, weekly average"),
		"da_consumers": {address: fixedAddress(blobscanRollups), boards: blobscanBoards,
			board: func(string) string { return blobscanBoard }, bar: blobscanBar},
	},
	fixed: []store.Place{
		{Kind: "da_blob_count", Subject: blobscanLayer, Name: "Blobs posted to Ethereum"},
		{Kind: "da_fees_paid", Subject: blobscanLayer, Name: "ETH burned by blob fees"},
		{Kind: "da_target_used", Subject: blobscanLayer, Name: "Share of the blob target used"},
		{Kind: "da_consumers", Subject: blobscanLayer, Name: "Rollups by blobs posted"},
	},
	// 1: its places named as growthepie names Ethereum's blobs. 2: the
	// rollups by blobs posted.
	version: 2,
	unread: []string{
		"Blob fees in dollars",
		"Share of the most blob space used",
		"Blob size and how full blobs are",
		"Blob transactions and senders",
		"Blob gas price",
	},
}

// blobscanLayer is the subject of Blobscan's places, growthepie's key of
// Ethereum's blobs as a layer of data availability.
const blobscanLayer = "da_ethereum_blobs"

// blobscanMost is the most days an answer may hold: blobs began on 13
// March 2024, so a hundred years of days is a broken answer.
const blobscanMost = 366 * 100

// blobscanAnswer is an answer of Blobscan's /stats/timeseries: its
// days, newest first, and its series, each of every blob together, its
// type global, or of one rollup, by its name, whose values by metric
// start at the day startTimestampIdx names.
type blobscanAnswer struct {
	Data struct {
		Granularity string      `json:"granularity"`
		Timestamps  []time.Time `json:"timestamps"`
		Series      []struct {
			Dimension struct {
				Type string `json:"type"`
				Name string `json:"name"`
			} `json:"dimension"`
			Start   int                          `json:"startTimestampIdx"`
			Metrics map[string][]json.RawMessage `json:"metrics"`
		} `json:"series"`
	} `json:"data"`
}

// readBlobscan reads an answer of Blobscan's /stats/timeseries, held to
// days and to no more of them than blobscanMost.
func readBlobscan(doc []byte) (blobscanAnswer, error) {
	var v blobscanAnswer
	if err := decode(doc, &v); err != nil {
		return v, err
	}
	if v.Data.Granularity != "day" {
		return v, fmt.Errorf("its values are a %q each, not a day", short(v.Data.Granularity))
	}
	if len(v.Data.Timestamps) > blobscanMost {
		return v, fmt.Errorf("it holds %d days, more than %d", len(v.Data.Timestamps), blobscanMost)
	}
	return v, nil
}

// blobscanSpan says whether n values from the day start names run past
// v's days.
func blobscanSpan(v blobscanAnswer, start, n int) error {
	if start < 0 || start > len(v.Data.Timestamps)-n {
		return fmt.Errorf("its %d values from day %d run past its %d days", n, start, len(v.Data.Timestamps))
	}
	return nil
}

// blobscanDaily is values, a series of v from the day start names on,
// older day by older day, each times scale, a day of null 0, or an
// error when they run past v's days or one is no number.
func blobscanDaily(v blobscanAnswer, start int, values []json.RawMessage, scale float64) ([]float64, error) {
	if err := blobscanSpan(v, start, len(values)); err != nil {
		return nil, err
	}
	out := make([]float64, len(values))
	for i, raw := range values {
		x, _, err := blobscanValue(raw)
		if err != nil {
			return nil, err
		}
		out[i] = x * scale
	}
	return out, nil
}

// parseBlobscan reads metric of Blobscan's /stats/timeseries, each value
// times scale, of the series of every blob together. A value may be a
// number, a string of one, for wei that a float would cut, or null, a
// day with none, which is left out.
func parseBlobscan(metric string, scale float64) func(doc []byte) ([]point, error) {
	return func(doc []byte) ([]point, error) {
		v, err := readBlobscan(doc)
		if err != nil {
			return nil, err
		}
		for _, s := range v.Data.Series {
			if s.Dimension.Type != "global" {
				continue
			}
			values, ok := s.Metrics[metric]
			if !ok {
				return nil, fmt.Errorf("it holds no %s", metric)
			}
			if err := blobscanSpan(v, s.Start, len(values)); err != nil {
				return nil, err
			}
			out := make([]point, 0, len(values))
			for i, raw := range values {
				x, ok, err := blobscanValue(raw)
				if err != nil {
					return nil, err
				}
				if ok {
					out = append(out, point{At: v.Data.Timestamps[s.Start+i].UTC(), Value: x * scale})
				}
			}
			return checked(out)
		}
		return nil, errNoSeries
	}
}

// blobscanValue reads a value of Blobscan, a number or a string of one,
// and says whether there is one: null is none.
func blobscanValue(raw json.RawMessage) (float64, bool, error) {
	if string(raw) == "null" {
		return 0, false, nil
	}
	var s string
	if json.Unmarshal(raw, &s) == nil {
		x, err := strconv.ParseFloat(s, 64)
		if err != nil {
			return 0, false, fmt.Errorf("%q is no number", short(s))
		}
		return x, true, nil
	}
	var x float64
	if err := json.Unmarshal(raw, &x); err != nil {
		return 0, false, fmt.Errorf("%s is no number", short(string(raw)))
	}
	return x, true, nil
}

// blobscanBoard is the key of the board of rollups by blobs posted.
const blobscanBoard = "blobscan:rollups"

// blobscanJump is the least week of blobs a rollup's jump is told at:
// Base posted 102,880 in the 7 days to 20 December 2026, the tenth
// rollup 2,769.
const blobscanJump = 5_000

// blobscanBar is the bar of the board, see kind.bar. A rollup's week
// swings by a third or more, so the rules alone told 227 things over
// the 101 days to 20 December 2026, replayed on Blobscan's answer of
// 180 days, a share of the top on 35 of them, the kind of story Tim
// never takes, issue 380. At the bar 43 are told, about six stories as
// each holds for days: Base passing Robinhood Chain to lead in October,
// and a rollup's week that more than doubled far from the rest, like
// Optimism's up 218 % on 11 September. A new rollup in the top 10 and a
// jump stand at it too, and a share only once it moves by 20 points.
const blobscanBar = 1.5

// blobscanNote says how Blobscan knows a rollup's blobs, so a draft does
// not tell a rollup's fall as its own when Blobscan lost its address,
// and the day its days end, since Blobscan's own page counts today too.
const blobscanNote = "Blobscan counts a rollup's blobs by the addresses it knows the rollup posts from, here to the end of %s."

// blobscanBoards is the board of the rollups by the blobs they posted
// to Ethereum, from the days of each over the last 90: the last 30 days
// against the 30 before, and the last 7 against the 7 before. A rollup
// whose days end before the answer's newest is left off: it stopped, or
// it posts from an address Blobscan does not know yet, as six rollups
// did in December 2026, and Blobscan cannot say which. Soneium and
// Taiko were among them, still posting by growthepie on 20 December
// 2026.
func blobscanBoards(doc []byte) ([]board, error) {
	v, err := readBlobscan(doc)
	if err != nil {
		return nil, err
	}
	sum := func(days []float64, from, to int) float64 {
		total := 0.0
		for i := from; i < min(to, len(days)); i++ {
			total += days[i]
		}
		return total
	}
	var rows []row
	for _, s := range v.Data.Series {
		values := s.Metrics["totalBlobs"]
		if s.Dimension.Type != "rollup" || len(values) == 0 || s.Start != 0 {
			continue
		}
		days, err := blobscanDaily(v, s.Start, values, 1)
		if err != nil {
			return nil, err
		}
		rows = append(rows, row{Name: blobscanName(s.Dimension.Name),
			Month: sum(days, 0, 30), MonthBefore: sum(days, 30, 60), Week: sum(days, 0, 7), WeekBefore: sum(days, 7, 14)})
	}
	rows, err = checkedRows(rows)
	if err != nil {
		return nil, err
	}
	note := fmt.Sprintf(blobscanNote, v.Data.Timestamps[0].UTC().Format("2 January 2006"))
	return []board{{Key: blobscanBoard, Name: "blobs posted to Ethereum", Of: "rollups", Page: blobscanPage,
		Unit: Count, Flow: true, Jump: blobscanJump, Note: note, Rows: rows}}, nil
}

// blobscanName is the name Blobscan gives the rollup of its key, from
// the rollups of its own repository, packages/rollups, of 21 December
// 2026, where it is more than the key with its first letter upper case.
// Three are named as growthepie names them, OP Mainnet, Unichain and
// Worldchain, where Blobscan says Optimism, UniChain and World: a
// finding of a rollup joins the one of the other site by its name, see
// growthepieRollups.
func blobscanName(key string) string {
	if n, ok := blobscanNames[strings.ToLower(key)]; ok {
		return n
	}
	return upper(key)
}

var blobscanNames = map[string]string{
	"adi": "ADI Chain", "arenaz": "ArenaZ", "bob": "BoB", "debankchain": "DeBank Chain", "hashkey": "HashKey",
	"hpp": "HPP", "lachain": "LaChain", "metamail": "MetaMail", "nal": "NAL", "nanonnetwork": "Nanon Network",
	"opbnb": "opBNB", "pandasea": "PandaSea", "pgn": "PGN", "robinhood": "Robinhood Chain", "snaxchain": "Snax Chain",
	"superseed": "SuperSeed", "swanchain": "Swan Chain", "swellchain": "Swell Chain",
	"optimism": "OP Mainnet", "thebinaryholdings": "The Binary Holdings", "unichain": "Unichain", "world": "Worldchain", "xga": "XGA",
	"xlayer": "X Layer", "zeronetwork": "Zero Network", "zksync": "zkSync",
}
