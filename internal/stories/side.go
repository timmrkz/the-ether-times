package stories

import "context"

// SideBySide does a run of work, each piece an ask of the language model,
// up to n pieces at once, so a slot of the model's server that nobody else
// needs is not idle while one piece after another is asked. What has an
// order keeps it: next and done are called by the caller's own goroutine
// alone, one at a time, next for each piece in turn and done with what
// each gave in the same turn, however the answers came. So what they read
// and write needs no lock, and only work itself, which next gives, runs
// beside another.
//
// next says false when there is no piece i, and is asked again after each
// done, which may add one. An error of done, or ctx's end, ends the run:
// the pieces under way are stopped and waited for, and what they gave is
// left out. A fault in work comes out here, where the caller recovers from
// it as if there were one goroutine.
func SideBySide[T any](ctx context.Context, n int, next func(i int) (work func(context.Context) T, ok bool), done func(i int, got T) error) error {
	type answer struct {
		got   T
		fault any
	}
	var asked []chan answer
	working, stop := context.WithCancel(ctx)
	defer func() {
		stop()
		for _, a := range asked {
			<-a
		}
	}()
	for i, begun := 0, 0; ; i++ {
		for len(asked) < max(n, 1) {
			if err := ctx.Err(); err != nil {
				return err
			}
			work, ok := next(begun)
			if !ok {
				break
			}
			begun++
			came := make(chan answer, 1)
			asked = append(asked, came)
			go func() {
				var a answer
				defer func() {
					a.fault = recover()
					came <- a
				}()
				a.got = work(working)
			}()
		}
		if len(asked) == 0 {
			return nil
		}
		a := <-asked[0]
		asked = asked[1:]
		if a.fault != nil {
			panic(a.fault)
		}
		if err := done(i, a.got); err != nil {
			return err
		}
	}
}
