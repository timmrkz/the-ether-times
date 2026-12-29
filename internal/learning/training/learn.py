"""Teaches the language model the user's own stories, a stretch at a time, for a
test of the Laboratory, which it goes with. What the app itself runs after a brief
is evening.py."""

import argparse
import json
import os
import time

import gemma
import mlx.core as mx
import numpy as np
from layer import GB, Course, adapter, allowed, cut, fits, learner, measure
from words import Words


def mixed(lessons):
    """The lessons with the answer of another each, in the ask's own shape. What a
    model learns from them is how the user sounds, never what of a source they
    tell."""
    n = len(lessons)
    return [[x["answer"][0], *lessons[(i + n // 2) % n]["answer"][1:]] for i, x in enumerate(lessons)]


def main():
    p = argparse.ArgumentParser()
    p.add_argument("model")
    p.add_argument("folder")
    p.add_argument("--mixed", action="store_true")
    p.add_argument("--until", type=int, required=True)
    # How many lessons lie between two looks at the stories never learned from.
    p.add_argument("--unseen", type=int, required=True)
    a = p.parse_args()
    began = time.perf_counter()
    f = gemma.File(a.model)
    c = gemma.config(f)
    words = Words(f)
    with open(os.path.join(a.folder, "lessons.json")) as file:
        lessons = json.load(file)
    learn = lessons["learn"]
    answers = mixed(learn) if a.mixed else [None] * len(learn)
    course = fits([cut(words, x, y) for x, y in zip(learn, answers)])
    check, unseen = (fits([cut(words, x) for x in lessons[k]]) for k in ("check", "unseen"))
    room = allowed()
    model = learner(f, c)
    on = Course(model, a.folder, "mixed" if a.mixed else "learned")

    def mean(all):
        off = measure(model, all, c.final_logit_softcapping)
        return sum(off) / len(off)

    def look(seconds):
        now = {"steps": on.steps, "check": mean(check), "seconds": seconds}
        if on.steps % a.unseen == 0:
            now["unseen"] = mean(unseen)
        on.told.append(now)
        if on.best is None or now["check"] < on.best["check"]:
            on.best = now
            if on.steps:
                adapter(model, on.at + ".gguf")
        on.keep()

    if not on.told:
        look(0)
    mx.reset_peak_memory()
    started, first = time.perf_counter(), on.steps
    off = []
    while on.steps < a.until:
        turn, at = divmod(on.steps, len(course))
        # Each time round they come in another order.
        order = np.random.default_rng(turn).permutation(len(course))
        off.append(on.step(*course[order[at]], c.final_logit_softcapping))
        mx.clear_cache()
    if on.steps > first:
        look((time.perf_counter() - started) / (on.steps - first))
    print(json.dumps({
        "lessons": len(course), "check": len(check), "unseen": len(unseen), "told": on.told, "best": on.best,
        "gb": mx.get_peak_memory() / GB, "room": room, "off": sum(off) / len(off) if off else None,
        "longest": max(x[0].shape[1] for x in course), "took": time.perf_counter() - began,
    }))


if __name__ == "__main__":
    main()
