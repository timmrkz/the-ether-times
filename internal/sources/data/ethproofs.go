package data

import (
	"fmt"
	"net/url"

	"ethertimes/internal/store"
)

// The addresses of Ethproofs' answers the reader reads: the proofs of
// Ethereum's blocks each team made in the last 7 or 30 days, and in the
// span before, which its page of teams draws as a chart. They are the
// site's own calls for its pages, open to anyone and with no key, not
// the API it documents, which is for provers sending their proofs.
const (
	ethproofsWeek  = "https://ethproofs.org/api/teams/volume?days=7"
	ethproofsMonth = "https://ethproofs.org/api/teams/volume?days=30"
	ethproofsTeams = "https://ethproofs.org/teams"
)

// ethproofsTeamPage is Ethproofs' page of one team, by its slug.
func ethproofsTeamPage(slug string) string {
	return ethproofsTeams + "/" + url.PathEscape(slug)
}

// ethproofs is Ethproofs, where teams prove Ethereum's blocks with
// zkVMs: the teams by the proofs they made in a week and in 30 days. Its
// other charts reach back 90 days at most, too short for the rules of a
// chart, which need a year, so the map names them as unread.
var ethproofs = site{
	Address: "https://ethproofs.org",
	Name:    "Ethproofs",
	kinds: map[string]kind{
		"provers-week": {address: fixedAddress(ethproofsWeek), boards: ethproofsBoards("ethproofs:week", "proofs of Ethereum blocks", true),
			board: func(string) string { return "ethproofs:week" }},
		"provers-month": {address: fixedAddress(ethproofsMonth), boards: ethproofsBoards("ethproofs:month", "proofs of Ethereum blocks over 30 days", false),
			board: func(string) string { return "ethproofs:month" }},
	},
	fixed: []store.Place{
		{Kind: "provers-week", Name: "Teams by proofs in a week"},
		{Kind: "provers-month", Name: "Teams by proofs in 30 days"},
	},
	unread: []string{
		"Proofs a day",
		"Cost of a proof",
		"Proving time",
		"Share of proofs made in real time",
		"zkVMs and guest programs",
		"GPU prices",
		"Proofs of each block",
	},
}

// ethproofsBoards reads Ethproofs' /api/teams/volume: every team that
// proved a block in the span, with its proofs then and in the span
// before, as the board key named name. A week's board compares with the
// week before, one of 30 days with the 30 days before.
func ethproofsBoards(key, name string, week bool) func(doc []byte) ([]board, error) {
	return func(doc []byte) ([]board, error) {
		var v struct {
			Teams []struct {
				Name     string   `json:"teamName"`
				Slug     string   `json:"teamSlug"`
				Proofs   *float64 `json:"totalProofs"`
				Previous *float64 `json:"previousTotalProofs"`
			} `json:"teams"`
		}
		if err := decode(doc, &v); err != nil {
			return nil, err
		}
		if len(v.Teams) > maxRows {
			return nil, fmt.Errorf("%d teams is more than a list has", len(v.Teams))
		}
		b := board{Key: key, Name: name, Of: "teams", Page: ethproofsTeams, RowPage: ethproofsTeamPage, Unit: Count, Flow: true, Week: week}
		for _, t := range v.Teams {
			if t.Proofs == nil || t.Previous == nil {
				return nil, fmt.Errorf("%q has no count of proofs", cleanName(t.Name))
			}
			page := t.Slug
			if !slug.MatchString(page) {
				page = ""
			}
			r := row{Name: t.Name, Slug: page, Month: *t.Proofs, MonthBefore: *t.Previous}
			if week {
				r.Week, r.WeekBefore = r.Month, r.MonthBefore
			}
			b.Rows = append(b.Rows, r)
		}
		rows, err := checkedRows(b.Rows)
		if err != nil {
			return nil, err
		}
		b.Rows = rows
		return []board{b}, nil
	}
}
