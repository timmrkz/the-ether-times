package data

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"strconv"
	"time"
)

// point is one value of a series at a time, as an API gave it.
type point struct {
	At    time.Time
	Value float64
}

// maxPoints is the most points a series may have: a value every six hours
// for twenty years. Every answer the reader knows has fewer.
const maxPoints = 4 * 366 * 20

// The times a point may be at: Ethereum's first block to the end of the
// century. A time outside them is a broken answer, not a day.
var (
	firstDay = time.Date(2015, 7, 30, 0, 0, 0, 0, time.UTC)
	lastDay  = time.Date(2100, 1, 1, 0, 0, 0, 0, time.UTC)
)

// maxValue is the largest value a series may hold: a thousand times all
// the money in the world, so a week of them still adds up to a number.
const maxValue = 1e17

// errNoSeries is an answer that holds no series.
var errNoSeries = errors.New("it holds no values")

// checked is points held to what a series is: a time in range and a value
// that is a number and not below zero, at most maxPoints of them.
func checked(points []point) ([]point, error) {
	if len(points) == 0 {
		return nil, errNoSeries
	}
	if len(points) > maxPoints {
		return nil, fmt.Errorf("it holds %d values, more than %d", len(points), maxPoints)
	}
	for _, p := range points {
		if p.At.Before(firstDay) || !p.At.Before(lastDay) {
			return nil, fmt.Errorf("a value is dated %s", p.At.Format(time.DateOnly))
		}
		if math.IsNaN(p.Value) || math.IsInf(p.Value, 0) || p.Value < 0 || p.Value > maxValue {
			return nil, fmt.Errorf("a value of %s is %v", p.At.Format(time.DateOnly), p.Value)
		}
	}
	return points, nil
}

// decode reads doc as JSON into v, refusing anything after it.
func decode(doc []byte, v any) error {
	d := json.NewDecoder(bytes.NewReader(doc))
	if err := d.Decode(v); err != nil {
		return err
	}
	if d.More() {
		return errors.New("it goes on after its end")
	}
	return nil
}

// seconds is a Unix time in seconds, as DefiLlama gives it, a number or a
// string of one.
type seconds int64

func (s *seconds) UnmarshalJSON(b []byte) error {
	t := string(b)
	if len(t) >= 2 && t[0] == '"' {
		t = t[1 : len(t)-1]
	}
	n, err := strconv.ParseInt(t, 10, 64)
	if err != nil {
		return fmt.Errorf("%s is no time", b)
	}
	*s = seconds(n)
	return nil
}

func (s seconds) time() time.Time { return time.Unix(int64(s), 0).UTC() }

// parseLlamaTVL reads DefiLlama's /v2/historicalChainTvl/{chain}: a value
// a day, [{"date": 1506470400, "tvl": 0}, ...].
func parseLlamaTVL(doc []byte) ([]point, error) {
	var rows []struct {
		Date seconds `json:"date"`
		TVL  float64 `json:"tvl"`
	}
	if err := decode(doc, &rows); err != nil {
		return nil, err
	}
	out := make([]point, 0, len(rows))
	for _, r := range rows {
		out = append(out, point{At: r.Date.time(), Value: r.TVL})
	}
	return checked(out)
}

// parseLlamaStablecoins reads DefiLlama's /stablecoincharts/{chain}: the
// dollars of every stablecoin on the chain a day, in
// totalCirculatingUSD.peggedUSD, the date a string of seconds.
func parseLlamaStablecoins(doc []byte) ([]point, error) {
	var rows []struct {
		Date seconds `json:"date"`
		USD  struct {
			Pegged float64 `json:"peggedUSD"`
		} `json:"totalCirculatingUSD"`
	}
	if err := decode(doc, &rows); err != nil {
		return nil, err
	}
	out := make([]point, 0, len(rows))
	for _, r := range rows {
		out = append(out, point{At: r.Date.time(), Value: r.USD.Pegged})
	}
	return checked(out)
}

