package data

import (
	"encoding/json"
	"math"
	"net/url"

	"ethertimes/internal/store"
)

// The addresses of Ethproofs' answers the reader reads: the proofs of
// Ethereum's blocks each team made in the last 7 and the last 14 days,
// which its page of teams draws as a chart. They are the site's own
// calls for its pages, open to anyone and with no key, not the API it
// documents, which is for provers sending their proofs. The answer
// lists only the teams with proofs in its span, so the week before is
// read from the 14 days, not from the counts of the week's answer, and
// a team that stopped is still on the list it led. A span of 30 days
// would need 60, which Ethproofs takes over 30 seconds to answer.
const (
	ethproofsWeek      = "https://ethproofs.org/api/teams/volume?days=7"
	ethproofsFortnight = "https://ethproofs.org/api/teams/volume?days=14"
	ethproofsTeams     = "https://ethproofs.org/teams"
)

// ethproofsTeamPage is Ethproofs' page of one team, by its slug.
func ethproofsTeamPage(slug string) string {
	return ethproofsTeams + "/" + url.PathEscape(slug)
}

// ethproofs is Ethproofs, where teams prove Ethereum's blocks with
// zkVMs: the teams by the proofs they made in a week. Its other charts
// reach back 90 days at most, too short for the rules of a chart, which
// need a year, so the map names them as unread.
var ethproofs = site{
	Address: "https://ethproofs.org",
	Name:    "Ethproofs",
	Section: "protocol",
	// Ethproofs took 16 s of a Collect of 28 in Tim's logs of 17
	// December 2026, issue 190: about 6 s for the week's answer and 10 s
	// for the fortnight's, asked from the cloud on 18 December. A week's
	// proofs change little in a day, so both are kept on the map and
	// asked again once they are keptFor old: a Collect at noon may read
	// what the evening's Collect before it was told.
	kept: map[string]keep{
		ethproofsWeek:      {most: ethproofsMost, cut: ethproofsCut},
		ethproofsFortnight: {most: ethproofsMost, cut: ethproofsCut},
	},
	kinds: map[string]kind{
		"provers-week": {address: fixedAddress(ethproofsWeek), with: fixedAddress(ethproofsFortnight), pair: ethproofsBoards,
			board: func(string) string { return "ethproofs:week" }},
	},
	fixed: []store.Place{
		{Kind: "provers-week", Name: "Teams by proofs in a week"},
	},
	unread: []string{
		"Teams by proofs in 30 days",
		"Proofs a day",
		"Cost of a proof",
		"Proving time",
		"Share of proofs made in real time",
		"zkVMs and guest programs",
		"GPU prices",
		"Proofs of each block",
	},
}

// ethproofsNote says what a count of Ethproofs is, which its numbers
// alone do not: a team proves a block once with each of its clusters.
const ethproofsNote = "A count is every proof the team's clusters made, so a team that runs several clusters proves a block several times."

// ethproofsTeam is a team of Ethproofs' /api/teams/volume, with the
// proofs it made in the answer's span.
type ethproofsTeam struct {
	Name   string   `json:"teamName"`
	Slug   string   `json:"teamSlug"`
	Proofs *float64 `json:"totalProofs"`
}

// ethproofsMost is the most of an answer of /api/teams/volume read, far
// more than its few teams.
const ethproofsMost = 1 << 20

// ethproofsCut is what is kept of an answer of /api/teams/volume: its
// teams, each by its name, its slug and its proofs, which readEthproofs
// reads as it reads the answer.
func ethproofsCut(doc []byte) ([]byte, error) {
	teams, err := readEthproofs(doc)
	if err != nil {
		return nil, err
	}
	if teams == nil {
		teams = []ethproofsTeam{}
	}
	return json.Marshal(struct {
		Teams []ethproofsTeam `json:"teams"`
	}{teams})
}

// readEthproofs reads the teams of an answer of /api/teams/volume.
func readEthproofs(doc []byte) ([]ethproofsTeam, error) {
	var v struct {
		Teams []ethproofsTeam `json:"teams"`
	}
	if err := decode(doc, &v); err != nil {
		return nil, err
	}
	for _, t := range v.Teams {
		if t.Proofs == nil {
			return nil, errNoSeries
		}
	}
	return v.Teams, nil
}

// ethproofsBoards reads Ethproofs' teams of the last 7 days, week, and
// of the last 14, fortnight: every team with proofs in either, by its
// proofs in the week and in the week before, the 14 days less the 7. A
// team only in the 14 days made none this week.
func ethproofsBoards(week, fortnight []byte) ([]board, error) {
	now, err := readEthproofs(week)
	if err != nil {
		return nil, err
	}
	both, err := readEthproofs(fortnight)
	if err != nil {
		return nil, err
	}
	b := board{Key: "ethproofs:week", Name: "proofs of Ethereum blocks", Of: "teams", Page: ethproofsTeams, RowPage: ethproofsTeamPage,
		Unit: Count, Flow: true, Week: true, Note: ethproofsNote}
	seen := map[string]bool{}
	add := func(t ethproofsTeam, proofs, before float64) {
		page := t.Slug
		if !slug.MatchString(page) {
			page = ""
		}
		seen[t.Name] = true
		b.Rows = append(b.Rows, row{Name: t.Name, Slug: page, Month: proofs, MonthBefore: before, Week: proofs, WeekBefore: before})
	}
	of := map[string]float64{}
	for _, t := range both {
		of[t.Name] = *t.Proofs
	}
	for _, t := range now {
		// The two answers can be an hour apart, each kept by
		// Ethproofs for an hour, so the 14 days can be fewer than the 7.
		add(t, *t.Proofs, math.Max(of[t.Name]-*t.Proofs, 0))
	}
	for _, t := range both {
		if !seen[t.Name] {
			add(t, 0, *t.Proofs)
		}
	}
	rows, err := checkedRows(b.Rows)
	if err != nil {
		return nil, err
	}
	b.Rows = rows
	return []board{b}, nil
}
