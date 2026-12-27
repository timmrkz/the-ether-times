package github

// How long the build of a channel's newest commit still takes, so the
// Updates page says so beside it, as Tim asked on 27 December 2026: "the
// app just says, well, there's a new commit, now wait for it, and nobody
// knows how long". GitHub says when each part of a build began, and the
// builds published last say how long one usually takes, see
// updates.List.Usual. Nothing here is asked of a build that is over.
//
// Measured on the 154 builds of 25 to 27 December 2026, worked out again
// every 20 seconds from what GitHub had said by then: half of what is said
// is less than 30 seconds off, and nine in ten less than about three
// minutes. What is left over is the Mac GitHub gives, some take twice as long as others,
// which nothing says beforehand.

import (
	"encoding/json"
	"fmt"
	"time"
)

// Build is what became of a commit's build, and when each part of one on
// its way began. A time is zero while its part has not begun, and all of
// them are when GitHub did not say.
type Build struct {
	What Coming
	// Begun is when the run began, its newest attempt, OnMac when a Mac
	// began to build the app, and Made when the run ended with the app
	// built, so only its publish is still to come.
	Begun, OnMac, Made time.Time
	// LlamaFirst is a build that waits for llama-server, which a Mac
	// compiles before it when it changed.
	LlamaFirst bool
}

// Slow is why a build takes longer than usual.
type Slow string

const (
	// Waiting is a build no Mac has begun yet, well after one usually
	// has: GitHub has none free.
	Waiting Slow = "waiting"
	// Llama is a build that waits for llama-server, see
	// Build.LlamaFirst.
	Llama Slow = "llama"
	// Late is a part that runs well over the time it usually takes.
	Late Slow = "late"
)

// Left is how long a build still takes, about.
type Left struct {
	// Seconds is the time until the app finds the build, and of one that
	// waits for a Mac the time from the moment it has one.
	Seconds int `json:"seconds"`
	// Share is how much of the build is done, from 0 up to but never 1,
	// since only the build itself being there says it is.
	Share float64 `json:"share"`
	Slow  Slow    `json:"slow"`
}

const (
	// usualBuild is how long a build takes when no build says, the median
	// of the 154 measured: 25 seconds until a Mac has it, 223 on the Mac
	// and 103 until it is published.
	usualBuild = 6 * time.Minute
	// waitPart and publishPart are how much of a build, in hundredths, is
	// the wait for a Mac before it and the publish after it. The rest is
	// the Mac's.
	waitPart, publishPart = 7, 29
	// slack is how far over its usual time a part runs before it is
	// called slow. Half of all builds run over it, by definition, and
	// most by seconds.
	slack = time.Minute
	// mostShare is the most a build on its way is said to be done.
	mostShare = 0.99
)

// Left is how long the build still takes at now, when a whole one usually
// takes usual, or nil when it is not on its way or GitHub did not say when
// it began. It never goes up as time passes and the parts begin: a part
// that takes longer than usual holds it at what comes after that part.
func (b Build) Left(now time.Time, usual time.Duration) *Left {
	if b.What != Building || b.Begun.IsZero() {
		return nil
	}
	if usual <= 0 {
		usual = usualBuild
	}
	wait, publish := usual*waitPart/100, usual*publishPart/100
	// GitHub's clock and this Mac's may differ, so nothing began later
	// than now.
	since := func(t time.Time) time.Duration { return max(now.Sub(t), 0) }
	var left time.Duration
	var slow Slow
	switch {
	case !b.Made.IsZero():
		left = max(publish-since(b.Made), 0)
		if since(b.Made) > publish+slack {
			slow = Late
		}
	case !b.OnMac.IsZero():
		onMac := usual - wait - publish
		left = publish + max(onMac-since(b.OnMac), 0)
		if since(b.OnMac) > onMac+slack {
			slow = Late
		}
	default:
		left = usual - min(since(b.Begun), wait)
		switch {
		case b.LlamaFirst:
			slow = Llama
		case since(b.Begun) > wait+slack:
			slow = Waiting
		}
	}
	return &Left{
		Seconds: int(left / time.Second),
		Share:   min(1-left.Seconds()/usual.Seconds(), mostShare),
		Slow:    slow,
	}
}

// buildJob is the job of builds.yml that builds the app on a Mac, and
// llamaJob the one that compiles llama-server on one before it.
const (
	buildJob = "build"
	llamaJob = "llama"
)

// Jobs is where a run of builds.yml stands, by its jobs.
type Jobs struct {
	// OnMac is when a Mac began to build the app, zero while none has.
	OnMac time.Time
	// Llama is set while llama-server is compiled.
	Llama bool
	// Skipped is a run that builds no app, though it may go on: a push to
	// main that changes only the release tool builds that alone.
	Skipped bool
}

// ParseJobs reads GitHub's answer of a run's jobs, which is untrusted like
// every answer. A job that waits for a machine has a start too, the time
// it was made, and so has one that was skipped.
func ParseJobs(data []byte) (Jobs, error) {
	var raw struct {
		Jobs []struct {
			Name       string  `json:"name"`
			Status     string  `json:"status"`
			Conclusion *string `json:"conclusion"`
			Started    string  `json:"started_at"`
		} `json:"jobs"`
	}
	if err := json.Unmarshal(data, &raw); err != nil {
		return Jobs{}, fmt.Errorf("GitHub's list of a build's jobs is not one: %w", err)
	}
	var jobs Jobs
	for _, j := range raw.Jobs {
		begun := j.Status == "in_progress" || j.Status == "completed"
		switch {
		case j.Name == llamaJob:
			jobs.Llama = j.Status == "in_progress"
		case j.Name == buildJob && j.Conclusion != nil && *j.Conclusion == "skipped":
			jobs.Skipped = true
		case j.Name == buildJob && begun:
			jobs.OnMac = stamp(j.Started)
		}
	}
	return jobs, nil
}

// stamp is a time GitHub wrote, zero when it is not one, since a time that
// cannot be read is no reason to say nothing of the build.
func stamp(text string) time.Time {
	t, err := time.Parse(time.RFC3339, text)
	if err != nil {
		return time.Time{}
	}
	return t
}
