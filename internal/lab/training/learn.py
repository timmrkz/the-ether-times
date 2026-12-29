"""Teaches the language model the user's own stories, a stretch at a time.

The model itself stays as it is. Beside each of its attentions lies a small layer
that learns, and what it learned is written into a file the app's own server
takes, so the app can write with it.
"""

import argparse
import json
import os
import struct
import time

import gemma
import mlx.core as mx
import mlx.nn as nn
import mlx.optimizers as optim
import numpy as np
from mlx.utils import tree_flatten, tree_unflatten
from mlx_lm.models import gemma4_text
from words import Words

RANK = 8
# How far a step goes, once the first few were shorter.
RATE, SOFT = 2e-4, 10
# The longest lesson that is learned, in tokens. The user's Mac learned one of
# 4,096 in 22.0 of its 26.8 GB on 29 December 2026.
MOST = 4096
GB = 1e9
PARTS = {"q_proj": "attn_q", "k_proj": "attn_k", "v_proj": "attn_v", "o_proj": "attn_output"}


class Taught(nn.Module):
    """A frozen part of the model with a small layer beside it that learns:
    what goes in, through a and b, on top of what the part makes of it."""

    def __init__(self, part, wide, tall):
        super().__init__()
        self.part = part
        self.a = mx.random.uniform(-1, 1, (wide, RANK)) / wide**0.5
        self.b = mx.zeros((RANK, tall))

    def __call__(self, x):
        return self.part(x) + ((x.astype(mx.float32) @ self.a) @ self.b).astype(x.dtype)


def learner(f, c):
    """The model with a layer to train on each of its attentions."""
    mx.random.seed(0)
    model = gemma4_text.Gemma4TextModel.__new__(gemma4_text.Gemma4TextModel)
    nn.Module.__init__(model)
    model.config, model.window_size, model.embed_scale = c, c.sliding_window, c.hidden_size**0.5
    model.hidden_size_per_layer_input = 0
    model.previous_kvs = list(range(c.num_hidden_layers))
    model.layers = []
    for i in range(c.num_hidden_layers):
        layer = gemma4_text.DecoderLayer(c, i)
        gemma.fill(layer, f, i)
        mx.eval(layer.parameters())
        teach(layer)
        mx.eval(layer.parameters())
        model.layers.append(layer)
    model.norm = nn.RMSNorm(c.hidden_size, eps=c.rms_norm_eps)
    model.norm.weight = f.plain("output_norm.weight")
    model.norm.freeze()
    model.embed_tokens = gemma.words(f)
    sparing(gemma4_text.DecoderLayer)
    return model


