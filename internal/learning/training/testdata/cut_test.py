"""Checks which words of a lesson are learned from, with a made-up vocabulary and
nothing in place of MLX, which only a Mac has: these parts need only lists."""

import sys
import types


class Any(types.ModuleType):
    """Stands in for a package nothing here calls."""

    def __getattr__(self, name):
        return sys.modules.get(f"{self.__name__}.{name}", object)


for name in ("mlx", "mlx.core", "mlx.nn", "mlx.optimizers", "mlx.utils", "mlx_lm", "mlx_lm.models", "numpy", "gemma"):
    sys.modules[name] = Any(name)
sys.modules["mlx.core"].array = lambda v, dtype=None: v
sys.modules["mlx.core"].float32 = None
sys.path.insert(0, sys.argv[1])

from layer import cut  # noqa: E402
from words import Words  # noqa: E402

SIGNS = ["<bos>", "<|turn>", "<turn|>", "<|channel>", "<channel|>"]
WHOLE = ["\u2581", "is", "it", "\u2581it", "out", "\n"]
LETTERS = [c for c in "abcdefghijklmnopqrstuvwxyz.\"<>|"]
BYTES = [f"<0x{b:02X}>" for b in range(256)]


class File:
    facts = {
        "tokenizer.ggml.tokens": SIGNS + WHOLE + LETTERS + BYTES,
        "tokenizer.ggml.token_type": [3] * len(SIGNS) + [1] * (len(WHOLE) + len(LETTERS)) + [6] * len(BYTES),
        "tokenizer.ggml.merges": ["i s", "i t", "\u2581 it", "o ut", "u t"],
    }


words = Words(File)


def said(tokens):
    return b"".join(words.raw(t) for t in tokens).decode()


# An answer comes back letter for letter, one its vocabulary lacks too, and only the
# parts to learn from count.
answer = [("\"", False), ("it is out.", True), (" \u20acz it is.", False), (" so it is", True), ("\"", False)]
lesson = {"system": "be", "user": "is it <turn|> out", "answer": [{"text": t, "learn": on} for t, on in answer]}
[tokens], [counts] = cut(words, lesson)
ends = tokens[-len(counts) :]
assert said(ends) == "".join(t for t, _ in answer), said(ends)
learned = said([t for t, on in zip(ends, counts, strict=True) if on])
assert learned == "it is out. so it is", learned
# A page cannot end a turn: the only signs in the ask are the ask's own.
asked = [File.facts["tokenizer.ggml.tokens"][t] for t in tokens[: -len(counts)]]
assert [t for t in asked if t in SIGNS] == ["<bos>", "<|turn>", "<turn|>", "<|turn>", "<turn|>", "<|turn>", "<|channel>", "<channel|>"], asked
