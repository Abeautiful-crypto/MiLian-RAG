"""评测集构建：20 篇制度文档 × 10 条要点 = 200 条切片与 200 条问句。

说明（诚实标注）：
- 语料为项目自建（面试项目无真实企业文档），按制度主题程序化生成；
- 每个问句由对应切片的开头片段 + 问法构成，用于验证"召回是否命中正确切片"，
  属于**半自动评测集**，不替代人工标注；
- 评测只看 Recall@K（是否召回到期望 chunk），不看答案质量。
"""

from __future__ import annotations

import json
from pathlib import Path

TOPICS = [
    ("入职与试用", "入职材料准备与试用期考核"),
    ("考勤管理", "打卡规则与异常处理"),
    ("假期管理", "年假病假事假与调休"),
    ("薪酬福利", "薪资发放与福利补贴"),
    ("绩效与晋升", "绩效考核与晋升答辩"),
    ("培训发展", "内训课程与外部培训报销"),
    ("保密与合规", "保密协议与合规红线"),
    ("离职管理", "离职交接与竞业限制"),
    ("报销制度", "差旅与日常费用报销"),
    ("采购流程", "采购申请与供应商管理"),
    ("信息安全", "账号权限与数据分级"),
    ("客户服务", "工单处理与服务话术"),
    ("产品发布", "版本发布与灰度策略"),
    ("项目管理", "里程碑与风险登记"),
    ("会议管理", "会议组织与纪要归档"),
    ("办公环境", "工位与会议室管理"),
    ("用车管理", "公务用车申请与费用"),
    ("礼品管理", "商务礼品登记与审批"),
    ("合同管理", "合同评审与用印流程"),
    ("应急预案", "故障分级与值班响应"),
]

ASPECTS = [
    "适用范围与生效时间",
    "申请入口与审批层级",
    "所需材料与填写要求",
    "时限要求与超期处理",
    "额度标准与计算方式",
    "特殊情况与例外审批",
    "常见问题与错误示例",
    "责任人与监督部门",
    "记录留存与审计要求",
    "违规处理与申诉渠道",
]

QUESTION_TEMPLATES = [
    "{snippet}是怎么规定的？",
    "请问{snippet}有什么要求？",
    "{snippet}需要哪些材料？",
    "关于{snippet}，流程是什么？",
    "{snippet}的时限是多少？",
]


def build_corpus() -> list[dict]:
    """生成 200 条切片语料（每条独立成 chunk）。"""
    corpus: list[dict] = []
    for doc_index, (topic, subtitle) in enumerate(TOPICS, start=1):
        for aspect_index, aspect in enumerate(ASPECTS, start=1):
            content = (
                f"《{topic}制度》第{aspect_index}条 {aspect}："
                f"本条款适用于全体员工的{topic}相关事项，由人力资源部与行政部共同监督执行。"
                f"{topic}的具体要求是：{subtitle}涉及{aspect}时，"
                f"员工须在系统提交申请并由直属主管审批，审批通过后按流程执行，"
                f"相关记录保存不少于三年，违规将按公司制度处理。"
            )
            corpus.append(
                {
                    "doc_id": str(100 + doc_index),
                    "seq": aspect_index,
                    "content": content,
                    "kb_type": "handbook",
                    "scope": "staff",
                    "section_path": f"{topic} > {aspect}",
                }
            )
    return corpus


def build_eval_set() -> list[dict]:
    corpus = build_corpus()
    items: list[dict] = []
    for index, chunk in enumerate(corpus):
        snippet = chunk["content"][:14]
        template = QUESTION_TEMPLATES[index % len(QUESTION_TEMPLATES)]
        items.append(
            {
                "query": template.format(snippet=snippet),
                "expected_chunk_id": f"{chunk['doc_id']}_{chunk['seq']}",
                "doc_id": chunk["doc_id"],
                "section_path": chunk["section_path"],
            }
        )
    return items


def main() -> None:
    output = Path(__file__).parent / "eval_set.jsonl"
    items = build_eval_set()
    with output.open("w", encoding="utf-8") as fh:
        for item in items:
            fh.write(json.dumps(item, ensure_ascii=False) + "\n")
    print(f"wrote {len(items)} items -> {output}")


if __name__ == "__main__":
    main()