// parseLlamaOverview reads DefiLlama's /overview/dexs/{chain} and
// /overview/fees/{chain}: the day's total in totalDataChart, pairs of a
// time in seconds and the dollars.
func parseLlamaOverview(doc []byte) ([]point, error) {
	var v struct {
		Chart [][2]float64 `json:"totalDataChart"`
	}
	if err := decode(doc, &v); err != nil {
		return nil, err
	}
	out := make([]point, 0, len(v.Chart))
	for _, p := range v.Chart {
		if p[0] != math.Trunc(p[0]) || math.Abs(p[0]) > 1e11 {
			return nil, fmt.Errorf("%v is no time", p[0])
		}
		// A day's fees below zero, a refund or a correction a protocol
		// booked, counts as none: the rules read amounts, never debts.
		out = append(out, point{At: time.Unix(int64(p[0]), 0).UTC(), Value: max(p[1], 0)})
	}
	return checked(out)
}

// growthepieSeries is growthepie's /v1/metrics/chains/{chain}/{metric}.json: a
// chart's days and, for the transactions of a chain, the hours of the last 14
// of them.
type growthepieSeries struct {
	Details struct {
		Timeseries struct {
			Daily  growthepieRows `json:"daily"`
			Hourly growthepieRows `json:"hourly"`
		} `json:"timeseries"`
	} `json:"details"`
}

// growthepieRows is rows of a time in milliseconds and the values its types
// name.
type growthepieRows struct {
	Types []string    `json:"types"`
	Data  [][]float64 `json:"data"`
}

// parseGrowthepie reads the days of a growthepieSeries.
func parseGrowthepie(doc []byte) ([]point, error) {
	var v growthepieSeries
	if err := decode(doc, &v); err != nil {
		return nil, err
	}
	return v.Details.Timeseries.Daily.points()
}

// parseGrowthepieHours reads its days and its hours, each none where the answer
// has none: growthepie gives no hours of some chains.
func parseGrowthepieHours(doc []byte) (days, hours []point, err error) {
	var v growthepieSeries
	if err := decode(doc, &v); err != nil {
		return nil, nil, err
	}
	days, noDays := v.Details.Timeseries.Daily.points()
	hours, noHours := v.Details.Timeseries.Hourly.points()
	if noDays != nil && noHours != nil {
		return nil, nil, noDays
	}
	return days, hours, nil
}

// points is the value "usd" of each row, or else "value".
func (rows growthepieRows) points() ([]point, error) {
	at, val := -1, -1
	for i, t := range rows.Types {
		switch {
		case t == "unix":
			at = i
		case t == "usd", t == "value" && val < 0:
			val = i
		}
	}
	if at < 0 || val < 0 {
		return nil, fmt.Errorf("its types %q name no time and value", rows.Types)
	}
	out := make([]point, 0, len(rows.Data))
	for _, row := range rows.Data {
		if len(row) != len(rows.Types) {
			return nil, fmt.Errorf("a row has %d values for %d types", len(row), len(rows.Types))
		}
		ms := row[at]
		if ms != math.Trunc(ms) || math.Abs(ms) > 1e14 {
			return nil, fmt.Errorf("%v is no time", ms)
		}
		out = append(out, point{At: time.UnixMilli(int64(ms)).UTC(), Value: row[val]})
	}
	return checked(out)
}

// parseEthbeatTVS reads ETHBEAT's /v1/tvs: the value secured by every
// layer 2 together, totalTvs, at times in seconds, a value a day or more.
func parseEthbeatTVS(doc []byte) ([]point, error) {
	var rows []struct {
		Timestamp int64   `json:"timestamp"`
		Total     float64 `json:"totalTvs"`
	}
	if err := decode(doc, &rows); err != nil {
		return nil, err
	}
	out := make([]point, 0, len(rows))
	for _, r := range rows {
		out = append(out, point{At: time.Unix(r.Timestamp, 0).UTC(), Value: r.Total})
	}
	return checked(out)
}

// parseEthbeatActivity reads ETHBEAT's /v1/activity: the operations of
// every layer 2 together a day, uopsCount, at times in seconds.
func parseEthbeatActivity(doc []byte) ([]point, error) {
	var rows []struct {
		Timestamp int64   `json:"timestamp"`
		Uops      float64 `json:"uopsCount"`
	}
	if err := decode(doc, &rows); err != nil {
		return nil, err
	}
	out := make([]point, 0, len(rows))
	for _, r := range rows {
		out = append(out, point{At: time.Unix(r.Timestamp, 0).UTC(), Value: r.Uops})
	}
	return checked(out)
}
