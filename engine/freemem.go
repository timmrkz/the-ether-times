package engine

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"

	"ethertimes/engine/tool"
)

// ---------------------------------------------------------------------------
// Whether a model fits in the memory that is free now
//
// A model is offered by the memory the machine has, see FitsIn. What is
// free when a search starts is another matter: a llama-server a run left
// behind, or any program holding memory, can leave too little. macOS then
// kills the new llama-server while it loads, and all a search could say
// was that it stopped. On 3 October a comparison failed on every side that
// way, with a server from an earlier run holding 16 GB of a 32 GB Mac.
//
// So before llama-server starts, what the model needs at the context it is
// started with is held against the memory the system can give it now. One
// that does not fit is not started, and the search says why in a line
// that fits its row: the first sentence is short, the rest is for hover.
// ---------------------------------------------------------------------------

// freeMemory is how much memory the system can give a program now, in
// bytes, or zero when it will not say, see Machine.free.
func (m *Machine) freeMemory() int64 {
	if m.free != nil {
		return m.free()
	}
	return FreeMemory()
}

// FreeMemory is how much memory the system can give a program now, in
// bytes, or zero when it cannot tell. Memory the system only uses to cache
// files counts as free, because it gives that back as soon as it is asked,
// and on macOS so does what other programs hold, see vmStatFree.
func FreeMemory() int64 { return systemFreeMemory() }

// modelNeedsWith is the memory a model takes started with a context of
// ctx tokens for each of slots slots, see Machine.slots: what the engine
// knows of it, or for a model it does not know its file, which it takes
// at least, with one.
func modelNeedsWith(model string, ctx, slots int) int64 {
	if m, ok := LanguageModelByName(filepath.Base(model)); ok {
		return m.needsWith(ctx, slots)
	}
	if info, err := os.Stat(model); err == nil {
		return info.Size() + workingAllowance
	}
	return 0
}

// roomForModel says why a model cannot be started with a context of ctx
// tokens in the memory that is free now, or nothing when it can, or when
// the system does not say what is free.
func (m *Machine) roomForModel(model string, ctx int) error { return m.roomWith(model, ctx, 1) }

// roomWith is roomForModel for a model that answers slots asks at once.
func (m *Machine) roomWith(model string, ctx, slots int) error {
	// A model whose needs are not known is not checked, so the system is
	// not asked what is free.
	need := modelNeedsWith(model, ctx, slots)
	if need <= 0 {
		return nil
	}
	free := m.freeMemory()
	if free <= 0 || need <= free {
		return nil
	}
	return tooLittleMemory(need, free, m.otherServers())
}

// promptCacheMost is the most memory the copies of earlier prompts of
// one slot may take, in MiB, see --cache-ram in startServer. A copy of Gemma 4 26B
// A4B is about 944 MB and 20 KB a token, its checkpoints with it, and
// the server holds the copy it leaves and the one it takes back at once.
// So 3 GiB holds any two prompts of up to 16,384 tokens: a drafting and
// the fact check between its asks, a page of research and its sorting.
const promptCacheMost = 3072

// promptCacheLeast is the least room for copies worth keeping, in MiB:
// two copies of Gemma 4 26B A4B. With room for one, the copy of the
// prompt the slot leaves takes the place of the one the next ask wants,
// so nothing is ever taken back and the memory is spent for nothing.
const promptCacheLeast = 2048

// promptCacheWith is how much memory llama-server may keep copies of
// earlier prompts in, in MiB: what the machine has beyond what the model
// answering slots asks at once needs and memoryHeadroom, at most promptCacheMost. A Mac with less than
// promptCacheLeast to spare, or on which the model fits only tightly,
// keeps none, and so does one that does not say
// how much memory it has, or a model whose needs are not known. It is
// worked out from the machine and the model, not from what is free now:
// on macOS that counts what other programs hold, and the copies are made
// long after the model loads, when the Mac may be fuller. They are not
// part of what a model is judged to need, see FitsIn, so the headroom
// kept for the system and other programs is held here instead.
func (m *Machine) promptCacheWith(model string, ctx, slots int) int {
	known, ok := LanguageModelByName(filepath.Base(model))
	total := m.machineMemory()
	if !ok || total <= 0 {
		return 0
	}
	spare := (total - known.needsWith(ctx, slots) - memoryHeadroom) >> 20
	if spare < promptCacheLeast {
		return 0
	}
	// Each slot's prompts: two runs of research side by side each go
	// back and forth between a page and its sorting.
	return int(min(spare, promptCacheMost*int64(slots)))
}

