package data

import (
	"encoding/json"
	"fmt"
	"time"

	"ethertimes/internal/sources"
	"ethertimes/internal/store"
)

// The addresses of ultrasound.money's answers the reader reads, and its
// page. Each holds a value of every day since the burn began on 5
// August 2021, in its list since_burn, beside the minutes, hours and
// days of the last 30 days. The base fee's answer is 0.86 MB, 0.16 MB as
// it comes compressed, the supply's 0.44 MB, 0.07 MB compressed. No
// smaller answer holds a day's value. The site serves them to its own
// page with no key and documents no API, so the addresses are the ones
// its page asks. A day's value changes once a day, so each answer is
// read about once a day and kept, cut to what the reader reads, see
// ultrasoundCut.
const (
	ultrasoundFees   = "https://ultrasound.money/api/v2/fees/base-fee-over-time"
	ultrasoundSupply = "https://ultrasound.money/api/v2/fees/supply-over-time"
	ultrasoundPage   = "https://ultrasound.money"
)

// feeRules is how the rules read the base fee's average of a day: a
// move over a day too, the one of each span that stands out most, so
// the day gas spikes is told as the day, not as a week that rose. Only
// a rise is news, a spike, since the fall after one is the spike
// passing, and a walk brings no move of a week. A rise is news only to
// a fee among the highest tenth of the year before: the base fee fell
// about 400 times from December 2023 to December 2025, so a floor in
// gwei would be too high one year and too low the next, and 0.06 to
// 0.31 gwei on 13 December 2026 was a rise of 419 % to a fee paid on
// many days of that year.
var feeRules = rules{spans: []int{1, 7, 30}, everySpan: true, rises: true, top: 0.1}

// supplyRules is how the rules read ETH's supply, as the user asked on
// 21 December 2026: its level, not its moves, which are a few hundredths
// of a percent a week. A whole million passed, up or back down, and the
// day it shrinks over 30 days after a month of growing, the burn
// outrunning what is issued, or grows again after a month of shrinking.
// It passed a whole million five times from August 2021 to December
// 2026, and shrank over 30 days in five spells from October 2022 to
// April 2024.
var supplyRules = rules{round: 1e6, turn: 30}

// ultrasound is ultrasound.money, which counts the ETH burned and
// issued: the base fee a block's gas paid, which is burned, as an
// average of each day, so a day gas spikes is a story, and ETH's supply
// at the end of each day, as the user asked on 21 December 2026. Its two
// places are visited on every walk. Blob fees are Blobscan's, see
// blobscan.go.
var ultrasound = site{
	Address: "https://ultrasound.money",
	Name:    "ultrasound.money",
	Section: "protocol",
	kinds: map[string]kind{
		// The base fee was 0.06 to 0.3 gwei on a quiet day of December
		// 2026, and 9.64 on 4 December, when ETH fell 6 % in an hour.
		"base_fee": {address: fixedAddress(ultrasoundFees), page: fixedAddress(ultrasoundPage),
			name: named("Base fee on Ethereum, daily average"), unit: Gwei, least: 0.01,
			parse: parseUltrasound(ultrasoundFee), rules: &feeRules},
		"supply": {address: fixedAddress(ultrasoundSupply), page: fixedAddress(ultrasoundPage),
			name: named("ETH supply"), unit: ETHWhole, either: true,
			parse: parseUltrasound(ultrasoundSupplied), rules: &supplyRules},
	},
	fixed: []store.Place{
		{Kind: "base_fee", Subject: "ethereum", Name: "Base fee on Ethereum"},
		{Kind: "supply", Subject: "ethereum", Name: "ETH supply"},
	},
	kept: map[string]keep{
		ultrasoundFees:   {most: sources.MaxAnswer, cut: ultrasoundCut(ultrasoundFee)},
		ultrasoundSupply: {most: sources.MaxAnswer, cut: ultrasoundCut(ultrasoundSupplied)},
	},
	// 1: ETH's supply.
	version: 1,
	unread: []string{
		"ETH burned",
		"Who burned the most",
		"Blocks that burned the most",
		"Supply growth a year",
		"Issuance",
	},
}

