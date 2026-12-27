package lab

import "context"

// The questions of the tests are 27 of the 51 research left open in
// the briefs of 16 to 26 December 2026, each looked up by hand on GitHub on the
// 26th. Their words stay in the briefs, on the user's Mac. A page goes in only
// where its answer stands within what the app keeps of it, sources.MaxWhole.

// Tests are the tests of this build, in the order they run.
var Tests = []Test{
	{
		Key: "had", Tab: "Already had",
		Name:  "Does research find the answers it already had?",
		Does:  "Asks 12 questions again that research left open, though the answer stood on a page it had opened, on a page of the story, or in what it had kept.",
		Costs: "Costs nothing.", Seconds: 30, Cases: had,
		try: func(ctx context.Context, l *Lab, s asked, c Case) (Outcome, error) {
			return l.ask(ctx, s, c, c.Pages, how{}, Outcome{})
		},
	},
	{
		Key: "github", Tab: "Found on GitHub",
		Name:  "Does GitHub's own search find more?",
		Does:  "Searches GitHub for 15 questions with your key, its documents, pull requests, issues, projects and their last releases, and has research read what it finds. A page on GitHub answers 7 of them. For the other 8 none is known, so an answer there may be wrong.",
		Costs: "Costs nothing.", Seconds: 55, Cases: onGitHub,
		try: searchGitHub,
	},
	{
		Key: "whole", Tab: "Whole pages",
		Name:  "Does research find more in a whole page?",
		Does:  "Asks the 12 questions of Already had again, of every sentence research has read, where today it is shown the six that share the rarest words with the question. Each is asked three times, to see whether its answer stays. The first counts.",
		Costs: "Costs nothing.", Seconds: 25, Cases: had,
		try: func(ctx context.Context, l *Lab, s asked, c Case) (Outcome, error) {
			return l.ask(ctx, s, c, c.Pages, how{whole: true}, Outcome{})
		},
	},
	{
		Key: "card", Tab: "With a card",
		Name:  "Do drafts get better with what the app read before?",
		Does:  "Asks of 18 stories what a newcomer would, looks for the answers in everything the app read on the days before, and drafts each story twice, with the answers and without. Before the first story it reads all of that again, which takes up to half an hour. Your drafts stay as they are.",
		Costs: "Costs nothing.", Seconds: 245, Cases: withCard,
		try: draftTwice,
	},
}

// withCard are the stories of the briefs of 25 and 26 December 2026, all of
// them, none picked. The memory was worked out on questions of the days before.
var withCard = []Case{
	{No: 1, Brief: "2026-12-25", Story: "bbeb44011cb8db17"},
	{No: 2, Brief: "2026-12-25", Story: "36e9674963dcad9f"},
	{No: 3, Brief: "2026-12-25", Story: "17ae6ab9c2aaa60c"},
	{No: 4, Brief: "2026-12-25", Story: "f4c4862291e407e5"},
	{No: 5, Brief: "2026-12-25", Story: "2df624ec4dc6fd8f"},
	{No: 6, Brief: "2026-12-25", Story: "816555dbfc1ff876"},
	{No: 7, Brief: "2026-12-25", Story: "f0f7e297e2ef031d"},
	{No: 8, Brief: "2026-12-25", Story: "69fbd99f79c65060"},
	{No: 9, Brief: "2026-12-26", Story: "e6a13666f03558c8"},
	{No: 10, Brief: "2026-12-26", Story: "f6379c8173d06e64"},
	{No: 11, Brief: "2026-12-26", Story: "bb7bf1acbeae750b"},
	{No: 12, Brief: "2026-12-26", Story: "c84a967467b12eec"},
	{No: 13, Brief: "2026-12-26", Story: "32a79e62c6afe95c"},
	{No: 14, Brief: "2026-12-26", Story: "9b691e108c84c16f"},
	{No: 15, Brief: "2026-12-26", Story: "9036405df9587ff7"},
	{No: 16, Brief: "2026-12-26", Story: "d0cb2bfe3afbb4d3"},
	{No: 17, Brief: "2026-12-26", Story: "6b02fa7c06398e4e"},
	{No: 18, Brief: "2026-12-26", Story: "7c215a5cd2864881"},
}