// askSlots is the most asks the language model answers at once. Tim
// chose two on 19 December 2026, after timing them on his M2 Max with
// Gemma 4 26B A4B: two asks of research, each reading 3,000 tokens and
// writing 700, took 24.2 s one after the other, in six runs, and 19.4 s
// side by side, in four: over each pair, reading included, 58 tokens
// written a second against 72. Writing alone, each of two slots wrote
// 52 tokens a second, 105 together. Reading the prompt gained nothing.
// So a line of stories waiting for research ends about a fifth
// sooner, while the first of two ends later than it would alone. More
// than two was not timed.
const askSlots = 2

// slots is how many asks the language model answers at once on this
// machine, started with a context of ctx tokens for each: askSlots when
// the machine has the memory for each slot's cache and checkpoints and
// still keeps the least room for copies of each slot's earlier prompts,
// see promptCacheLeast, since a prompt read again costs more than a second
// slot gains, and one otherwise. A machine that does not say how much
// memory it has, or a model the engine does not know, answers one at a
// time, as both did before.
func (m *Machine) slots(model string, ctx int) int {
	known, ok := LanguageModelByName(filepath.Base(model))
	total := m.machineMemory()
	if !ok || total <= 0 {
		return 1
	}
	for n := askSlots; n > 1; n-- {
		if (total-known.needsWith(ctx, n)-memoryHeadroom)>>20 >= promptCacheLeast*int64(n) {
			return n
		}
	}
	return 1
}

// Slots is how many asks the language model in the file model answers
// at once, so the app lets as many runs of research go at once: as many
// as its server was last started with, which is one where the memory
// free then had no room for more, or else as many as it will be started
// with for the asks of every day, see warmContext and Machine.slots.
func (m *Machine) Slots(model string) int {
	if n, ok := m.slotsOf.Load(model); ok {
		return n.(int)
	}
	return m.slots(model, warmContext)
}

// machineMemory is how much memory this machine has, in bytes, or zero
// when it will not say, see Machine.total.
func (m *Machine) machineMemory() int64 {
	if m.total != nil {
		return m.total()
	}
	return MachineMemory()
}

// smallerModel is the way on, in the app, from a language model that
// does not fit in memory, said where Settings picks one.
const smallerModel = " Quit other programs, or choose a smaller language model in Settings, under Language model."

// ErrNoRoom is a model that does not fit in the memory free now. A search
// that ends on it says so as it is, without "planning failed" in front,
// so its first sentence fits the row of the search.
var ErrNoRoom = errors.New("not enough memory")

// tooLittleMemory says that a model needing need bytes does not fit in
// free, and what to do about it: stop the llama-servers that are running,
// by their process numbers, or quit other programs. The first sentence is
// the one the row of a search shows, so it is two words, and the rest is
// read on hover.
func tooLittleMemory(need, free int64, servers []string) error {
	said := fmt.Sprintf(". The model needs about %s and %s are free.", inGB(need), inGB(free))
	way := twoWays(true, said+smallerModel,
		said+" Quit other programs, or choose a smaller model.")
	if len(servers) > 0 {
		held := said + " Another llama-server holds memory, process " + strings.Join(servers, ", ") +
			". Quit the program that started it"
		way = twoWays(true, held+".", held+", or stop it with kill "+strings.Join(servers, " ")+".")
	}
	return fmt.Errorf("%w%w", ErrNoRoom, way)
}

// inGB is a size in gigabytes the way the app says a model's size, in
// thousands, to a tenth.
func inGB(n int64) string {
	return strconv.FormatFloat(float64(n)/1e9, 'f', 1, 64) + " GB"
}

// otherServers is the process numbers of the llama-servers running now,
// see Machine.servers. Before a model is started none of this program's
// own is, so any there is holds memory somebody else started it for.
func (m *Machine) otherServers() []string {
	if m.servers != nil {
		return m.servers()
	}
	return runningServers()
}

// runningServers is the process numbers of the llama-servers the system
// runs now.
func runningServers() []string {
	if runtime.GOOS == "windows" {
		return nil
	}
	res := tool.Runner{}.Run(context.Background(), "", "ps", "-axo", "pid=,comm=")
	if res.Code != 0 {
		return nil
	}
	return llamaServers(res.Stdout)
}

// llamaServers picks the process numbers of llama-server out of what ps
// lists, one process a line, its number and then its program.
func llamaServers(listing string) []string {
	var pids []string
	for _, line := range strings.Split(listing, "\n") {
		fields := strings.Fields(line)
		if len(fields) >= 2 && filepath.Base(fields[len(fields)-1]) == "llama-server" {
			pids = append(pids, fields[0])
		}
	}
	return pids
}
