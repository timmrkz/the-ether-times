"""Teaches the language model the stories the user sent, once the app was quit, and
says how close it comes to the last brief by it.

It goes on from where the time before ended. asked.json says what it learns from
and what it is measured on, a brief it never learned from, see internal/learning.
What it learned is safe after every few lessons, since it ends the moment the app
is opened again, which takes away the file going, or the Mac slept.
"""

import json
import math
import os
import sys
import threading
import time

import gemma
import mlx.core as mx
from layer import GB, MOST, Course, adapter, allowed, cut, learner, measure, wear
from mlx.utils import tree_flatten, tree_unflatten
from words import Words

# After how many lessons what was learned is safe, and after how many it is
# measured.
SAFE, LOOK = 8, 24
# How often it looks whether it is to end, in seconds. A look that comes much
# later than that means the Mac slept, and whoever woke it wants the memory.
WATCH, SLEPT = 0.5, 60
FAR = 1e6


def watch(going):
    last = time.time()
    while True:
        time.sleep(WATCH)
        now = time.time()
        if now - last > SLEPT or not os.path.exists(going):
            # At once, in the middle of a lesson. Every file is written whole.
            os._exit(0)
        last = now


def main(path, folder):
    at = lambda name: os.path.join(folder, name)  # noqa: E731
    threading.Thread(target=watch, args=(at("going"),), daemon=True).start()

    def write(name, what):
        with open(at(name + ".new"), "w") as file:
            json.dump(what, file)
        os.replace(at(name + ".new"), at(name))

    with open(at("asked.json")) as file:
        asked = json.load(file)
    f = gemma.File(path)
    c = gemma.config(f)
    words = Words(f)
    done, course = [], []
    for x in asked["learn"]:
        lesson = cut(words, x)
        if lesson[0].shape[1] > MOST:
            # It never fits, so it is not asked for again.
            done.append(x["story"])
        else:
            course.append((x["story"], lesson))
    check = [x for x in (cut(words, y) for y in asked["check"]) if x[0].shape[1] <= MOST]
    room = allowed()
    model = learner(f, c)
    on = Course(model, folder, "state")
    off, looks, best = dict(asked["off"] or {}), [], None
    mx.reset_peak_memory()

    def look(whole, seconds):
        """Measures what was learned so far, and writes down the layer that did
        best, for the app to choose from once it is opened."""
        nonlocal best
        # Words it has no number for any more are as far off as can be.
        now = [x if math.isfinite(x) else FAR for x in measure(model, check, c.final_logit_softcapping)]
        learned = tree_flatten(model.trainable_parameters())
        # These two stay the same as long as the brief does.
        for which, layer in (("none", None), ("used", asked["used"])):
            if which in off or (which == "used" and not layer):
                continue
            wear(model, layer and at(layer))
            off[which] = measure(model, check, c.final_logit_softcapping)
        model.update(tree_unflatten(learned))
        looks.append({"steps": on.steps, "off": now})
        had = best
        if had is None or sum(now) < sum(had["off"]):
            best = {"file": f"now-{on.steps}.gguf", "off": now}
            adapter(model, at(best["file"]))
        write("result.json", {
            "best": best, "looks": looks, "off": off, "whole": whole, "lessons": len(done),
            "seconds": seconds, "gb": mx.get_peak_memory() / GB, "room": room,
        })
        if had and had is not best:
            os.remove(at(had["file"]))

    taken = 0
    write("done.json", done)
    for n, (story, lesson) in enumerate(course, 1):
        began = time.perf_counter()
        on.step(*lesson, c.final_logit_softcapping)
        mx.clear_cache()
        taken += time.perf_counter() - began
        done.append(story)
        if n % SAFE == 0 or n == len(course):
            on.keep()
            write("done.json", done)
        if n % LOOK == 0 and n < len(course):
            look(False, taken / n)
    look(True, taken / max(len(course), 1))


if __name__ == "__main__":
    main(*sys.argv[1:])
