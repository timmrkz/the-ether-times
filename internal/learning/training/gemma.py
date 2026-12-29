"""The language model of the app, read out of its own GGUF file for MLX.

Nothing is made again: a block of Q4_0 is 32 weights of 4 bits with one scale,
which is what MLX calls a group of 32 at 4 bits with a bias of -8 scales. Only
the table of the words, Q6_K, is made again, at 8 bits.
"""

import importlib.machinery
import importlib.util
import mmap
import struct
import sys
import types

import mlx.core as mx
import mlx.nn as nn
import numpy as np


def _without_the_rest():
    """mlx_lm as a bare package, so its models load without the libraries that
    only its other parts need. The app counts the words itself."""
    if "mlx_lm" in sys.modules:
        return
    spec = importlib.util.find_spec("mlx_lm")
    bare = types.ModuleType("mlx_lm")
    bare.__path__ = list(spec.submodule_search_locations)
    bare.__spec__ = importlib.machinery.ModuleSpec("mlx_lm", None, is_package=True)
    sys.modules["mlx_lm"] = bare


_without_the_rest()
from mlx_lm.models import gemma4_text  # noqa: E402

F32, Q4_0, Q6_K = 0, 2, 14
# What the model is worked out in. One number of 32 bits anywhere would make
# everything after it 32 bits, and take twice the memory.
HALF = mx.bfloat16
_PLAIN = {0: "<B", 1: "<b", 2: "<H", 3: "<h", 4: "<I", 5: "<i", 6: "<f", 7: "<?", 10: "<Q", 11: "<q", 12: "<d"}


