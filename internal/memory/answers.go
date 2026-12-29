package memory

import "ethertimes/internal/store"

// Keep keeps what was chosen for brief elsewhere, as research holds a question
// against sentences, see store.ChoiceAnswers.
func (m *Memory) Keep(brief string, chosen []store.Choice) error {
	return m.Store.AddChoices(brief, chosen)
}
