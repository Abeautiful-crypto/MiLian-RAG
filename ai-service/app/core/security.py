"""服务间鉴权：所有 /internal/* 必须携带 X-Internal-Token。"""

from __future__ import annotations

import secrets

from fastapi import Header, HTTPException, status

from .config import get_settings


def require_internal_token(x_internal_token: str = Header(default="")) -> None:
    """校验服务间 Token；缺失或不匹配一律 401（不区分原因）。"""
    expected = get_settings().internal_token
    if not x_internal_token or not expected:
        raise HTTPException(status_code=status.HTTP_401_UNAUTHORIZED, detail="unauthorized")
    if not secrets.compare_digest(x_internal_token, expected):
        raise HTTPException(status_code=status.HTTP_401_UNAUTHORIZED, detail="unauthorized")
