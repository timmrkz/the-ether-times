package data

import (
	"encoding/json"
	"fmt"
	"strconv"
	"time"

	"ethertimes/internal/store"
)

// The addresses of Blobscan's answers the reader reads, and its page of
// statistics. One answer holds every day since blobs began on 13 March
// 2024 of the three numbers the reader reads, so the three places of
// the site read it once a walk. Blobscan serves a day a point over all
// that time only for every blob together, not for each rollup, which
// it serves by the day for 180 days at most.
const (
	blobscanDays = "https://api.blobscan.com/stats/timeseries?timeFrame=All&granularity=day&metrics=totalBlobs,totalBlobBaseFee,blobSpaceTargetUtilization"
	blobscanPage = "https://blobscan.com/stats"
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
// blobs posted, the ETH their fees burned, and how much of the blob
// space Ethereum aims for they used, every place on every walk, as the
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
	},
	fixed: []store.Place{
		{Kind: "da_blob_count", Subject: blobscanLayer, Name: "Blobs posted to Ethereum"},
		{Kind: "da_fees_paid", Subject: blobscanLayer, Name: "ETH burned by blob fees"},
		{Kind: "da_target_used", Subject: blobscanLayer, Name: "Share of the blob target used"},
	},
	// 1: its places named as growthepie names Ethereum's blobs.
	version: 1,
	unread: []string{
		"Blobs by rollup",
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

// parseBlobscan reads metric of Blobscan's /stats/timeseries, each value
// times scale: the days of the answer, newest first, and its series, of
// which it reads the one of every blob together, whose values start at
// the day startTimestampIdx names. A value may be a number, a string of
// one, for wei that a float would cut, or null, a day with none, which
// is left out.
func parseBlobscan(metric string, scale float64) func(doc []byte) ([]point, error) {
	return func(doc []byte) ([]point, error) {
		var v struct {
			Data struct {
				Granularity string      `json:"granularity"`
				Timestamps  []time.Time `json:"timestamps"`
				Series      []struct {
					Dimension struct {
						Type string `json:"type"`
					} `json:"dimension"`
					Start   int                          `json:"startTimestampIdx"`
					Metrics map[string][]json.RawMessage `json:"metrics"`
				} `json:"series"`
			} `json:"data"`
		}
		if err := decode(doc, &v); err != nil {
			return nil, err
		}
		if v.Data.Granularity != "day" {
			return nil, fmt.Errorf("its values are a %q each, not a day", short(v.Data.Granularity))
		}
		if len(v.Data.Timestamps) > blobscanMost {
			return nil, fmt.Errorf("it holds %d days, more than %d", len(v.Data.Timestamps), blobscanMost)
		}
		for _, s := range v.Data.Series {
			if s.Dimension.Type != "global" {
				continue
			}
			values, ok := s.Metrics[metric]
			if !ok {
				return nil, fmt.Errorf("it holds no %s", metric)
			}
			if s.Start < 0 || s.Start > len(v.Data.Timestamps)-len(values) {
				return nil, fmt.Errorf("its %d values from day %d run past its %d days", len(values), s.Start, len(v.Data.Timestamps))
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
