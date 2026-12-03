"""内部接口层（仅 api-go 调用，带 X-Internal-Token）。"""

from .internal import router

__all__ = ["router"]
