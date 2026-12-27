package lab

// Tests are the tests of this build, in the order they run.
var Tests = []Test{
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
