package main

import (
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"slices"
	"sort"
	"strings"
	"sync"
	"testing"
	"time"
)

// fakeGitHub answers what a test says GitHub knows, and keeps the release
// dev in memory. A commit missing from a map is one GitHub has nothing
// on. down makes every call fail, the way they do when GitHub is down.
type fakeGitHub struct {
	mu       sync.Mutex
	main     string
	shorts   map[string]string    // a shortened commit to its whole name
	compares map[string]string    // base...head to GitHub's word
	bases    map[string]string    // a commit to main's commit it branched from
	runs     map[string][2]string // a commit's newest build: status, conclusion
	done     map[string]buildRun  // a branch's newest build that ended well and left one
	readies  map[string]string    // a commit's Ready to update to
	open     []pull
	ended    []endedPull
	dirty    map[int]bool
	zips     map[string]int // a run of builds.yml to the builds it left
	files    map[string]string
	release  map[string]asset
	data     map[string][]byte
	jobs     map[int64][]job // a run to its jobs that failed
	green    string          // the commit the workflow last passed on
	issues   map[string]int  // the open issues a workflow opened, by title
	said     map[int]string  // the comments of an issue or a pull request
	// The branches whose copy of a workflow cannot be started by hand.
	undispatchable map[string]bool
	down           bool
	// What was done, in order, for the tests to read.
	did []string
	ids int64
}

var errDown = errors.New("GitHub is down")

func (f *fakeGitHub) failing() error {
	if f.down {
		return errDown
	}
	return nil
}

func (f *fakeGitHub) mainCommit() (string, error) { return f.main, f.failing() }

func (f *fakeGitHub) commit(short string) (string, error) {
	if s, ok := f.shorts[short]; ok {
		return s, f.failing()
	}
	return "", errors.Join(f.failing(), errNotFound)
}

func (f *fakeGitHub) compare(base, head string) (string, error) {
	return f.compares[base+"..."+head], f.failing()
}

func (f *fakeGitHub) mergeBase(head string) (string, error) {
	if b, ok := f.bases[head]; ok {
		return b, f.failing()
	}
	return "", errNotFound
}

// buildRun names a commit's run run-<commit>, which zips counts the
// builds of.
func (f *fakeGitHub) buildRun(commit string) (buildRun, error) {
	r, ok := f.runs[commit]
	if !ok {
		return buildRun{}, f.failing()
	}
	return buildRun{id: "run-" + commit, commit: commit, status: r[0], conclusion: r[1]}, f.failing()
}

func (f *fakeGitHub) finished(branch string) (buildRun, bool, error) {
	r, ok := f.done[branch]
	return r, ok, f.failing()
}

func (f *fakeGitHub) ready(commit string) (string, error) { return f.readies[commit], f.failing() }

func (f *fakeGitHub) setReady(commit, state, description, target string) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.readies == nil {
		f.readies = map[string]string{}
	}
	f.readies[commit] = state
	f.did = append(f.did, fmt.Sprintf("mark %s %s: %s %s", commit, state, description, target))
	return f.failing()
}

func (f *fakeGitHub) setWithMain(commit, state, description, target string) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.did = append(f.did, fmt.Sprintf("with main %s %s: %s", commit, state, description))
	return f.failing()
}

// dispatch fails for a branch in undispatchable, the way GitHub refuses
// a branch whose copy of the workflow cannot be started by hand.
func (f *fakeGitHub) dispatch(workflow, branch string, inputs map[string]string) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.undispatchable[branch] {
		return errors.New("GitHub answered 422 Unprocessable Entity: Workflow does not have 'workflow_dispatch' trigger")
	}
	f.did = append(f.did, fmt.Sprintf("dispatch %s on %s head %s main %s", workflow, branch, inputs["head"], inputs["main"]))
	return f.failing()
}

func (f *fakeGitHub) pulls() ([]pull, error) { return f.open, f.failing() }

