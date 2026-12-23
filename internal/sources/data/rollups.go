package data

import (
	"encoding/json"
	"fmt"
	"maps"
	"math"
	"slices"
	"time"
)

// growthepieConsumers is growthepie's data posted a day to each layer of
// data availability by each chain that posts it, about 2 MB: the seven
// chains that posted the most over each of its windows, and the rest as
// one. It is read once a day and kept cut to what the board reads, see
// growthepieConsumersCut.
const growthepieConsumers = "https://api.growthepie.com/v1/da_timeseries.json"

// growthepieWindow is the window of that answer the board is read from,
// the shortest that holds the 30 days before the last 30. Seven rollups
// of a longer one would be those of another season.
const growthepieWindow = "90d"

// growthepieGB is the bytes of a GB as growthepie counts them, 2^30: its
// data posted of a day, in GB, is the day of its chains in bytes over
// it, read on 23 December 2026. A number said is the one its page shows.
const growthepieGB = 1 << 30

// growthepieBlob is one of Ethereum's blobs, 131,072 bytes, in GB.
const growthepieBlob = 131_072.0 / growthepieGB

// growthepieRollups is the board of the rollups by the data they posted
// in Ethereum's blobs, on the place Blobscan's rollups by blobs are, so
// what a rollup did that both show is one story with the numbers of
// both, see stories.keys, as the user asked on 21 December 2026. It is
// read by the bar, the jump and the floor of Blobscan's board, a blob
// being the same amount of data on both, so neither tells what the other
// would call too small. The two may tie a blob to a rollup by the same
// addresses, so they confirm each other's count, not always whose blobs
// they are, see issue 388.
var growthepieRollups = kind{
	address: fixedAddress(growthepieConsumers),
	page:    fixedAddress(growthepieRollupsPage),
	boards:  growthepieBoards,
	board:   func(string) string { return growthepieBoard },
	bar:     blobscanBar,
}

const (
	growthepieBoard       = "growthepie:rollups"
	growthepieRollupsPage = growthepiePages + "/data-availability/da-consumers"
)

// growthepieNote says which rollups growthepie lists, so a draft does not
// take the seven for all of them, and the day its days end.
const growthepieNote = "growthepie lists the rollups that posted the most data in blobs over the last 90 days, here to the end of %s."

// growthepieConsumer is one chain that posts data: its days in the order
// of types, a name among numbers, so each is read by its column.
type growthepieConsumer struct {
	Daily struct {
		Types  []string            `json:"types"`
		Values [][]json.RawMessage `json:"values"`
	} `json:"daily"`
}

// growthepieLayer is growthepieConsumers's answer: the chains by their
// key, in each window of each layer.
type growthepieLayer struct {
	Data struct {
		Layers map[string]map[string]growthepieWindowed `json:"da_layers"`
	} `json:"data"`
}

type growthepieWindowed struct {
	Consumers map[string]growthepieConsumer `json:"da_consumers"`
}

// growthepieConsumersCut is what the reader keeps of growthepieConsumers:
// the one window of the one layer the board reads, in the same shape.
func growthepieConsumersCut(doc []byte) ([]byte, error) {
	var v growthepieLayer
	if err := decode(doc, &v); err != nil {
		return nil, err
	}
	window, ok := v.Data.Layers[blobscanLayer][growthepieWindow]
	if !ok || len(window.Consumers) == 0 {
		return nil, errNoSeries
	}
	v.Data.Layers = map[string]map[string]growthepieWindowed{blobscanLayer: {growthepieWindow: window}}
	return json.Marshal(v)
}

// growthepieBoards is the board of growthepieRollups, from the days of
// each rollup: the last 30 days against the 30 before, and the last 7
// against the 7 before. The rest as one, others, is no rollup. One whose
// days end before the newest is left off, as on Blobscan's board: the
// board would tell as its fall that its days are missing.
func growthepieBoards(doc []byte) ([]board, error) {
	var v growthepieLayer
	if err := decode(doc, &v); err != nil {
		return nil, err
	}
	consumers := v.Data.Layers[blobscanLayer][growthepieWindow].Consumers
	type rollup struct {
		name string
		days map[int64]float64
	}
	var rollups []rollup
	newest := int64(math.MinInt64)
	for _, key := range slices.Sorted(maps.Keys(consumers)) {
		if key == "others" {
			continue
		}
		name, days, err := growthepieDaysOf(consumers[key])
		if err != nil {
			return nil, err
		}
		for day := range days {
			newest = max(newest, day)
		}
		rollups = append(rollups, rollup{name, days})
	}
	var rows []row
	for _, r := range rollups {
		if _, ok := r.days[newest]; !ok {
			continue
		}
		sum := func(from, to int64) float64 {
			total := 0.0
			for i := from; i < to; i++ {
				total += r.days[newest-i]
			}
			return total / growthepieGB
		}
		rows = append(rows, row{Name: r.name, Month: sum(0, 30), MonthBefore: sum(30, 60), Week: sum(0, 7), WeekBefore: sum(7, 14)})
	}
	rows, err := checkedRows(rows)
	if err != nil {
		return nil, err
	}
	end := time.Unix(newest*secondsADay, 0).UTC().Format("2 January 2006")
	return []board{{Key: growthepieBoard, Name: "data posted to Ethereum in blobs", Of: "rollups", Page: growthepieRollupsPage,
		Unit: GB, Flow: true, Floor: 1_000 * growthepieBlob, Jump: blobscanJump * growthepieBlob,
		Note: fmt.Sprintf(growthepieNote, end), Rows: rows}}, nil
}

const secondsADay = 24 * 60 * 60

// growthepieDaysOf is the name of c and the bytes it posted on each of
// its days, by the day since 1970.
func growthepieDaysOf(c growthepieConsumer) (string, map[int64]float64, error) {
	name, bytes, at := slices.Index(c.Daily.Types, "name"), slices.Index(c.Daily.Types, "data_posted"), slices.Index(c.Daily.Types, "unix")
	if name < 0 || bytes < 0 || at < 0 {
		return "", nil, fmt.Errorf("its types %.100q name no name, data and time", c.Daily.Types)
	}
	named, days := "", make(map[int64]float64, len(c.Daily.Values))
	for _, day := range c.Daily.Values {
		if len(day) != len(c.Daily.Types) {
			return "", nil, fmt.Errorf("a day has %d values for %d types", len(day), len(c.Daily.Types))
		}
		var ms, posted float64
		if err := json.Unmarshal(day[at], &ms); err != nil {
			return "", nil, err
		}
		if err := json.Unmarshal(day[bytes], &posted); err != nil {
			return "", nil, err
		}
		if err := json.Unmarshal(day[name], &named); err != nil {
			return "", nil, err
		}
		if ms != math.Trunc(ms) || math.Abs(ms) > 1e14 {
			return "", nil, fmt.Errorf("%v is no time", ms)
		}
		days[int64(ms)/1000/secondsADay] = posted
	}
	return named, days, nil
}
