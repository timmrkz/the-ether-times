// Package tsetlin is the Tsetlin Machine as Granmo wrote it down in 2018,
// arXiv 1804.01508, ported from the user's own getlin at commit c1e9af4 of
// November 2022 (github.com/phoebetronic/getlin, MIT), the version that
// follows the paper and finds 93.7 % of noisy XOR. It knows no text, only bits.
//
// A Machine learns one yes or no. Its clauses are conjunctions of literals, a
// literal being an input bit or its negation, and every literal of every clause
// has a Tsetlin automaton that decides whether the clause holds it. Half the
// clauses vote for yes and half against, and feedback of two types teaches
// them: Type I makes a clause that should fire more like the input and forgets
// at random what it does not need, Type II makes a clause that fired where it
// should not hold a literal that is false there. The margin T stops feedback
// once enough clauses agree, so the clauses spread over the patterns instead
// of all learning the same one. Classes is one Machine for each of several
// answers, as the paper's multi-class machine.
//
// What the paper leaves open and this follows: a clause that holds no literal
// fires while learning and not while guessing, as the paper says, so an empty
// clause can be taught but never votes.
package tsetlin