func (f *fakeGitHub) endedPulls() ([]endedPull, error) { return f.ended, f.failing() }

func (f *fakeGitHub) conflicts(number int) (bool, error) { return f.dirty[number], f.failing() }

func (f *fakeGitHub) builds(run string) (int, error) { return f.zips[run], f.failing() }

func (f *fakeGitHub) fileAt(name, commit string) ([]byte, error) {
	if d, ok := f.files[name+"@"+commit]; ok {
		return []byte(d), f.failing()
	}
	return nil, errNotFound
}

func (f *fakeGitHub) assets() ([]asset, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	var all []asset
	for _, a := range f.release {
		all = append(all, a)
	}
	sort.Slice(all, func(i, j int) bool { return all[i].name < all[j].name })
	return all, f.failing()
}

func (f *fakeGitHub) download(a asset) ([]byte, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.data[a.name], f.failing()
}

// put is a file in the release, made at a time the test says.
func (f *fakeGitHub) put(name string, data []byte, at time.Time) {
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.release == nil {
		f.release, f.data = map[string]asset{}, map[string][]byte{}
	}
	f.ids++
	f.release[name] = asset{id: f.ids, name: name, created: at, updated: at}
	f.data[name] = data
}

// now is when the fake says a file is uploaded.
var now = time.Date(2026, 11, 14, 12, 0, 0, 0, time.UTC)

func (f *fakeGitHub) upload(name string, data []byte) error {
	if err := f.failing(); err != nil {
		return err
	}
	f.put(name, data, now)
	f.mu.Lock()
	f.did = append(f.did, "upload "+name)
	f.mu.Unlock()
	return nil
}

func (f *fakeGitHub) uploadNew(name string, data []byte) error {
	f.mu.Lock()
	_, there := f.release[name]
	f.mu.Unlock()
	if there {
		return f.failing()
	}
	return f.upload(name, data)
}

func (f *fakeGitHub) remove(a asset) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	delete(f.release, a.name)
	delete(f.data, a.name)
	f.did = append(f.did, "remove "+a.name)
	return f.failing()
}

func (f *fakeGitHub) rename(a asset, name string) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.release[name], f.data[name] = asset{id: a.id, name: name, created: a.created, updated: now}, f.data[a.name]
	delete(f.release, a.name)
	delete(f.data, a.name)
	f.did = append(f.did, "rename "+a.name+" "+name)
	return f.failing()
}

func (f *fakeGitHub) failedJobs(run int64) ([]job, error) { return f.jobs[run], f.failing() }

func (f *fakeGitHub) rerunFailed(run int64) error {
	f.did = append(f.did, fmt.Sprintf("rerun %d", run))
	return f.failing()
}

func (f *fakeGitHub) lastGreen(int64) (string, error) { return f.green, f.failing() }

func (f *fakeGitHub) openIssue(title string) (int, error) { return f.issues[title], f.failing() }

func (f *fakeGitHub) newIssue(title, body string, labels []string) (int, error) {
	if err := f.failing(); err != nil {
		return 0, err
	}
	if f.issues == nil {
		f.issues = map[string]int{}
	}
	f.ids++
	f.issues[title] = int(f.ids)
	f.did = append(f.did, fmt.Sprintf("open #%d %q %v\n%s", f.ids, title, labels, body))
	return int(f.ids), nil
}

func (f *fakeGitHub) comment(number int, body string) error {
	f.did = append(f.did, fmt.Sprintf("comment #%d\n%s", number, body))
	if f.said == nil {
		f.said = map[int]string{}
	}
	f.said[number] += body + "\n"
	return f.failing()
}

func (f *fakeGitHub) comments(number int) (string, error) { return f.said[number], f.failing() }

func (f *fakeGitHub) editIssue(number int, body string) error {
	f.did = append(f.did, fmt.Sprintf("edit #%d %s", number, body))
	return f.failing()
}