def teach(layer):
    a = layer.self_attn
    for name in PARTS:
        if name in a:
            tall, packed = a[name].weight.shape
            a[name] = Taught(a[name], packed * 32 // a[name].bits, tall)


def sparing(kind):
    """Has each layer worked out again on the way back, rather than kept."""
    call = kind.__call__

    def again(layer, *args, **kwargs):
        def inner(params, *args, **kwargs):
            layer.update(params)
            return call(layer, *args, **kwargs)

        return mx.checkpoint(inner)(layer.trainable_parameters(), *args, **kwargs)

    kind.__call__ = again


def missed(model, words, counts, softcap):
    """How far the model is off on the words of the answer that count, the last
    ones of the lesson. Only the answer is looked up in the table of the words,
    which would take more than anything else for a whole lesson."""
    n = counts.shape[1]
    h = model(words[:, :-1])[:, -n:]
    logits = model.embed_tokens.as_linear(h).astype(mx.float32)
    logits = mx.tanh(logits / softcap) * softcap
    off = nn.losses.cross_entropy(logits, words[:, -n:])
    return (off * counts).sum() / counts.sum()


def cut(words, lesson, answer=None):
    """A lesson as tokens, and which of its answer's count: those that start in a
    part to learn from."""
    said = answer or lesson["answer"]
    said = [{**p, "text": p["text"].replace("\u2581", " ")} for p in said]
    tokens = words.text("".join(p["text"] for p in said))
    learn = b"".join((b"\1" if p["learn"] else b"\0") * len(p["text"].encode()) for p in said)
    counts, at = [], 0
    for t in tokens:
        counts.append(learn[at])
        at += len(words.raw(t))
    ask = words.ask(lesson["system"], lesson["user"])
    if at != len(learn):
        raise ValueError("the tokens of an answer are not its words")
    return mx.array([ask + tokens]), mx.array([counts], dtype=mx.float32)


def mixed(lessons):
    """The lessons with the answer of another each, in the ask's own shape. What a
    model learns from them is how the user sounds, never what of a source they
    tell."""
    n = len(lessons)
    return [[x["answer"][0], *lessons[(i + n // 2) % n]["answer"][1:]] for i, x in enumerate(lessons)]


class Course:
    """The training as it stands, kept in a folder between two stretches."""

    def __init__(self, model, folder, name):
        self.model, self.at = model, os.path.join(folder, name)
        self.opt = optim.Adam(learning_rate=RATE)
        self.steps, self.told, self.best = 0, [], None
        if os.path.exists(self.at + ".json"):
            with open(self.at + ".json") as f:
                had = json.load(f)
            self.steps, self.told, self.best = had["steps"], had["told"], had["best"]
            kept = mx.load(f"{self.at}-{self.steps}.safetensors")
            part = lambda head: [(k[len(head) :], v) for k, v in kept.items() if k.startswith(head)]  # noqa: E731
            model.update(tree_unflatten(part("layer.")))
            if state := part("state."):
                self.opt.state = tree_unflatten(state)

    def keep(self):
        """Writes what was learned, and only then says so, so one stopped halfway
        goes on from the stretch before."""
        layer = {"layer." + k: v for k, v in tree_flatten(self.model.trainable_parameters())}
        state = {"state." + k: v for k, v in tree_flatten(self.opt.state)}
        mx.save_safetensors(f"{self.at}-{self.steps}.safetensors", {**layer, **state})
        with open(self.at + ".new", "w") as f:
            json.dump({"steps": self.steps, "told": self.told, "best": self.best}, f)
        os.replace(self.at + ".new", self.at + ".json")
        for had in os.listdir(os.path.dirname(self.at)):
            name = os.path.basename(self.at)
            if had.startswith(name + "-") and had != f"{name}-{self.steps}.safetensors":
                os.remove(os.path.join(os.path.dirname(self.at), had))

    def step(self, words, counts, softcap):
        self.opt.learning_rate = RATE * min(1, (self.steps + 1) / SOFT)
        loss, grads = nn.value_and_grad(self.model, lambda m: missed(m, words, counts, softcap))(self.model)
        grads, _ = optim.clip_grad_norm(grads, 1.0)
        self.opt.update(self.model, grads)
        mx.eval(self.model.trainable_parameters(), self.opt.state, loss)
        self.steps += 1
        return loss.item()


def adapter(model, path):
    """What was learned as a GGUF file of its own, the way llama-server takes a
    layer over a model with --lora."""
    text = lambda s: struct.pack("<Q", len(s)) + s.encode()  # noqa: E731
    facts = [
        text("general.type") + struct.pack("<I", 8) + text("adapter"),
        text("general.architecture") + struct.pack("<I", 8) + text("gemma4"),
        text("adapter.type") + struct.pack("<I", 8) + text("lora"),
        text("adapter.lora.alpha") + struct.pack("<If", 6, RANK),
    ]
    heads, bodies, at = [], [], 0
    for i, layer in enumerate(model.layers):
        for ours, theirs in PARTS.items():
            if ours not in layer.self_attn:
                continue
            for end, v in (("lora_a", layer.self_attn[ours].a), ("lora_b", layer.self_attn[ours].b)):
                v = np.array(v.astype(mx.float32)).T
                heads.append(text(f"blk.{i}.{theirs}.weight.{end}") + struct.pack("<IQQIQ", 2, v.shape[1], v.shape[0], gemma.F32, at))
                body = v.tobytes()
                bodies.append(body + bytes(-len(body) % 32))
                at += len(bodies[-1])
    head = b"GGUF" + struct.pack("<IQQ", 3, len(heads), len(facts)) + b"".join(facts) + b"".join(heads)
    with open(path + ".new", "wb") as f:
        f.write(head + bytes(-len(head) % 32) + b"".join(bodies))
    os.replace(path + ".new", path)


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
    fits = lambda all: [x for x in all if x[0].shape[1] <= MOST]  # noqa: E731
    course = fits([cut(words, x, y) for x, y in zip(learn, answers)])
    check, unseen = (fits([cut(words, x) for x in lessons[k]]) for k in ("check", "unseen"))
    room = mx.device_info().get("max_recommended_working_set_size", 0) / GB
    if mx.metal.is_available():
        # Past this macOS would push other programs out to the disk. An ask
        # for more then ends this program, not the Mac's peace.
        mx.set_memory_limit(int(room * GB))
    model = learner(f, c)
    on = Course(model, a.folder, "mixed" if a.mixed else "learned")

    def measure(all):
        got = []
        for tokens, counts in all:
            got.append(missed(model, tokens, counts, c.final_logit_softcapping).item())
            mx.clear_cache()
        return sum(got) / len(got)

    def look(seconds):
        now = {"steps": on.steps, "check": measure(check), "seconds": seconds}
        if on.steps % a.unseen == 0:
            now["unseen"] = measure(unseen)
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
