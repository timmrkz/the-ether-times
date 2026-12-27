package lab

// Tests are the tests of this build, in the order they run.
var Tests = []Test{
	{
		Key: "own", Tab: "Own facts only",
		Name:  "Do drafts stay with their story once the facts of other matters are left out?",
		Does:  "Research often keeps facts of pages about something else. This looks for them with the embedding model in 6 stories and drafts each story twice, with all its facts and with its own alone. Your drafts stay as they are.",
		Costs: "Costs nothing.", Seconds: 80, Cases: mixed,
		try: ownFacts,
	},
}

// mixed are stories sent from 21 to 25 December 2026 with facts of other
// matters, by hand from 10 of 30 to 28 of 29. In the first four 16 of 28 drafts
// told of them. Of the fifth and the sixth no draft was read before.
var mixed = []Case{
	{No: 1, Brief: "2026-12-22", Story: "78694a55ab5675c8"},
	{No: 2, Brief: "2026-12-21", Story: "e0f3c6c63c0d8c47"},
	{No: 3, Brief: "2026-12-22", Story: "3e710abeb6ea642b"},
	{No: 4, Brief: "2026-12-25", Story: "f4c4862291e407e5"},
	{No: 5, Brief: "2026-12-24", Story: "37a01abbc3e28933"},
	{No: 6, Brief: "2026-12-21", Story: "fbfb5babcabd7a23"},
}
