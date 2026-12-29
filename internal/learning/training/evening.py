"""Teaches the language model the stories the user sent, in the quiet moments of the
app, and says how close it comes to the last brief by it.

It goes on from where the time before ended. asked.json says what it learns from
and what it is measured on, a brief it never learned from, see internal/learning.
It is ended in the middle of a lesson whenever the app needs the memory, so what it
learned is safe after every few lessons, and each story is measured only once.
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
SAFE, LOOK = 4, 24
# How often it looks whether the app is still there, in seconds.
WATCH = 1
FAR = 1e6


def watch(app):
    """Ends this program with the app, one that crashed too. Every file is written
    whole."""
    while os.getppid() == app:
        time.sleep(WATCH)
    os._exit(0)


def main(path, folder):
    at = lambda name: os.path.join(folder, name)  # noqa: E731
    threading.Thread(target=watch, args=(os.getppid(),), daemon=True).start()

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
    looks, best = [], None
    # How far off the model was on each story measured so far, by its layer.
    measured = {}
    if os.path.exists(at("measured.json")):
        with open(at("measured.json")) as file:
            measured = json.load(file)
    mx.reset_peak_memory()

    def off(layer):
        """How far off the model is with the layer it has on now, which is called
        layer, on each story."""
        had = measured.setdefault(layer, [])
        for x in check[len(had) :]:
            miss = measure(model, [x], c.final_logit_softcapping)[0]
            # Words it has no number for any more are as far off as can be.
            had.append(miss if math.isfinite(miss) else FAR)
            write("measured.json", measured)
        return had

    def look(whole, seconds):
        """Measures what was learned so far, and writes down the layer that did
        best, for the app to choose from."""
        nonlocal best
        now = off(f"now-{on.steps}.gguf")
        learned = tree_flatten(model.trainable_parameters())
        others = {}
        # These two stay the same as long as the brief does.
        for which, layer in (("none", None), ("used", asked["used"])):
            if which == "none" or layer:
                if len(measured.get(layer or "none", [])) < len(check):
                    wear(model, layer and at(layer))
                others[which] = off(layer or "none")
        model.update(tree_unflatten(learned))
        looks.append({"steps": on.steps, "off": now})
        had = best
        if had is None or sum(now) < sum(had["off"]):
            best = {"file": f"now-{on.steps}.gguf", "off": now}
            adapter(model, at(best["file"]))
        write("result.json", {
            "best": best, "looks": looks, "off": others, "whole": whole, "lessons": len(done),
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
