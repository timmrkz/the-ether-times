package data

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"time"

	"ethertimes/internal/store"
)

// The address the reader reads validatorqueue.com from: its own page,
// since it has no API. The page carries its whole history, the first
// reading of each day, weekly before May 2025, as a JSON list in a
// script, historical_data, which is what its charts draw.
const (
	validatorqueuePage  = "https://www.validatorqueue.com"
	validatorqueueData  = validatorqueuePage + "/"
	validatorqueueQueue = validatorqueuePage + "/#validator-queue-eth"
	validatorqueueStake = validatorqueuePage + "/#supply-staked"
	validatorqueueCreds = validatorqueuePage + "/#credentials-pct"
)

// validatorqueueChart is a kind of place of validatorqueue.com: one
// field of its history, in ETH, which the reader counts as a number.
func validatorqueueChart(field func(validatorqueueDay) *float64, page, name string) kind {
	return kind{address: fixedAddress(validatorqueueData), page: fixedAddress(page),
		name: named(name), unit: Count, parse: parseValidatorqueue(field)}
}

// queue is k as a queue, which was under its floor of 1,000 ETH on 73 of
// the 366 days to 23 December 2026: 869 ETH growing to 97,710 is news.
func queue(k kind) kind {
	k.empties = true
	return k
}

// either is k as a number of which less is no worse news than more.
func either(k kind) kind {
	k.either = true
	return k
}

// validatorqueueDay is a day of validatorqueue.com's history, with the
// fields the reader reads, null on a day one was not read.
type validatorqueueDay struct {
	Date   string   `json:"date"`
	Entry  *float64 `json:"entry_queue"`
	Exit   *float64 `json:"exit_queue"`
	Staked *float64 `json:"staked_amount"`
}

// validatorqueue is validatorqueue.com: the ETH waiting to enter and to
// leave staking, the ETH staked, and the ETH staked by withdrawal
// credential, every place on every walk.
var validatorqueue = site{
	Address: validatorqueuePage,
	Name:    "Validator Queue",
	Section: "protocol",
	kinds: map[string]kind{
		"entry-queue": queue(validatorqueueChart(func(d validatorqueueDay) *float64 { return d.Entry }, validatorqueueQueue, "ETH waiting to enter staking")),
		"exit-queue":  either(queue(validatorqueueChart(func(d validatorqueueDay) *float64 { return d.Exit }, validatorqueueQueue, "ETH waiting to exit staking"))),
		"staked":      validatorqueueChart(func(d validatorqueueDay) *float64 { return d.Staked }, validatorqueueStake, "ETH staked"),
		"credentials": {address: fixedAddress(validatorqueueData), boards: validatorqueueCredentials,
			board: func(string) string { return "validatorqueue:credentials" }},
	},
	fixed: []store.Place{
		{Kind: "entry-queue", Name: "ETH waiting to enter staking"},
		{Kind: "exit-queue", Name: "ETH waiting to exit staking"},
		{Kind: "staked", Name: "ETH staked"},
		{Kind: "credentials", Name: "ETH staked by withdrawal credential"},
	},
	unread: []string{
		"Days to wait in the queues",
		"Active validators",
		"Share of the supply staked",
		"Staking APR",
		"Validators by withdrawal credential",
	},
}

// validatorqueueMark is what stands before the history on the page.
var validatorqueueMark = []byte("const historical_data = ")

// parseValidatorqueue reads field of the history on validatorqueue.com's
// page: the list after validatorqueueMark, rows of a date and numbers.
// A row whose field is null, like a day it was not read, is left out.
func parseValidatorqueue(field func(validatorqueueDay) *float64) func(doc []byte) ([]point, error) {
	return func(doc []byte) ([]point, error) {
		i := bytes.Index(doc, validatorqueueMark)
		if i < 0 {
			return nil, errors.New("it holds no history")
		}
		var days []validatorqueueDay
		if err := json.NewDecoder(bytes.NewReader(doc[i+len(validatorqueueMark):])).Decode(&days); err != nil {
			return nil, err
		}
		out := make([]point, 0, len(days))
		for _, d := range days {
			at, err := time.Parse(time.DateOnly, d.Date)
			if err != nil {
				return nil, fmt.Errorf("%q is no date", short(d.Date))
			}
			if v := field(d); v != nil {
				out = append(out, point{At: at, Value: *v})
			}
		}
		return checked(out)
	}
}

// validatorqueueCredsMark is what stands before the history of the
// withdrawal credentials on the page.
var validatorqueueCredsMark = []byte("const historical_conversion_data = ")

// credentialsNote says what the kinds of withdrawal credential are.
const credentialsNote = "A 0x00 credential has no address to withdraw to, a 0x01 credential withdraws to one, and a 0x02 credential, possible since Pectra in May 2025, also compounds its rewards, up to 2,048 ETH a validator."

// validatorqueueCredentials reads the history of the withdrawal
// credentials on validatorqueue.com's page, the list after
// validatorqueueCredsMark, as a board: each kind of credential by the
// ETH staked with it on the newest day with all three, and a week
// before.
func validatorqueueCredentials(doc []byte) ([]board, error) {
	i := bytes.Index(doc, validatorqueueCredsMark)
	if i < 0 {
		return nil, errors.New("it holds no history of withdrawal credentials")
	}
	var days []struct {
		Date  string              `json:"date"`
		Value map[string]*float64 `json:"value"`
	}
	if err := json.NewDecoder(bytes.NewReader(doc[i+len(validatorqueueCredsMark):])).Decode(&days); err != nil {
		return nil, err
	}
	kinds := []string{"0x00", "0x01", "0x02"}
	complete := func(v map[string]*float64) bool {
		for _, k := range kinds {
			if v[k] == nil {
				return false
			}
		}
		return true
	}
	at := map[string]map[string]*float64{}
	last := ""
	for _, d := range days {
		day, err := time.Parse(time.DateOnly, d.Date)
		if err != nil {
			return nil, fmt.Errorf("%q is no date", short(d.Date))
		}
		if complete(d.Value) {
			at[d.Date] = d.Value
			if day.Format(time.DateOnly) > last {
				last = day.Format(time.DateOnly)
			}
		}
	}
	if last == "" {
		return nil, errNoSeries
	}
	end, _ := time.Parse(time.DateOnly, last)
	before, ok := at[end.AddDate(0, 0, -week).Format(time.DateOnly)]
	if !ok {
		return nil, fmt.Errorf("it holds no day a week before %s", last)
	}
	now := at[last]
	b := board{Key: "validatorqueue:credentials", Name: "ETH staked by withdrawal credential", Of: "kinds of credential",
		Page: validatorqueueCreds, Unit: Count, Week: true, Note: credentialsNote}
	for _, k := range kinds {
		b.Rows = append(b.Rows, row{Name: k, Month: *now[k], MonthBefore: *before[k], Week: *now[k], WeekBefore: *before[k]})
	}
	rows, err := checkedRows(b.Rows)
	if err != nil {
		return nil, err
	}
	b.Rows = rows
	return []board{b}, nil
}