func (f *fakeGitHub) closeIssue(number int, why string) error {
	for title, n := range f.issues {
		if n == number {
			delete(f.issues, title)
		}
	}
	f.did = append(f.did, fmt.Sprintf("close #%d %s", number, why))
	return f.failing()
}

// A build is published for main or a pull request only when that
// channel's history holds its commit. A tag named main, pushed at any
// commit, reads to GitHub like a push to main.
func TestOnlyACommitItsChannelHoldsIsPublished(t *testing.T) {
	t.Parallel()
	gh := &fakeGitHub{
		main: "m2",
		compares: map[string]string{
			"m1...m2": "ahead", "m2...m2": "identical", "x...m2": "diverged",
			"p1...p2": "ahead", "p2...p2": "identical", "old...p2": "diverged",
		},
	}
	cases := []struct {
		name, channel, commit, head string
		refused                     string
	}{
		{"main's newest commit", "main", "m2", "", ""},
		{"an older commit of main, built late", "main", "m1", "", ""},
		{"a tag called main at another commit", "main", "x", "", "is not in main's history"},
		// main is always read from GitHub, whatever head is said.
		{"a tag called main that names its own commit as main's", "main", "x", "x", "is not in main's history"},
		{"a pull request's newest commit", "pr-7", "p2", "p2", ""},
		{"an older commit of a pull request", "pr-7", "p1", "p2", ""},
		{"a commit the pull request rewrote away", "pr-7", "old", "p2", "is not in the history of pr-7's newest commit"},
		{"a pull request with no newest commit said", "pr-7", "p2", "", "say the newest commit"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			err := held(gh, c.channel, c.commit, c.head)
			switch {
			case c.refused == "" && err != nil:
				t.Errorf("refused: %v", err)
			case c.refused != "" && (err == nil || !strings.Contains(err.Error(), c.refused)):
				t.Errorf("said %v, want it refused because it %s", err, c.refused)
			}
		})
	}
	down := &fakeGitHub{down: true}
	for _, channel := range []string{"main", "pr-7"} {
		if err := held(down, channel, "m2", "m2"); err == nil {
			t.Errorf("with GitHub down, %s's build was taken as %s's", channel, channel)
		}
	}
}

// The list says of a channel's newest commit only what GitHub says of
// its build now: still coming, ended without one, or none to come. What
// cannot be read says nothing, so no doubt says for good that a build is
// on its way, which the Updates page did for five hours on 14 December.
func TestTheListSaysWhatBecameOfTheNewestBuild(t *testing.T) {
	t.Parallel()
	const coming, failed, none = "coming", "failed", "none"
	cases := []struct {
		name  string
		run   [2]string
		zips  int
		ready string
		want  string
	}{
		{"a build that failed", [2]string{"completed", "failure"}, 0, "", failed},
		{"a build cancelled by hand", [2]string{"completed", "cancelled"}, 0, "", failed},
		{"a build that timed out", [2]string{"completed", "timed_out"}, 0, "", failed},
		{"a build whose publishing failed", [2]string{"completed", "success"}, 1, "failure", failed},
		{"a build whose publishing failed, published again", [2]string{"completed", "success"}, 1, "pending", coming},
		{"a build still running", [2]string{"in_progress", ""}, 0, "", coming},
		{"a build waiting for a runner", [2]string{"queued", ""}, 0, "", coming},
		{"a build that ended well, being published", [2]string{"completed", "success"}, 1, "", coming},
		{"a commit that needed no build", [2]string{"completed", "success"}, 0, "", none},
		{"a commit with no build yet", [2]string{}, 0, "", none},
		// A build run again keeps its run, whose newest attempt is what
		// GitHub answers with.
		{"a build run again after its publishing failed", [2]string{"in_progress", ""}, 0, "failure", coming},
		{"a build run again that failed in turn", [2]string{"completed", "failure"}, 0, "failure", failed},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			gh := &fakeGitHub{runs: map[string][2]string{}, zips: map[string]int{"run-c": c.zips}, readies: map[string]string{"c": c.ready}}
			if c.run != [2]string{} {
				gh.runs["c"] = c.run
			}
			got := none
			switch isComing, isFailed, _ := becameOf(gh, "c"); {
			case isComing:
				got = coming
			case isFailed:
				got = failed
			}
			if got != c.want {
				t.Errorf("said %s, want %s", got, c.want)
			}
		})
	}
	if isComing, isFailed, _ := becameOf(&fakeGitHub{down: true}, "c"); isComing || isFailed {
		t.Error("with GitHub down, the list said something of a build it could not read")
	}
}

