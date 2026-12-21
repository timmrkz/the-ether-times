package data

import (
	"encoding/json"
	"fmt"
	"time"

	"ethertimes/internal/sources"
	"ethertimes/internal/store"
)

// The address of ultrasound.money's answer the reader reads, and its
// page. The answer holds the average base fee of every day since the
// burn began on 5 August 2021, in its list since_burn, beside the
// minutes, hours and days of the last 30 days: 0.86 MB, 0.16 MB as it
// comes compressed. No smaller answer holds a day's average. The site
// serves it to its own page with no key and documents no API, so the
// address is the one its page asks. A day's average changes once a
// day, so the answer is read about once a day and kept, cut to what
// the reader reads, see ultrasoundCut.
const (
	ultrasoundFees = "https://ultrasound.money/api/v2/fees/base-fee-over-time"
	ultrasoundPage = "https://ultrasound.money"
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

// ultrasound is ultrasound.money, which counts the ETH burned and
// issued: the base fee a block's gas paid, which is burned, as an
// average of each day, as the user asked on 21 December 2026, so a day
// gas spikes is a story. Its one place is visited on every walk. Blob
// fees are Blobscan's, see blobscan.go. ETH's supply at the end of each
// day, which the site serves too, rose a little every day of the 1,100
// to 20 December 2026, and the rules found nothing in it, so it is read
// with the ETH burned, which ultrasound.money serves only as the sums
// of the last hours and days.
var ultrasound = site{
	Address: "https://ultrasound.money",
	Name:    "ultrasound.money",
	Section: "protocol",
	kinds: map[string]kind{
		// The base fee was 0.06 to 0.3 gwei on a quiet day of December
		// 2026, and 9.64 on 4 December, when ETH fell 6 % in an hour.
		"base_fee": {address: fixedAddress(ultrasoundFees), page: fixedAddress(ultrasoundPage),
			name: named("Base fee on Ethereum, daily average"), unit: Gwei, least: 0.01,
			parse: parseUltrasoundFee, rules: &feeRules},
	},
	fixed: []store.Place{
		{Kind: "base_fee", Subject: "ethereum", Name: "Base fee on Ethereum"},
	},
	kept: map[string]keep{
		ultrasoundFees: {most: sources.MaxAnswer, cut: ultrasoundCut},
	},
	unread: []string{
		"ETH burned",
		"ETH supply",
		"Who burned the most",
		"Blocks that burned the most",
		"Supply growth a year",
		"Issuance",
	},
}

// ultrasoundDay is a day of ultrasound.money's list since_burn, as the
// reader reads it and keeps it.
type ultrasoundDay struct {
	At  time.Time `json:"timestamp"`
	Wei *float64  `json:"wei"`
}

// ultrasoundCut is what is kept of ultrasound.money's answer: its list
// since_burn, each day its time and its base fee, about 110 KB in
// December 2026, which parseUltrasoundFee reads as it reads the answer.
// Every day is kept, since a finding names the record of them all. An
// answer it cannot read is kept by no one.
func ultrasoundCut(doc []byte) ([]byte, error) {
	days, err := readUltrasoundDays(doc)
	if err != nil {
		return nil, err
	}
	return json.Marshal(struct {
		Days []ultrasoundDay `json:"since_burn"`
	}{days})
}

// parseUltrasoundFee reads the base fee of each day of
// ultrasound.money's list since_burn, the average of the day that
// starts at its midnight, in wei a unit of gas, as gwei. A day with
// none, null, is left out, and a value that does not start a day, which
// Daily would take for the day's last, is not read.
func parseUltrasoundFee(doc []byte) ([]point, error) {
	days, err := readUltrasoundDays(doc)
	if err != nil {
		return nil, err
	}
	out := make([]point, 0, len(days))
	for _, d := range days {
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

// readUltrasoundDays reads the days of ultrasound.money's list since_burn.
func readUltrasoundDays(doc []byte) ([]ultrasoundDay, error) {
	var v struct {
		Days []ultrasoundDay `json:"since_burn"`
	}
	if err := decode(doc, &v); err != nil {
		return nil, err
	}
	return v.Days, nil
}
