"""Cuts a text into the tokens the language model reads, by its own file."""

import heapq
import re


class Words:
    def __init__(self, f):
        self.pieces = f.facts["tokenizer.ggml.tokens"]
        self.ids = {t: i for i, t in enumerate(self.pieces)}
        self.kinds = f.facts["tokenizer.ggml.token_type"]
        self.first = {}
        for i, m in enumerate(f.facts["tokenizer.ggml.merges"]):
            # A piece may start with a space of its own only in a merge's
            # second half, so the first space after the first letter parts it.
            at = m.index(" ", 1)
            self.first[(m[:at], m[at + 1 :])] = i

    def text(self, said):
        """The tokens of said. A sign of the model's own in it, like the end of
        a turn, is only letters here, so no page can write one."""
        out = []
        for part in re.findall(r"[^\n]+|\n+", said.replace(" ", "\u2581")):
            for piece in self._joined(part):
                if piece in self.ids and self.kinds[self.ids[piece]] not in (3, 4):
                    out.append(self.ids[piece])
                else:
                    for letter in piece:
                        whole = self.ids.get(letter)
                        out += [whole] if whole is not None else [self.ids[f"<0x{b:02X}>"] for b in letter.encode()]
        return out

    def _joined(self, part):
        """part as its letters, joined by the merges, the earliest first."""
        piece = list(part)
        after = list(range(1, len(piece) + 1))
        before = list(range(-1, len(piece) - 1))
        heap = []

        def look(i):
            j = after[i]
            if j < len(piece):
                rank = self.first.get((piece[i], piece[j]))
                if rank is not None:
                    heapq.heappush(heap, (rank, i, piece[i], piece[j]))

        for i in range(len(piece)):
            look(i)
        while heap:
            _, i, a, b = heapq.heappop(heap)
            if piece[i] != a:
                continue
            j = after[i]
            if j >= len(piece) or piece[j] != b:
                continue
            piece[i], piece[j] = a + b, None
            after[i] = after[j]
            if after[i] < len(piece):
                before[after[i]] = i
            look(i)
            if before[i] >= 0:
                look(before[i])
        return [p for p in piece if p is not None]

    def ask(self, system, user):
        """An ask as the app's own server gives it to the model, one that
        answers at once, without thinking first."""
        sign, line = self.ids.__getitem__, self.text("\n")
        turn = lambda who, said: [sign("<|turn>"), *self.text(who + "\n" + said.strip()), sign("<turn|>"), *line]  # noqa: E731
        return [
            sign("<bos>"),
            *turn("system", system),
            *turn("user", user),
            sign("<|turn>"),
            *self.text("model\n"),
            sign("<|channel>"),
            *self.text("thought\n"),
            sign("<channel|>"),
        ]

    def raw(self, token):
        """The bytes of the text a token stands for."""
        p = self.pieces[token]
        return bytes([int(p[3:5], 16)]) if self.kinds[token] == 6 else p.replace("\u2581", " ").encode()