// What the release tool asks GitHub's REST API, and how it reads the
// answers, against a server that answers the way GitHub does, so the
// fake the other tests use stands for something real.
func TestGitHubIsAskedWhatTheToolNeeds(t *testing.T) {
	t.Parallel()
	var mu sync.Mutex
	var heard []string
	var srv *httptest.Server
	srv = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		body, _ := io.ReadAll(r.Body)
		mu.Lock()
		heard = append(heard, strings.TrimSpace(r.Method+" "+r.URL.RequestURI()+" "+r.Header.Get("Content-Type")+" "+string(body)))
		mu.Unlock()
		if r.Header.Get("Authorization") != "Bearer t" && !strings.HasPrefix(r.URL.Path, "/stored/") {
			http.Error(w, "no token", http.StatusUnauthorized)
			return
		}
		answer := map[string]string{
			"/repos/o/r/git/ref/heads/main": `{"object":{"sha":"m2"}}`,
			"/repos/o/r/commits/abc":        `{"sha":"abcdef"}`,
			"/repos/o/r/compare/m1...m2":    `{"status":"ahead"}`,
			"/repos/o/r/commits/c/status":   `{"statuses":[{"context":"build","state":"success"},{"context":"Ready to update to","state":"failure"}]}`,
			"/repos/o/r/actions/workflows/builds.yml/runs": `{"workflow_runs":[` +
				`{"id":4,"event":"schedule","head_sha":"x","status":"completed","conclusion":"cancelled","head_repository":{"full_name":"o/r"}},` +
				`{"id":9,"event":"push","head_sha":"y","status":"completed","conclusion":"success","head_repository":{"full_name":"fork/r"}},` +
				`{"id":5,"event":"push","head_sha":"c","status":"completed","conclusion":"success","created_at":"2026-11-14T10:00:00Z","head_repository":{"full_name":"o/r"}}]}`,
			"/repos/o/r/pulls": `[{"number":7,"title":"T","created_at":"2026-11-14T10:00:00Z","base":{"ref":"main"},"head":{"ref":"b","sha":"h","repo":{"full_name":"o/r"}}},` +
				`{"number":8,"title":"F","head":{"ref":"b","sha":"f","repo":{"full_name":"fork/r"}}},` +
				`{"number":9,"title":"G","head":{"ref":"g","sha":"g","repo":null}}]`,
			"/repos/o/r/pulls/7":                  `{"mergeable_state":"dirty"}`,
			"/repos/o/r/actions/runs/5/artifacts": `{"artifacts":[{"name":"build","expired":false},{"name":"build","expired":true},{"name":"logs","expired":false}]}`,
			"/repos/o/r/contents/engine/doc.go":   `{"encoding":"base64","content":"Y29uc3QgVmVyc2lv\nbiA9ICIwLjMuMCIK\n"}`,
			"/repos/o/r/releases/tags/dev":        `{"id":1,"upload_url":"` + srv.URL + `/uploads/1/assets{?name,label}","assets":[{"id":3,"name":"channels.json","created_at":"2026-11-14T10:00:00Z","updated_at":"2026-11-14T11:00:00Z"}]}`,
			"/repos/o/r/actions/runs/6/jobs": `{"jobs":[{"name":"unit","conclusion":"failure","html_url":"u"},{"name":"outside","conclusion":"timed_out","html_url":"o"},` +
				`{"name":"image","conclusion":"success","html_url":"i"},{"name":"late","conclusion":null,"html_url":"l"},` +
				`{"name":"stopped","conclusion":"cancelled","html_url":"s","runner_id":1000090812,"steps":[{"name":"Set up job"}]},` +
				// Each with one sign of a runner, so each sign counts.
				`{"name":"begun","conclusion":"cancelled","html_url":"b","runner_id":1000090813,"steps":[]},` +
				`{"name":"stepped","conclusion":"cancelled","html_url":"t","runner_id":0,"steps":[{"name":"Set up job"}]},` +
				// As GitHub left the job app on 16 December 2026, when no
				// arm64 Mac took it.
				`{"name":"app","conclusion":"cancelled","html_url":"a","runner_id":0,"runner_name":"","steps":[]}]}`,
			"/repos/o/r/actions/runs/6":            `{"id":6,"workflow_id":77}`,
			"/repos/o/r/actions/workflows/77/runs": `{"workflow_runs":[{"head_sha":"g1"}]}`,
			"/repos/o/r/issues": `[{"number":20,"title":"Nightly on a Mac failed on main","pull_request":{}},{"number":21,"title":"Nightly on a Mac failed"},` +
				`{"number":22,"title":"Nightly on a Mac failed on main"}]`,
			"/repos/o/r/issues/7/comments": `[{"body":"first"},{"body":"<!-- conflicts h m2 -->"}]`,
			"/stored/3":                    `the list`,
		}[r.URL.Path]
		if r.URL.Path == "/repos/o/r/pulls" && r.URL.Query().Get("state") == "closed" {
			answer = `[{"number":5,"merged_at":"2026-11-29T10:00:00Z"},{"number":4,"merged_at":null}]`
		}
		switch {
		case r.URL.Path == "/repos/o/r/releases/assets/3" && r.Method == http.MethodGet:
			http.Redirect(w, r, srv.URL+"/stored/3", http.StatusFound)
		case r.URL.Path == "/repos/o/r/issues" && r.Method == http.MethodPost:
			w.WriteHeader(http.StatusCreated)
			_, _ = w.Write([]byte(`{"number":23}`))
		case r.Method != http.MethodGet:
			w.WriteHeader(http.StatusCreated)
			_, _ = w.Write([]byte("{}"))
		case answer == "":
			http.NotFound(w, r)
		default:
			_, _ = w.Write([]byte(answer))
		}
	}))
	t.Cleanup(srv.Close)
	gh := &restGitHub{api: srv.URL, repo: "o/r", token: "t", client: srv.Client(), release: devBuilds}

	check := func(what string, got, want any, err error) {
		t.Helper()
		if err != nil || fmt.Sprint(got) != fmt.Sprint(want) {
			t.Errorf("%s read as %v, %v, want %v", what, got, err, want)
		}
	}
	m, err := gh.mainCommit()
	check("main's commit", m, "m2", err)
	c, err := gh.commit("abc")
	check("a shortened commit", c, "abcdef", err)
	s, err := gh.compare("m1", "m2")
	check("the compare", s, "ahead", err)
	s, err = gh.ready("c")
	check("Ready to update to", s, "failure", err)
	r, err := gh.buildRun("c")
	// A run of a schedule, or of a fork, says nothing of a channel.
	check("the newest build of a commit", r.id+" "+r.status+" "+r.conclusion, "5 completed success", err)
	// Only a run of a push or an opening, of this repository, that left
	// a build.
	r, ok, err := gh.finished("b")
	check("a branch's newest finished build", fmt.Sprint(r.id, " ", r.commit, " ", r.created.Format(time.RFC3339), " ", ok), "5 c 2026-11-14T10:00:00Z true", err)
	ps, err := gh.pulls()
	check("the open pull requests of this repository", ps, []pull{{number: 7, title: "T", head: "h", branch: "b", base: "main", created: time.Date(2026, 11, 14, 10, 0, 0, 0, time.UTC)}}, err)
	es, err := gh.endedPulls()
	check("the pull requests that ended, and which were merged", es, []endedPull{{number: 5, merged: true}, {number: 4, merged: false}}, err)
	d, err := gh.conflicts(7)
	check("a conflict", d, true, err)
	said, err := gh.comments(7)
	check("what a pull request was told", strings.Contains(said, "first") && strings.Contains(said, conflictMark("h", "m2")), true, err)
	n, err := gh.builds("5")
	check("the builds a run left", n, 1, err)
	doc, err := gh.fileAt("engine/doc.go", "c")
	check("a file at a commit", string(doc), "const Version = \"0.3.0\"\n", err)
	as, err := gh.assets()
	check("the release's files", len(as), 1, err)
	b, err := gh.download(as[0])
	check("a file of the release, where it is stored", string(b), "the list", err)
	js, err := gh.failedJobs(6)
	check("the jobs of a run that failed, ran out of time or found no runner", js, []job{{name: "unit", url: "u"}, {name: "outside", url: "o"}, {name: "app", url: "a", unrun: true}}, err)
	g, err := gh.lastGreen(6)
	check("the commit the run's workflow last passed on", g, "g1", err)
	mu.Lock()
	asked := heard[len(heard)-1]
	mu.Unlock()
	if want := "GET /repos/o/r/actions/workflows/77/runs?branch=main&status=success&per_page=1"; asked != want {
		t.Errorf("the last run that passed was asked for as %q, want %q", asked, want)
	}
	// A pull request of the same title is no issue, and nor is one whose
	// title only starts the same.
	i, err := gh.openIssue("Nightly on a Mac failed on main")
	check("the open issue of that title a workflow opened", i, 22, err)
	mu.Lock()
	asked = heard[len(heard)-1]
	mu.Unlock()
	if want := "GET /repos/o/r/issues?creator=github-actions%5Bbot%5D&page=1&per_page=100&state=open"; asked != want {
		t.Errorf("the open issues were asked for as %q, want %q, only those a workflow opened", asked, want)
	}
	if _, err := gh.compare("x", "y"); !errors.Is(err, errNotFound) {
		t.Errorf("a compare GitHub had no answer to said %v", err)
	}

	heard = nil
	for _, err := range []error{
		gh.setReady("c", "success", "On the Updates page as pr-7", ""),
		gh.setWithMain("h", "pending", "Trying it merged with main at m2", ""),
		gh.dispatch("ci.yml", "b", map[string]string{"head": "h", "main": "m2"}),
		gh.upload("channels.json", []byte("new")),
		gh.rename(as[0], "channels-a.json"),
		gh.comment(22, "Failed again"),
		gh.editIssue(22, "Now"),
		gh.closeIssue(22, "Done"),
		gh.rerunFailed(6),
	} {
		if err != nil {
			t.Error(err)
		}
	}
	want := []string{
		`POST /repos/o/r/statuses/c application/json {"context":"Ready to update to","description":"On the Updates page as pr-7","state":"success"}`,
		`POST /repos/o/r/statuses/h application/json {"context":"Builds with main","description":"Trying it merged with main at m2","state":"pending"}`,
		`POST /repos/o/r/actions/workflows/ci.yml/dispatches application/json {"inputs":{"head":"h","main":"m2"},"ref":"b"}`,
		`GET /repos/o/r/releases/tags/dev`,
		// The file of the same name goes first, as gh release upload
		// --clobber did.
		`DELETE /repos/o/r/releases/assets/3`,
		`POST /uploads/1/assets?name=channels.json application/json new`,
		`PATCH /repos/o/r/releases/assets/3 application/json {"name":"channels-a.json"}`,
		`POST /repos/o/r/issues/22/comments application/json {"body":"Failed again"}`,
		`PATCH /repos/o/r/issues/22 application/json {"body":"Now"}`,
		`POST /repos/o/r/issues/22/comments application/json {"body":"Done"}`,
		`PATCH /repos/o/r/issues/22 application/json {"state":"closed","state_reason":"completed"}`,
		`POST /repos/o/r/actions/runs/6/rerun-failed-jobs`,
		`POST /repos/o/r/issues application/json {"body":"B","labels":["tests"],"title":"T"}`,
	}
	if n, err := gh.newIssue("T", "B", []string{"tests"}); err != nil || n != 23 {
		t.Errorf("a new issue read as #%d, %v, want #23", n, err)
	}
	if !slices.Equal(heard, want) {
		t.Errorf("GitHub heard\n  %s\nwant\n  %s", strings.Join(heard, "\n  "), strings.Join(want, "\n  "))
	}
}

