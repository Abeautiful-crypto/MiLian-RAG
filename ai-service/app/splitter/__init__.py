"""四策略切片器（纯函数：输入 Blocks，输出 Chunks；不写库、不向量化）。"""

from .splitter import SplitOptions, split

__all__ = ["SplitOptions", "split"]
