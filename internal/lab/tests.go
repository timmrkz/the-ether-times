package lab

// Tests are the tests of this build, in the order they run.
var Tests = []Test{
	{
		Key: "near", Tab: "Own facts only",
		Name:  "Do drafts stay with their story once the facts of other matters are left out?",
		Does:  "Research often keeps facts of pages about something else. This looks for them with the embedding model in 6 stories and drafts each story twice, with all its facts and with its own alone. Your drafts stay as they are.",
		Costs: "Costs nothing.", Seconds: 65, Cases: mixed,
		try: ownFacts,
	},
}

// mixed are stories sent from 21 to 25 December 2026 with facts of other
// matters. In the user's run of 27 December the first two told of them as often
// with their own facts alone, 6 drafts of 8, see stories.OwnFacts. The others
// were not drafted by this test before, and the third has a note too.
var mixed = []Case{
	{No: 1, Brief: "2026-12-22", Story: "78694a55ab5675c8"},
	{No: 2, Brief: "2026-12-25", Story: "f4c4862291e407e5"},
	{No: 3, Brief: "2026-12-25", Story: "17ae6ab9c2aaa60c"},
	{No: 4, Brief: "2026-12-22", Story: "257c6f2b9964cb13"},
	{No: 5, Brief: "2026-12-23", Story: "23754f9c58de837c"},
	{No: 6, Brief: "2026-12-23", Story: "5fdbc3aea6857919"},
}