class File:
    """A GGUF file: what it says of the model, and where its tensors lie."""

    def __init__(self, path):
        with open(path, "rb") as f:
            self._map = mmap.mmap(f.fileno(), 0, access=mmap.ACCESS_READ)
        self._at = 0
        if self._map[:4] != b"GGUF":
            raise ValueError("not a GGUF file")
        self._at = 4
        if self._read("<I") != 3:
            raise ValueError("not version 3 of GGUF")
        tensors, facts = self._read("<Q"), self._read("<Q")
        self.facts = {}
        for _ in range(facts):
            key = self._text()
            self.facts[key] = self._value(self._read("<I"))
        self.tensors = {}
        for _ in range(tensors):
            name = self._text()
            shape = [self._read("<Q") for _ in range(self._read("<I"))]
            self.tensors[name] = (tuple(reversed(shape)), self._read("<I"), self._read("<Q"))
        align = self.facts.get("general.alignment", 32)
        self._base = (self._at + align - 1) // align * align

    def _read(self, form):
        v = struct.unpack_from(form, self._map, self._at)[0]
        self._at += struct.calcsize(form)
        return v

    def _text(self):
        n = self._read("<Q")
        v = self._map[self._at : self._at + n]
        self._at += n
        return v.decode("utf-8", "replace")

    def _value(self, kind):
        if kind == 8:
            return self._text()
        if kind == 9:
            kind, n = self._read("<I"), self._read("<Q")
            return [self._value(kind) for _ in range(n)]
        return self._read(_PLAIN[kind])

    def bytes(self, name, kind, size):
        shape, had, at = self.tensors[name]
        if had != kind:
            raise ValueError(f"{name} is of kind {had}, not {kind}")
        return shape, np.frombuffer(self._map, np.uint8, size(shape), self._base + at)

    def plain(self, name, kind=HALF):
        shape, raw = self.bytes(name, F32, lambda s: int(np.prod(s)) * 4)
        return mx.array(raw.view(np.float32).reshape(shape)).astype(kind)

    def four(self, name):
        """A Q4_0 tensor as MLX's weight, scales and biases."""
        shape, raw = self.bytes(name, Q4_0, lambda s: int(np.prod(s)) // 32 * 18)
        blocks = raw.reshape(-1, 18)
        scale = blocks[:, :2].copy().view(np.float16).reshape(*shape[:-1], -1)
        # Weight j of a block is in the low half of byte j, weight j+16 in its
        # high half. MLX has them in order, two to a byte.
        low, high = blocks[:, 2:] & 15, blocks[:, 2:] >> 4
        packed = np.empty((len(blocks), 16), np.uint8)
        packed[:, :8] = low[:, ::2] | low[:, 1::2] << 4
        packed[:, 8:] = high[:, ::2] | high[:, 1::2] << 4
        return (
            mx.array(packed.reshape(*shape[:-1], -1).view(np.uint32)),
            mx.array(scale).astype(HALF),
            mx.array(scale).astype(HALF) * -8,
        )

    def six(self, name):
        """A Q6_K tensor, made again at 8 bits."""
        shape, raw = self.bytes(name, Q6_K, lambda s: int(np.prod(s)) // 256 * 210)
        rows = []
        per = shape[-1] // 256 * 210
        for at in range(0, len(raw), per * 8192):
            b = raw[at : at + per * 8192].reshape(-1, 210)
            low = b[:, :128]
            high = b[:, 128:192]
            scales = b[:, 192:208].view(np.int8).astype(np.float32)
            d = b[:, 208:210].copy().view(np.float16).astype(np.float32)
            q = np.empty((len(b), 256), np.uint8)
            for half in range(2):
                l0, l1 = low[:, 64 * half : 64 * half + 32], low[:, 64 * half + 32 : 64 * half + 64]
                h = high[:, 32 * half : 32 * half + 32]
                for part, (l, shift) in enumerate([(l0 & 15, 0), (l1 & 15, 2), (l0 >> 4, 4), (l1 >> 4, 6)]):
                    q[:, 128 * half + 32 * part : 128 * half + 32 * part + 32] = l | ((h >> shift & 3) << 4)
            x = (q.astype(np.float32) - 32).reshape(-1, 16, 16) * scales[:, :, None] * d[:, :, None]
            weight, scales, biases = mx.quantize(mx.array(x.reshape(-1, shape[-1])), group_size=32, bits=8)
            rows.append((weight, scales.astype(HALF), biases.astype(HALF)))
            mx.eval(rows[-1])
        return [mx.concatenate([r[i] for r in rows]) for i in range(3)]


def config(f):
    """What MLX has to know of the model."""
    g = {k.removeprefix("gemma4."): v for k, v in f.facts.items() if k.startswith("gemma4.")}
    slides = g["attention.sliding_window_pattern"]
    kv = g["attention.head_count_kv"]
    return gemma4_text.ModelArgs(
        hidden_size=g["embedding_length"],
        num_hidden_layers=g["block_count"],
        intermediate_size=g["feed_forward_length"],
        num_attention_heads=g["attention.head_count"],
        head_dim=g["attention.key_length_swa"],
        global_head_dim=g["attention.key_length"],
        rms_norm_eps=g["attention.layer_norm_rms_epsilon"],
        vocab_size=f.tensors["token_embd.weight"][0][0],
        num_key_value_heads=kv[slides.index(True)],
        num_global_key_value_heads=kv[slides.index(False)],
        num_kv_shared_layers=g["attention.shared_kv_layers"],
        hidden_size_per_layer_input=g["embedding_length_per_layer_input"],
        sliding_window=g["attention.sliding_window"],
        # A layer that sees everything has no values of its own, its keys are
        # both.
        attention_k_eq_v=True,
        final_logit_softcapping=g["final_logit_softcapping"],
        enable_moe_block=True,
        num_experts=g["expert_count"],
        top_k_experts=g["expert_used_count"],
        moe_intermediate_size=g["expert_feed_forward_length"],
        layer_types=["sliding_attention" if s else "full_attention" for s in slides],
    )


def _linear(parts):
    weight, scales, biases = parts
    q = nn.QuantizedLinear(32, 32, bias=False, group_size=32, bits=4)
    q.weight, q.scales, q.biases = weight, scales, biases
    q.freeze()
    return q


def _switch(parts):
    from mlx_lm.models.switch_layers import QuantizedSwitchLinear

    weight, scales, biases = parts
    q = QuantizedSwitchLinear(32, 32, 1, bias=False, group_size=32, bits=4)
    q.weight, q.scales, q.biases = weight, scales, biases
    q.freeze()
    return q


NORMS = {
    "attn_norm": "input_layernorm",
    "post_attention_norm": "post_attention_layernorm",
    "ffn_norm": "pre_feedforward_layernorm",
    "post_ffw_norm": "post_feedforward_layernorm",
    "post_ffw_norm_1": "post_feedforward_layernorm_1",
    "post_ffw_norm_2": "post_feedforward_layernorm_2",
    "pre_ffw_norm_2": "pre_feedforward_layernorm_2",
}


def fill(layer, f, i):
    """Layer i of the model, from the file."""
    b = f"blk.{i}."
    for theirs, ours in NORMS.items():
        layer[ours].weight = f.plain(b + theirs + ".weight")
    a = layer.self_attn
    a.q_proj = _linear(f.four(b + "attn_q.weight"))
    a.k_proj = _linear(f.four(b + "attn_k.weight"))
    if not a.use_k_eq_v:
        a.v_proj = _linear(f.four(b + "attn_v.weight"))
    a.o_proj = _linear(f.four(b + "attn_output.weight"))
    a.q_norm.weight = f.plain(b + "attn_q_norm.weight")
    a.k_norm.weight = f.plain(b + "attn_k_norm.weight")
    layer.mlp.gate_proj = _linear(f.four(b + "ffn_gate.weight"))
    layer.mlp.up_proj = _linear(f.four(b + "ffn_up.weight"))
    layer.mlp.down_proj = _linear(f.four(b + "ffn_down.weight"))
    layer.router.proj.weight = f.plain(b + "ffn_gate_inp.weight")
    layer.router.scale = f.plain(b + "ffn_gate_inp.scale")
    layer.router.per_expert_scale = f.plain(b + "ffn_down_exps.scale")
    both = f.four(b + "ffn_gate_up_exps.weight")
    half = [mx.split(x, 2, axis=-2) for x in both]
    glu = layer.experts.switch_glu
    glu.gate_proj = _switch([mx.contiguous(h[0]) for h in half])
    glu.up_proj = _switch([mx.contiguous(h[1]) for h in half])
    glu.down_proj = _switch(f.four(b + "ffn_down_exps.weight"))
    layer.layer_scalar = f.plain(b + "layer_output_scale.weight")
    layer.freeze()


def words(f):
    weight, scales, biases = f.six("token_embd.weight")
    e = nn.QuantizedEmbedding(32, 32, group_size=32, bits=8)
    e.weight, e.scales, e.biases = weight, scales, biases
    e.num_embeddings, e.dims = f.tensors["token_embd.weight"][0]
    e.freeze()
    return e
