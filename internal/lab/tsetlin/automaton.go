package tsetlin

// automaton is a Tsetlin automaton with n states on each side: from 1 to n it
// leaves its literal out, from n+1 to 2n it holds it. A reward moves it deeper
// into the side it is on, a penalty towards the other.
type automaton int16

// holds says whether the literal is in the clause.
func (a automaton) holds(n int) bool { return int(a) > n }

// up moves the automaton one state towards holding its literal, and says
// whether it crossed over.
func (a *automaton) up(n int) bool {
	if int(*a) >= 2*n {
		return false
	}
	*a++
	return int(*a) == n+1
}

// down moves it one state towards leaving its literal out, and says whether it
// crossed over.
func (a *automaton) down(n int) bool {
	if *a <= 1 {
		return false
	}
	*a--
	return int(*a) == n
}
