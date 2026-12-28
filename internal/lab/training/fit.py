"""Says whether one lesson of a length fits in this machine, and how long it takes.

A lesson here is made of words by lot, so nothing of the user's is read. Its
memory and its time are those of a real one.
"""

import argparse
import json
import time

import gemma
import mlx.core as mx
import mlx.nn as nn
import mlx.optimizers as optim
import numpy as np
from mlx.utils import tree_flatten
from mlx_lm.models import gemma4_text

RANK = 8
# About a draft, its headline and its blurb.
ANSWER = 256
# The lessons that say how the memory grows, all shorter than others have
# trained this model with on a Mac.
SMALL = (512, 1024, 2048)
GB = 1e9


class Taught(nn.Module):
    """A frozen part of the model with a small layer beside it that learns:
    what goes in, through a and b, on top of what the part makes of it."""

    def __init__(self, part, wide, tall):
        super().__init__()
        self.part = part
        self.a = mx.random.normal((wide, RANK)) / RANK
        self.b = mx.zeros((RANK, tall))

    def __call__(self, x):
        return self.part(x) + ((x.astype(mx.float32) @ self.a) @ self.b).astype(x.dtype)


def learner(f, c):
    """The model with a layer to train on each of its attentions."""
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
        a = layer.self_attn
        for name in ("q_proj", "k_proj", "v_proj", "o_proj"):
            if name in a:
                tall, packed = a[name].weight.shape
                a[name] = Taught(a[name], packed * 32 // a[name].bits, tall)
        mx.eval(layer.parameters())
        model.layers.append(layer)
    model.norm = nn.RMSNorm(c.hidden_size, eps=c.rms_norm_eps)
    model.norm.weight = f.plain("output_norm.weight")
    model.norm.freeze()
    model.embed_tokens = gemma.words(f)
    sparing(gemma4_text.DecoderLayer)
    return model


def sparing(kind):
    """Has each layer worked out again on the way back, rather than kept."""
    call = kind.__call__

    def again(layer, *args, **kwargs):
        def inner(params, *args, **kwargs):
            layer.update(params)
            return call(layer, *args, **kwargs)

        return mx.checkpoint(inner)(layer.trainable_parameters(), *args, **kwargs)

    kind.__call__ = again


def missed(model, words, answer, softcap):
    """How far the model is off on the answer, the last words of the lesson.
    Only they are looked up in the table of the words, which would take more
    than anything else for a whole lesson."""
    h = model(words[:, :-1])[:, -answer:]
    logits = model.embed_tokens.as_linear(h).astype(mx.float32)
    logits = mx.tanh(logits / softcap) * softcap
    return nn.losses.cross_entropy(logits, words[:, -answer:]).mean()


def lesson(model, c, length, times):
    """Trains times on one lesson of length words: memory, seconds and how far
    off the model was each time."""
    mx.random.seed(length)
    words = mx.random.randint(1000, c.vocab_size - 1000, (1, length + 1))
    answer = min(ANSWER, length // 2)
    step = nn.value_and_grad(model, lambda m: missed(m, words, answer, c.final_logit_softcapping))
    opt = optim.Adam(learning_rate=1e-3)
    mx.clear_cache()
    mx.reset_peak_memory()
    off, took = [], []
    for _ in range(times):
        began = time.perf_counter()
        loss, grads = step(model)
        opt.update(model, grads)
        mx.eval(model.trainable_parameters(), opt.state, loss)
        took.append(time.perf_counter() - began)
        off.append(loss.item())
    return {"length": length, "gb": mx.get_peak_memory() / GB, "seconds": min(took), "off": off}


def foresee(gb, length):
    """What a lesson of length takes, from what the small ones took. What is
    kept of each word grows with the length, and what each word looks at in
    every other with its square."""
    square, line, base = np.polyfit(SMALL, gb, 2)
    if square < 0:
        square, (line, base) = 0, np.polyfit(SMALL, gb, 1)
    return float(max(gb[-1], square * length**2 + line * length + base))


def main():
    p = argparse.ArgumentParser()
    p.add_argument("model")
    p.add_argument("length", type=int)
    a = p.parse_args()
    f = gemma.File(a.model)
    c = gemma.config(f)
    room = mx.device_info().get("max_recommended_working_set_size", 0) / GB
    if mx.metal.is_available():
        # Past this macOS would push other programs out to the disk. An ask
        # for more then ends this program, not the Mac's peace.
        mx.set_memory_limit(int(room * GB))
    began = time.perf_counter()
    model = learner(f, c)
    said = {
        "room": room,
        "loaded": mx.get_active_memory() / GB,
        "loading": time.perf_counter() - began,
        "learns": sum(v.size for _, v in tree_flatten(model.trainable_parameters())),
    }
    if a.length > SMALL[-1]:
        said["foreseen"] = foresee([lesson(model, c, n, 1)["gb"] for n in SMALL], a.length)
        # One that would not fit is never begun.
        if room and said["foreseen"] > 0.97 * room:
            print(json.dumps(said))
            return
    said["lesson"] = lesson(model, c, a.length, 3)
    print(json.dumps(said))


if __name__ == "__main__":
    main()
