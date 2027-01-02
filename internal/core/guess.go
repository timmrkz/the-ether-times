package core

// Guess is a word memory expects at a place, or one that can stand in for another, and how sure it is, from 0 to 1.
type Guess struct {
	Word string  `json:"word"`
	Sure float32 `json:"sure"`
}
