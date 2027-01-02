package lens

import (
	"fmt"
	"slices"
	"testing"
)

// among is the lines told of line beside what farmers do, which shows how each of its acts is told.
func among(line string) []string {
	text := []string{line}
	for i := range 12 {
		text = append(text, fmt.Sprintf("Farmer%d can pay the crew in goats.", i), fmt.Sprintf("Farmer%d built %d sheds.", i, i+2),
			fmt.Sprintf("Farmer%d lacks a shed.", i), fmt.Sprintf("Farmer%d can serve the zoo.", i), fmt.Sprintf("Farmer%d counts %d goats.", i, i+2),
			fmt.Sprintf("Farmer%d sells goats.", i), fmt.Sprintf("Farmer%d plans to build sheds.", i), fmt.Sprintf("Farmer%d is cutting hay.", i),
			fmt.Sprintf("Farmer%d rejected the offer.", i), fmt.Sprintf("Farmer%d lost %d goats.", i, i+2), fmt.Sprintf("Farmer%d waited two days.", i))
	}
	return toldOf(text...)
}

// Blind readers found lines that lacked what for, when or which ones: "firms can no longer serve clients" was told of
// firms that lack a licence, so it was false.
func TestALineSaysWhatForWhenAndWhichOnes(t *testing.T) {
	t.Parallel()
	for line, want := range map[string]string{
		"Coin supply falls 12% as Vaultco adds 40 wallets.":                      "Coin supply falls 12% as Vaultco adds 40 wallets.",
		"Vaultco built a bridge so agents can pay farmers in gold.":              "Vaultco built a bridge so agents can pay farmers in gold.",
		"Losses are counted only when Vaultco sells coins.":                      "Losses are counted only when Vaultco sells coins.",
		"Providers that lack authorisation can no longer serve Vaultco clients.": "Providers that lack authorisation can no longer serve Vaultco clients.",
		"Vaultco plans to move from Porto to Turin.":                             "Vaultco plans to move from Porto to Turin.",
		"Vaultco sold 29 coins in November, cutting its debt by $3 million.":     "Vaultco sold 29 coins in November, cutting its debt by $3 million.",
	} {
		if told := among(line); !slices.Contains(told, want) {
			t.Errorf("of %q it tells %q, want %q", line, told, want)
		}
	}
}

// A claim somebody turned down was told as if it was so, and "were due to expire" lost its "due to".
func TestALineThatWouldSaySomethingElseIsNotTold(t *testing.T) {
	t.Parallel()
	for line, never := range map[string]string{
		"Losses are counted only when Vaultco sells coins.":         "Vaultco sells coins.",
		"Gateway rejected the claim that Vaultco lost 29 coins.":    "Vaultco lost 29 coins.",
		"Vaultco's notes were due to expire in Porto on Friday.":    "Vaultco's notes were expire in Porto on Friday.",
		"Coin supply falls 12% as Vaultco adds 40 wallets.":         "Coin supply falls 12% as Vaultco.",
		"Zenbank waited exactly two days after Vaultco lost coins.": "Zenbank waited exactly two days.",
	} {
		if told := among(line); slices.Contains(told, never) {
			t.Errorf("of %q it tells %q", line, told)
		}
	}
}

// Once the kept lines tell an act in no such way, the line itself is how it is told, unless it misses what was done.
func TestAnActIsToldTheWayItsOwnLineHasIt(t *testing.T) {
	t.Parallel()
	if want := "Vaultco swapped 12 coins with Zenbank under a law."; !slices.Contains(toldOf(want), want) {
		t.Errorf("it tells %q, want %q", toldOf(want), want)
	}
	// Farmers always lose something, so "lost in Porto" misses what.
	if told := among("Vaultco lost in Porto under a law."); len(told) > 0 {
		t.Errorf("it tells %q, which misses what", told)
	}
}