// had are questions whose answer research had: on Pages, which it had opened or
// which are the story's own, or without any in the facts of its file.
var had = []Case{
	{No: 5, Brief: "2026-12-16", Story: "9df9a657b9a76931", Question: 10, Pages: []string{"https://eips.ethereum.org/EIPS/eip-8347"}, Says: [][]string{{"block's writes", "both trees"}, {"every block", "both trees"}}},
	{No: 6, Brief: "2026-12-16", Story: "9df9a657b9a76931", Question: 11, Pages: []string{"https://eips.ethereum.org/EIPS/eip-8347"}, Says: [][]string{{"hard fork", "canonical"}}},
	{No: 12, Brief: "2026-12-19", Story: "b3943a2f925f9023", Question: 8, Pages: []string{"https://gist.github.com/josephpoon/635f7cc79526cad50278d02e41048778"}, Says: [][]string{{"516,808"}, {"55,624"}}},
	{No: 14, Brief: "2026-12-20", Story: "e45cb719b76130db", Question: 8, Says: [][]string{{"Smart Collateral", "DEX"}}},
	{No: 20, Brief: "2026-12-21-2", Story: "03da583cb8955b64", Question: 8, Pages: []string{"https://github.com/jiayaoqijia/leanVM-rattle"}, Says: [][]string{{"times slower"}}},
	{No: 21, Brief: "2026-12-21-2", Story: "03da583cb8955b64", Question: 9, Pages: []string{"https://github.com/jiayaoqijia/leanVM-rattle"}, Says: [][]string{{"byte for byte"}}},
	{No: 28, Brief: "2026-12-22", Story: "6405bba68703bb02", Question: 8, Pages: []string{"https://github.com/Lucid-Computing/sekisho"}, Says: [][]string{{"748,509"}, {"311,721"}}},
	{No: 29, Brief: "2026-12-22", Story: "6405bba68703bb02", Question: 9, Pages: []string{"https://github.com/Lucid-Computing/sekisho"}, Says: [][]string{{"87.4"}, {"60.4"}}},
	{No: 36, Brief: "2026-12-23", Story: "375b21da497c79d4", Question: 12, Says: [][]string{{"needs a fork"}, {"requires a fork"}}},
	{No: 37, Brief: "2026-12-23", Story: "375b21da497c79d4", Question: 13, Pages: []string{"https://pqtracker.xyz/updates/eth-eip-8554-gossipsub-beacon-chunks-draft-2026-12-23"}, Says: [][]string{{"99%", "3 seconds"}, {"missed", "3 seconds"}}},
	{No: 39, Brief: "2026-12-24", Story: "edf8144f13ee8728", Question: 8, Pages: []string{"https://coinaconda.com/2026/12/24/binance-wallet-blocks-new-approvals-for-butter-network-router-v3-urges-users-to-revoke-old-ones/"}, Says: [][]string{{"0xEE030ec6F4307411607E55aCD08e628Ae6655B86"}}},
	{No: 51, Brief: "2026-12-26", Story: "9299d4f14278e6e0", Question: 10, Says: [][]string{{"9.0.0"}, {"26.12.1"}}},
}

// onGitHub are questions a page of GitHub answers that research never opened,
// and then those no page was found for by hand.
var onGitHub = []Case{
	{No: 9, Brief: "2026-12-18", Story: "c9e30bf8f1eae2c3", Question: 12, Pages: []string{"https://eips.ethereum.org/EIPS/eip-8148"}, Says: [][]string{{"MIN_ACTIVATION_BALANCE", "MAX_EFFECTIVE_BALANCE_ELECTRA"}}},
	{No: 16, Brief: "2026-12-20", Story: "5c6aa0fce194944d", Question: 10, Pages: []string{"https://eips.ethereum.org/EIPS/eip-8141"}, Says: [][]string{{"6772"}, {"6,772"}, {"23500"}, {"23,500"}}},
	{No: 17, Brief: "2026-12-20", Story: "1aad0cdf62e1d768", Question: 10, Pages: []string{"https://github.com/l2beat/l2beat/pull/14488"}, Says: [][]string{{"l1TxOrigin"}, {"never crossed P2P"}, {"first tx is enough"}}},
	{No: 43, Brief: "2026-12-25", Story: "f0f7e297e2ef031d", Question: 10, Pages: []string{"https://github.com/dore202eth/awesome-ethereum-ai"}, Says: [][]string{{"GPT 6.3 Astra", "Claude Fable 5.2"}}},
	{No: 46, Brief: "2026-12-25", Story: "f4c4862291e407e5", Question: 11, Pages: []string{"https://github.com/NethermindEth/nethermind/releases/tag/2.0.0"}, Says: [][]string{{"1.80"}, {"1.8×"}, {"1.8x"}, {"1.8 times"}, {"2.55"}}},
	{No: 47, Brief: "2026-12-25", Story: "f4c4862291e407e5", Question: 13, Pages: []string{"https://github.com/NethermindEth/docs/blob/main/docs/fundamentals/archive-snapshots.md", "https://github.com/NethermindEth/nethermind/releases/tag/2.0.0"}, Says: [][]string{{"2.2 TB"}, {"2.1 TB"}, {"3 TB"}}},
	{No: 50, Brief: "2026-12-26", Story: "bb7bf1acbeae750b", Question: 10, Pages: []string{"https://github.com/quantstamp/l2-security-framework"}, Says: [][]string{{"only one sequencer"}, {"single centralized sequencer"}, {"censor transactions"}}},
	{No: 2, Brief: "2026-12-16", Story: "21721491cda9e094", Question: 11},
	{No: 4, Brief: "2026-12-16", Story: "9df9a657b9a76931", Question: 8},
	{No: 10, Brief: "2026-12-19", Story: "972b132ddbe709f3", Question: 8},
	{No: 13, Brief: "2026-12-19", Story: "881da6c6d49cb787", Question: 10},
	{No: 19, Brief: "2026-12-21-2", Story: "c33a815d5d085a6b", Question: 12},
	{No: 26, Brief: "2026-12-22", Story: "78694a55ab5675c8", Question: 11},
	{No: 41, Brief: "2026-12-24", Story: "37a01abbc3e28933", Question: 10},
	{No: 44, Brief: "2026-12-25", Story: "f0f7e297e2ef031d", Question: 11},
}
