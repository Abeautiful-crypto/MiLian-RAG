#!/usr/bin/env python3
"""F0.2 · 向量写入 + 检索最小 Demo。

验证三件事（features.json F0.2 断言）：
1. 写入 3 条切片后可检索到自身（top1 命中）；
2. 向量维度 1024 且 L2 归一化（模长≈1）；
3. 存储元数据记录 embedding_model 与 dim。

后端选择：
- `MILVUS_URI` 可达 → 真实 Milvus（三个 collection，独立 smoke_ 前缀）；
- 否则 → 本地文件索引（`VECTOR_BACKEND=local` 兜底），**输出会显式标注 backend**。
  原因见 .agent/general/issue-log.md（2026-12-03 MinIO 镜像不可获取）。
"""

from __future__ import annotations

import json
import math
import shutil
import sys
import tempfile
from pathlib import Path

ROOT = Path(__file__).resolve().parents[1]
sys.path.insert(0, str(ROOT))

from app.core.config import get_settings  # noqa: E402
from app.embedding import get_embedder  # noqa: E402
from app.vector.store import VectorRecord, get_vector_store  # noqa: E402

SAMPLES = [
    "年假天数按工龄计算：满一年不满十年为五天，满十年不满二十年为十天。",
    "员工报销需在费用发生后三十日内提交，附发票原件与审批单。",
    "试用期为三个月，试用期工资不低于转正工资的百分之八十。",
]


def main() -> int:
    settings = get_settings()
    embedder = get_embedder(settings.embedding_provider, settings.embedding_dim)
    vectors = embedder.embed(SAMPLES)

    dims = {len(v) for v in vectors}
    norms = [math.sqrt(sum(x * x for x in v)) for v in vectors]

    tmp_dir = tempfile.mkdtemp(prefix="milvus_smoke_")
    try:
        store, reason = get_vector_store(
            backend=settings.vector_backend,
            milvus_uri=settings.milvus_uri,
            data_dir=tmp_dir,
            dim=settings.embedding_dim,
            embedding_model=embedder.name,
            prefix="smoke_",
        )
        records = [
            VectorRecord(
                chunk_id=f"smoke_1_{i + 1}",
                doc_id="1",
                vector=vectors[i],
                content=text,
                kb_type="handbook",
                scope="staff",
                doc_version="v1",
                seq=i + 1,
                section_path="第一章 制度 > 示例条款",
                dept_id=0,
                category_id=1,
                embedding_model=embedder.name,
            )
            for i, text in enumerate(SAMPLES)
        ]
        written = store.upsert(records)

        hits_ok = 0
        top1 = []
        for i, text in enumerate(SAMPLES):
            qv = embedder.embed([text])[0]
            hits = store.search(qv, 'kb_type in ["handbook"] and scope in ["staff"]', top_k=3)
            got = hits[0].chunk_id if hits else None
            top1.append({"query": text[:12], "top1": got, "score": hits[0].score if hits else 0})
            if got == f"smoke_1_{i + 1}":
                hits_ok += 1

        stats = store.stats()
        summary = {
            "backend": store.backend,
            "degraded": store.degraded,
            "fallback_reason": reason,
            "embedding_model": embedder.name,
            "written": written,
            "dim": sorted(dims),
            "norm": [round(n, 6) for n in norms],
            "top1_hit": f"{hits_ok}/3",
            "top1_detail": top1,
            "store_meta": stats,
        }
        print(json.dumps(summary, ensure_ascii=False, indent=2))

        ok = (
            written == 3
            and hits_ok == 3
            and dims == {settings.embedding_dim}
            and all(abs(n - 1.0) < 1e-6 for n in norms)
            and embedder.name in (stats.get("embedding_model") or [])
            and settings.embedding_dim in (stats.get("dim") or [])
        )
        print("\n结果:", "PASS" if ok else "FAIL")
        return 0 if ok else 1
    finally:
        shutil.rmtree(tmp_dir, ignore_errors=True)


if __name__ == "__main__":
    raise SystemExit(main())
