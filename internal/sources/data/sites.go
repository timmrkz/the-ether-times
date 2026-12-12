package data

import "ethertimes/internal/store"

// growthepie is growthepie's charts of Ethereum's transactions and
// active addresses.
var growthepie = site{
	Address: "https://www.growthepie.com",
	Name:    "growthepie",
	kinds: map[string]kind{
		"txcount": {address: fixedAddress("https://api.growthepie.com/v1/metrics/chains/ethereum/txcount.json"),
			page: fixedAddress("https://www.growthepie.com/fundamentals/transaction-count"),
			name: named("Weekly transactions on Ethereum"), unit: Count, flow: Sum, parse: parseGrowthepie},
		"daa": {address: fixedAddress("https://api.growthepie.com/v1/metrics/chains/ethereum/daa.json"),
			page: fixedAddress("https://www.growthepie.com/fundamentals/daily-active-addresses"),
			name: named("Daily active addresses on Ethereum, weekly average"), unit: Count, flow: Mean, parse: parseGrowthepie},
	},
	fixed: []store.Place{
		{Kind: "txcount", Name: "Transactions on Ethereum"},
		{Kind: "daa", Name: "Daily active addresses on Ethereum"},
	},
}

// ethbeat is ETHBEAT's charts of what the layer 2s secure and do.
var ethbeat = site{
	Address: "https://ethbeat.org",
	Name:    "ETHBEAT",
	kinds: map[string]kind{
		"tvs": {address: fixedAddress("https://api.ethbeat.org/v1/tvs?range=max"),
			page: fixedAddress("https://ethbeat.org/scaling/value-secured"),
			name: named("Value secured by layer 2s"), unit: USD, parse: parseEthbeatTVS},
		"activity": {address: fixedAddress("https://api.ethbeat.org/v1/activity?range=max"),
			page: fixedAddress("https://ethbeat.org/scaling/activity"),
			name: named("Weekly operations on layer 2s"), unit: Count, flow: Sum, parse: parseEthbeatActivity},
	},
	fixed: []store.Place{
		{Kind: "tvs", Name: "Value secured by layer 2s"},
		{Kind: "activity", Name: "Operations on layer 2s"},
	},
}