// ultrasoundDay is a day of ultrasound.money's list since_burn, as the
// reader reads it and keeps it: the base fee's average in wei a unit of
// gas, of the day starting at its midnight, or the ETH there was at its
// moment.
type ultrasoundDay struct {
	At     time.Time `json:"timestamp"`
	Wei    *float64  `json:"wei,omitempty"`
	Supply *float64  `json:"supply,omitempty"`
}

// What a value of a day of ultrasound.money is: the base fee's average
// of the day starting at its midnight, read as gwei, or the supply at
// its moment, in ETH.
const (
	ultrasoundFee = iota
	ultrasoundSupplied
)

// ultrasoundLists are the two lists of days of an answer of
// ultrasound.money the reader reads: since_burn, every day since the
// burn began, and since_merge, every day since the Merge on 15
// September 2022. A supply of since_merge is the one at its midnight, as
// the site's hours say it, where one of since_burn is the supply at some
// moment of its day, 2,405 ETH more than at its midnight on 20 December
// 2026, which would date a whole million passed a day early.
type ultrasoundLists struct {
	Burn  []ultrasoundDay `json:"since_burn"`
	Merge []ultrasoundDay `json:"since_merge,omitempty"`
}

// ultrasoundCut is what is kept of an answer of ultrasound.money, by
// what it holds: each day its time and its value, of since_burn for a
// base fee, and of since_merge for a supply, with the days of
// since_burn before it, about 120 KB each in December 2026, which the
// parser reads as it reads the answer. Every day is kept, since a
// finding names the record of them all. An answer it cannot read is
// kept by no one.
func ultrasoundCut(what int) func(doc []byte) ([]byte, error) {
	return func(doc []byte) ([]byte, error) {
		l, err := readUltrasoundLists(doc)
		if err != nil {
			return nil, err
		}
		if what == ultrasoundSupplied {
			if len(l.Merge) == 0 {
				return nil, errNoSeries
			}
			l.Burn = daysBefore(l.Burn, l.Merge[0].At)
		} else {
			l.Merge = nil
		}
		return json.Marshal(l)
	}
}

// daysBefore is the days of days dated before the day of at.
func daysBefore(days []ultrasoundDay, at time.Time) []ultrasoundDay {
	var out []ultrasoundDay
	for _, d := range days {
		if day(d.At).Before(day(at)) {
			out = append(out, d)
		}
	}
	return out
}

// parseUltrasound reads the base fee or the supply by what. A base fee
// is the average of the day of since_burn that starts at its midnight,
// and one that does not start a day, which Daily would take for the
// day's last, is not read. A supply since the Merge is the one at its
// moment in since_merge, so one at midnight is the end of the day
// before, and the last may be now, the day so far. A supply before the
// Merge is the one of since_burn at some moment of its day, which no
// finding is about, but the history its days are held against. An
// answer with no since_merge holds no supply to date. A day with none,
// null, is left out.
func parseUltrasound(what int) func(doc []byte) ([]point, error) {
	return func(doc []byte) ([]point, error) {
		l, err := readUltrasoundLists(doc)
		if err != nil {
			return nil, err
		}
		if what == ultrasoundFee {
			out := make([]point, 0, len(l.Burn))
			for _, d := range l.Burn {
				at := d.At.UTC()
				if !at.Equal(day(at)) {
					return nil, fmt.Errorf("a day starts at %s, not at midnight", at.Format(time.TimeOnly))
				}
				if d.Wei != nil {
					out = append(out, point{At: at, Value: *d.Wei * 1e-9})
				}
			}
			return checked(out)
		}
		if len(l.Merge) == 0 {
			return nil, errNoSeries
		}
		var out []point
		for _, d := range daysBefore(l.Burn, l.Merge[0].At) {
			if d.Supply != nil {
				out = append(out, point{At: day(d.At), Value: *d.Supply})
			}
		}
		for _, d := range l.Merge {
			at := d.At.UTC()
			if at.Equal(day(at)) {
				at = at.Add(-time.Second)
			}
			if d.Supply != nil {
				out = append(out, point{At: at, Value: *d.Supply})
			}
		}
		return checked(out)
	}
}

// readUltrasoundLists reads the lists of days of an answer of ultrasound.money.
func readUltrasoundLists(doc []byte) (ultrasoundLists, error) {
	var l ultrasoundLists
	err := decode(doc, &l)
	return l, err
}
