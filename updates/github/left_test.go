package github

import (
	"context"
	_ "embed"
	"testing"
	"time"
)

// The jobs of the run of 240's commit, cut to the fields read.
//
//go:embed testdata/jobs.json
var jobsAnswer []byte

const jobsPath = "actions/runs/50307373228/jobs"

// at is a time on 18 December 2026, when 240's commit was built.
func at(clock string) time.Time {
	t, err := time.Parse(time.RFC3339, "2026-12-18T"+clock+"Z")
	if err != nil {
		panic(err)
	}
	return t
}

// With a build usually taking ten minutes, 42 seconds of it are the wait
// for a Mac and 174 the publish. What is left falls as time passes and as
// each part begins, stands still while a part runs over its time, and
// says why once that is more than a minute.
func TestHowLongABuildStillTakes(t *testing.T) {
	t.Parallel()
	waiting := Build{What: Building, Begun: at("12:00:00")}
	onMac := Build{What: Building, Begun: at("12:00:00"), OnMac: at("12:00:30")}
	made := Build{What: Building, Begun: at("12:00:00"), Made: at("12:07:00")}
	llama := Build{What: Building, Begun: at("12:00:00"), LlamaFirst: true}
	for _, c := range []struct {
		name  string
		build Build
		now   string
		want  Left
	}{
		{"just begun", waiting, "12:00:00", Left{Seconds: 600}},
		{"this Mac's clock behind GitHub's", waiting, "11:59:00", Left{Seconds: 600}},
		{"no Mac yet, as usual", waiting, "12:00:30", Left{Seconds: 570, Share: 0.05}},
		{"no Mac well after one usually comes, counted from when one does", waiting, "12:05:00", Left{Seconds: 558, Share: 0.07, Slow: Waiting}},
		{"llama-server is compiled first", llama, "12:01:00", Left{Seconds: 558, Share: 0.07, Slow: Llama}},
		{"a Mac has it, sooner than usual", onMac, "12:00:30", Left{Seconds: 558, Share: 0.07}},
		{"on the Mac for three minutes", onMac, "12:03:30", Left{Seconds: 378, Share: 0.37}},
		{"a little over its time on the Mac", onMac, "12:07:30", Left{Seconds: 174, Share: 0.71}},
		{"well over its time on the Mac", onMac, "12:09:30", Left{Seconds: 174, Share: 0.71, Slow: Late}},
		{"being published", made, "12:07:54", Left{Seconds: 120, Share: 0.8}},
		{"should be there any moment, and is not said to be done", made, "12:10:00", Left{Seconds: 0, Share: 0.99}},
		{"well over its time being published", made, "12:12:00", Left{Seconds: 0, Share: 0.99, Slow: Late}},
	} {
		t.Run(c.name, func(t *testing.T) {
			t.Parallel()
			got := c.build.Left(at(c.now), 10*time.Minute)
			if got == nil {
				t.Fatal("said nothing")
			}
			if got.Seconds != c.want.Seconds || got.Slow != c.want.Slow || got.Share < c.want.Share-0.001 || got.Share > c.want.Share+0.001 {
				t.Errorf("said %+v, want %+v", *got, c.want)
			}
		})
	}
	if got := waiting.Left(at("12:00:00"), 0); got == nil || got.Seconds != 360 {
		t.Errorf("with no build to go by it said %+v, want 360 seconds", got)
	}
	for _, b := range []Build{{}, {What: Building}, {What: Failed, Begun: at("12:00:00")}, {What: Nothing, Begun: at("12:00:00")}} {
		if got := b.Left(at("12:01:00"), 10*time.Minute); got != nil {
			t.Errorf("%+v said %+v, want nothing", b, *got)
		}
	}
}

// When each part of a build began comes from its run and the run's jobs,
// and what cannot be read of it takes nothing away from the build being on
// its way.
func TestWhenThePartsOfABuildBegan(t *testing.T) {
	t.Parallel()
	running := `"status": "completed"=>"status": "in_progress"`
	begun, onMac := at("13:41:52"), at("13:42:33")
	for _, c := range []struct {
		name string
		swap map[string]string
		want Build
	}{
		{"over, and being published", nil, Build{What: Building, Begun: begun, Made: at("13:45:24")}},
		{"on the Mac", map[string]string{runsPath: running, jobsPath: string(jobsAnswer)}, Build{What: Building, Begun: begun, OnMac: onMac}},
		{"waiting for a Mac, whose job has a start too", map[string]string{runsPath: running, jobsPath: `{"jobs": [{"name": "build", "status": "queued", "started_at": "2026-12-18T13:42:30Z"}]}`}, Build{What: Building, Begun: begun}},
		{"llama-server compiled before it", map[string]string{runsPath: running, jobsPath: `{"jobs": [{"name": "llama", "status": "in_progress", "started_at": "2026-12-18T13:42:20Z"}]}`}, Build{What: Building, Begun: begun, LlamaFirst: true}},
		{"no app built, while the run goes on", map[string]string{runsPath: running, jobsPath: `{"jobs": [{"name": "build", "status": "completed", "conclusion": "skipped", "started_at": "2026-12-18T13:42:30Z"}, {"name": "tool", "status": "in_progress", "started_at": "2026-12-18T13:42:30Z"}]}`}, Build{What: Nothing}},
		{"before its job is made", map[string]string{runsPath: running, jobsPath: `{"jobs": [{"name": "which", "status": "in_progress", "started_at": "2026-12-18T13:41:54Z"}]}`}, Build{What: Building, Begun: begun}},
		{"jobs that cannot be read", map[string]string{runsPath: running, jobsPath: `not json`}, Build{What: Building}},
		{"jobs that are not answered", map[string]string{runsPath: running}, Build{What: Building}},
		{"a start that is no time", map[string]string{runsPath: `"run_started_at": "2026=>"run_started_at": "soon, 2026`}, Build{What: Building, Made: at("13:45:24")}},
		{"failed", map[string]string{runsPath: `"conclusion": "success"=>"conclusion": "failure"`}, Build{What: Failed}},
	} {
		t.Run(c.name, func(t *testing.T) {
			t.Parallel()
			g := newFakeGitHub(t, answers(c.swap))
			got, err := g.client("a-token").Coming(context.Background(), built)
			if err != nil {
				t.Fatal(err)
			}
			if got.What != c.want.What || !got.Begun.Equal(c.want.Begun) || !got.OnMac.Equal(c.want.OnMac) || !got.Made.Equal(c.want.Made) || got.LlamaFirst != c.want.LlamaFirst {
				t.Errorf("said %+v, want %+v", got, c.want)
			}
		})
	}
}

// Whatever GitHub answers of a run's jobs and whenever it says they began,
// what is left of a build is a time that can be shown, and never done.
func FuzzParseJobs(f *testing.F) {
	f.Add(jobsAnswer, int64(100))
	f.Add([]byte(`{"jobs": [{"name": "build", "status": "in_progress", "started_at": "9999-12-31T23:59:59Z"}]}`), int64(-1))
	f.Fuzz(func(t *testing.T, data []byte, after int64) {
		jobs, err := ParseJobs(data)
		if err != nil {
			return
		}
		begun := at("13:41:52")
		b := Build{What: Building, Begun: begun, OnMac: jobs.OnMac, LlamaFirst: jobs.Llama}
		left := b.Left(begun.Add(time.Duration(after)), 6*time.Minute)
		if left.Seconds < 0 || left.Seconds > 360 || left.Share < 0 || left.Share >= 1 {
			t.Fatalf("%+v has %+v left", b, *left)
		}
	})
}