// Builds are published side by side, so two publishes can upload the same
// piece or patch at the same moment. GitHub refuses the second upload of
// a name. The file there is the same file, named by what it holds, so
// the refusal is no failure, and a piece another publish just uploaded is
// never taken away to be uploaded again.
func TestAPieceUploadedBesideIsNoFailure(t *testing.T) {
	t.Parallel()
	var mu sync.Mutex
	var heard []string
	listed := ""
	var srv *httptest.Server
	srv = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		mu.Lock()
		defer mu.Unlock()
		heard = append(heard, r.Method+" "+r.URL.RequestURI())
		switch {
		case r.URL.Path == "/repos/o/r/releases/tags/dev":
			_, _ = w.Write([]byte(`{"id":1,"upload_url":"` + srv.URL + `/uploads/1/assets{?name,label}","assets":[` + listed + `]}`))
		case r.Method == http.MethodPost && r.URL.Query().Get("name") == "piece-raced.zst":
			// The publish beside it got there first.
			listed = `{"id":4,"name":"piece-raced.zst"}`
			http.Error(w, `{"errors":[{"code":"already_exists"}]}`, http.StatusUnprocessableEntity)
		case r.Method == http.MethodPost && r.URL.Query().Get("name") == "piece-refused.zst":
			http.Error(w, `{"message":"no"}`, http.StatusUnprocessableEntity)
		default:
			w.WriteHeader(http.StatusCreated)
		}
	}))
	t.Cleanup(srv.Close)
	gh := &restGitHub{api: srv.URL, repo: "o/r", token: "t", client: srv.Client(), release: devBuilds}

	if err := gh.uploadNew("piece-raced.zst", []byte("p")); err != nil {
		t.Errorf("a piece another publish uploaded a moment before failed the upload: %v", err)
	}
	if err := gh.uploadNew("piece-raced.zst", []byte("p")); err != nil {
		t.Errorf("a piece the release holds failed the upload: %v", err)
	}
	if err := gh.uploadNew("piece-refused.zst", []byte("p")); err == nil {
		t.Error("a piece GitHub refused, and that is not there, said nothing failed")
	}
	want := []string{
		"GET /repos/o/r/releases/tags/dev", "POST /uploads/1/assets?name=piece-raced.zst", "GET /repos/o/r/releases/tags/dev",
		// Held already: neither taken away nor uploaded again.
		"GET /repos/o/r/releases/tags/dev",
		"GET /repos/o/r/releases/tags/dev", "POST /uploads/1/assets?name=piece-refused.zst", "GET /repos/o/r/releases/tags/dev",
	}
	mu.Lock()
	defer mu.Unlock()
	if !slices.Equal(heard, want) {
		t.Errorf("GitHub heard\n  %s\nwant\n  %s", strings.Join(heard, "\n  "), strings.Join(want, "\n  "))
	}
}
