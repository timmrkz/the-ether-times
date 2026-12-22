package store

import "time"

// Share is how much of one part of the industry runs on Ethereum, in
// percent of the value a dashboard counts there, so news of all of
// stablecoins or lending can be read for what it means to Ethereum
// though its text never names it, as Tim asked on 22 December 2026, issue 451. The
// brief holds those its collection read, see Brief.Shares, and a story
// the one it is news of, see Story.Share. See the decision record
// 2026-12-22-ethereums-share-of-the-industry.md.
type Share struct {
	// Subject is the part of the industry, a key of stories.Subjects.
	Subject string `json:"subject"`
	// Ethereum is the share on Ethereum itself and Layer2 the share on
	// the chains that run on it.
	Ethereum float64 `json:"ethereum,omitempty"`
	Layer2   float64 `json:"layer2,omitempty"`
	// Next is the other chain with the most of it, and NextShare its
	// share.
	Next      string  `json:"next,omitempty"`
	NextShare float64 `json:"next_share,omitempty"`
	// By is the dashboard that counts it, Page its page and At when it
	// was read. By is empty where no dashboard counts the subject.
	By   string    `json:"by,omitempty"`
	Page string    `json:"page,omitempty"`
	At   time.Time `json:"at,omitzero"`
}

// Counted says a dashboard counts the subject, so the share has numbers.
func (s Share) Counted() bool { return s.By != "" }

// The subjects a dashboard counts the shares of, keys of
// stories.Subjects, which the reader gives and the judge answers.
const (
	ShareDeFi        = "defi"
	ShareStablecoins = "stablecoins"
	ShareLending     = "lending"
	ShareExchanges   = "exchanges"
	ShareStaking     = "staking"
	SharePerps       = "perps"
	SharePredictions = "predictions"
	ShareOptions     = "options"
)
