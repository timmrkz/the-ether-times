package lab

// Tests are the tests of this build, in the order they run.
var Tests = []Test{
	{
		Key: "onepage", Tab: "One page",
		Name:  "Does one page say each sentence research summed up?",
		Does:  "Takes what research summed up of 48 stories you took in, sentence by sentence, and asks of the pages it read whether one alone says it. A sentence no page says is a hole: two pages were joined there that may not belong together. Your stories stay as they are.",
		Costs: "Costs nothing.", Seconds: 6, Cases: summedUp,
		Says: Words{Told: "Each has a page", Hole: "Has a hole"}, Head: "Sentences",
		Means: "Each has a page is a story where one page alone says each sentence, or each thing a sentence says of somebody with a name. A hole is what no page says so. The report has them.",
		try:   onePage,
	},
}

// Parked are tests that wait in another pull request. Nothing runs them.
var Parked = []Test{
	{
		Key: "near", Tab: "Own facts only",
		Name:  "Do drafts stay with their story once the facts of other matters are left out?",
		Does:  "Research often keeps facts of pages about something else. This looks for them with the embedding model in 6 stories and drafts each story twice, with all its facts and with its own alone. Your drafts stay as they are.",
		Costs: "Costs nothing.", Seconds: 65, Cases: mixed,
		Says: Words{Told: "Drafted twice", Whole: "Nothing to leave out"}, Head: "Left out",
		Means: "Drafted twice is a story drafted from every fact research kept, and from those of pages about the story alone. Left out is how many facts the second time did without. The report has both.",
		try:   ownFacts,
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

// summedUp are the stories taken into the briefs of 21 to 26 December 2026 that
// research summed up, all of them, none picked.
var summedUp = []Case{
	{No: 1, Brief: "2026-12-21", Story: "4cfe4c01de2eaa9d"},
	{No: 2, Brief: "2026-12-21", Story: "b945d98db8bf1fba-2"},
	{No: 3, Brief: "2026-12-21", Story: "ea3669b579403e3c"},
	{No: 4, Brief: "2026-12-21", Story: "ff5a488d059f33ea"},
	{No: 5, Brief: "2026-12-21", Story: "ca1a3f9b2cc92684"},
	{No: 6, Brief: "2026-12-21", Story: "b343d09ad27cfbee"},
	{No: 7, Brief: "2026-12-21", Story: "e0f3c6c63c0d8c47"},
	{No: 8, Brief: "2026-12-21", Story: "fbfb5babcabd7a23"},
	{No: 9, Brief: "2026-12-22", Story: "f87383f3e2420f67"},
	{No: 10, Brief: "2026-12-22", Story: "8ea0370c175ad78d"},
	{No: 11, Brief: "2026-12-22", Story: "257c6f2b9964cb13"},
	{No: 12, Brief: "2026-12-22", Story: "df913a810a79e471"},
	{No: 13, Brief: "2026-12-22", Story: "aa8f21764334215f"},
	{No: 14, Brief: "2026-12-22", Story: "3e710abeb6ea642b"},
	{No: 15, Brief: "2026-12-22", Story: "78694a55ab5675c8"},
	{No: 16, Brief: "2026-12-22", Story: "6405bba68703bb02"},
	{No: 17, Brief: "2026-12-23", Story: "927abcf00b6b7bdc"},
	{No: 18, Brief: "2026-12-23", Story: "86c4840c70984322"},
	{No: 19, Brief: "2026-12-23", Story: "b093555cae58c9ab"},
	{No: 20, Brief: "2026-12-23", Story: "5acc0f1de2309d4f"},
	{No: 21, Brief: "2026-12-23", Story: "23754f9c58de837c"},
	{No: 22, Brief: "2026-12-23", Story: "375b21da497c79d4"},
	{No: 23, Brief: "2026-12-23", Story: "b1b0be246b03c0f8"},
	{No: 24, Brief: "2026-12-23", Story: "5fdbc3aea6857919"},
	{No: 25, Brief: "2026-12-24", Story: "1a9229bfe74c6b33"},
	{No: 26, Brief: "2026-12-24", Story: "929bf288881d3efa"},
	{No: 27, Brief: "2026-12-24", Story: "a484baeea20606f4"},
	{No: 28, Brief: "2026-12-24", Story: "d97b95a7bd56cd26"},
	{No: 29, Brief: "2026-12-24", Story: "72977fa9499f4683"},
	{No: 30, Brief: "2026-12-24", Story: "edf8144f13ee8728"},
	{No: 31, Brief: "2026-12-24", Story: "1288b6c496f4fc65"},
	{No: 32, Brief: "2026-12-24", Story: "37a01abbc3e28933"},
	{No: 33, Brief: "2026-12-25", Story: "69fbd99f79c65060"},
	{No: 34, Brief: "2026-12-25", Story: "2df624ec4dc6fd8f"},
	{No: 35, Brief: "2026-12-25", Story: "36e9674963dcad9f"},
	{No: 36, Brief: "2026-12-25", Story: "f0f7e297e2ef031d"},
	{No: 37, Brief: "2026-12-25", Story: "17ae6ab9c2aaa60c"},
	{No: 38, Brief: "2026-12-25", Story: "f4c4862291e407e5"},
	{No: 39, Brief: "2026-12-25", Story: "816555dbfc1ff876"},
	{No: 40, Brief: "2026-12-25", Story: "bbeb44011cb8db17"},
	{No: 41, Brief: "2026-12-26", Story: "e6a13666f03558c8"},
	{No: 42, Brief: "2026-12-26", Story: "f6379c8173d06e64"},
	{No: 43, Brief: "2026-12-26", Story: "c84a967467b12eec"},
	{No: 44, Brief: "2026-12-26", Story: "9036405df9587ff7"},
	{No: 45, Brief: "2026-12-26", Story: "32a79e62c6afe95c"},
	{No: 46, Brief: "2026-12-26", Story: "bb7bf1acbeae750b"},
	{No: 47, Brief: "2026-12-26", Story: "0fc5e71c6b394fa3"},
	{No: 48, Brief: "2026-12-26", Story: "9299d4f14278e6e0"},
}
