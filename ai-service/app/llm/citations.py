"""流式引用编号过滤：跨 delta 保留合法编号、剔除越界编号并记录。"""

from __future__ import annotations

import re

_PARTIAL = re.compile(r"\[\d{0,4}$")
_FULL = re.compile(r"\[(\d+)\]")


class StreamCitationFilter:
    def __init__(self, ref_count: int) -> None:
        self.ref_count = max(0, ref_count)
        self.removed: list[int] = []
        self._buffer = ""

    def feed(self, piece: str) -> str:
        self._buffer += piece or ""
        out: list[str] = []
        i = 0
        length = len(self._buffer)
        while i < length:
            if self._buffer[i] == "[":
                match = _FULL.match(self._buffer, i)
                if match:
                    index = int(match.group(1))
                    if 1 <= index <= self.ref_count:
                        out.append(match.group(0))
                    else:
                        self.removed.append(index)
                    i = match.end()
                    continue
                if _PARTIAL.match(self._buffer[i:]):
                    break  # 可能是半个编号，等待下一段
            out.append(self._buffer[i])
            i += 1
        self._buffer = self._buffer[i:]
        return "".join(out)

    def flush(self) -> str:
        rest, self._buffer = self._buffer, ""
        return rest
