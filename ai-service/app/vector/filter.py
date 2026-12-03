"""标量过滤表达式解析与求值。

契约：Go 侧（`retriever.FromCtx`）生成表达式并下推，Python **只执行**，不补全也不放宽。
支持语法（受控子集）：

    kb_type in ["service"] and scope in ["public"]
    (scope in ["public","staff"]) or (scope == "confidential" and dept_id == 2)
    dept_id != 0 and category_id in [1, 2]
"""

from __future__ import annotations

import re
from dataclasses import dataclass
from typing import Any


class FilterError(ValueError):
    """表达式非法或引用了未知字段。"""


ALLOWED_FIELDS = {
    "kb_type",
    "scope",
    "dept_id",
    "category_id",
    "doc_id",
    "doc_version",
    "chunk_id",
    "seq",
}

_TOKEN_RE = re.compile(
    r"""
    \s*(?:
        (?P<op>==|!=|>=|<=|>|<)
      | (?P<bracket>[()\[\],])
      | (?P<string>"(?:[^"\\]|\\.)*"|'(?:[^'\\]|\\.)*')
      | (?P<number>-?\d+)
      | (?P<ident>[A-Za-z_][A-Za-z0-9_]*)
    )
    """,
    re.VERBOSE,
)


@dataclass(frozen=True)
class Token:
    kind: str
    value: Any


def tokenize(expr: str) -> list[Token]:
    tokens: list[Token] = []
    pos = 0
    text = (expr or "").strip()
    while pos < len(text):
        m = _TOKEN_RE.match(text, pos)
        if not m or m.end() == pos:
            raise FilterError(f"无法解析的字符: {text[pos:pos + 20]!r}")
        pos = m.end()
        kind = m.lastgroup or ""
        raw = m.group(kind)
        if kind == "string":
            tokens.append(Token("string", raw[1:-1]))
        elif kind == "number":
            tokens.append(Token("number", int(raw)))
        elif kind == "ident":
            lowered = raw.lower()
            if lowered in ("and", "or", "not", "in"):
                tokens.append(Token("keyword", lowered))
            else:
                tokens.append(Token("ident", raw))
        else:
            tokens.append(Token(kind, raw))
    return tokens


class _Parser:
    def __init__(self, tokens: list[Token]) -> None:
        self.tokens = tokens
        self.pos = 0

    def peek(self) -> Token | None:
        return self.tokens[self.pos] if self.pos < len(self.tokens) else None

    def next(self) -> Token:
        tok = self.peek()
        if tok is None:
            raise FilterError("表达式意外结束")
        self.pos += 1
        return tok

    def expect(self, kind: str, value: str | None = None) -> Token:
        tok = self.next()
        if tok.kind != kind or (value is not None and tok.value != value):
            raise FilterError(f"期望 {value or kind}，实际 {tok.value!r}")
        return tok

    def parse(self) -> tuple:
        node = self.parse_or()
        if self.peek() is not None:
            raise FilterError(f"多余的内容: {self.peek().value!r}")
        return node

    def parse_or(self) -> tuple:
        node = self.parse_and()
        while (tok := self.peek()) and tok.kind == "keyword" and tok.value == "or":
            self.next()
            node = ("or", node, self.parse_and())
        return node

    def parse_and(self) -> tuple:
        node = self.parse_factor()
        while (tok := self.peek()) and tok.kind == "keyword" and tok.value == "and":
            self.next()
            node = ("and", node, self.parse_factor())
        return node

    def parse_factor(self) -> tuple:
        tok = self.peek()
        if tok and tok.kind == "bracket" and tok.value == "(":
            self.next()
            node = self.parse_or()
            self.expect("bracket", ")")
            return node
        if tok and tok.kind == "keyword" and tok.value == "not":
            self.next()
            return ("not", self.parse_factor())
        return self.parse_predicate()

    def parse_predicate(self) -> tuple:
        field_tok = self.expect("ident")
        field = field_tok.value
        if field not in ALLOWED_FIELDS:
            raise FilterError(f"不允许的过滤字段: {field}")
        tok = self.next()
        if tok.kind == "keyword" and tok.value == "in":
            self.expect("bracket", "[")
            values: list[Any] = []
            if self.peek() and self.peek().kind == "bracket" and self.peek().value == "]":
                self.next()
                return ("in", field, values)
            while True:
                values.append(self.parse_value())
                nxt = self.next()
                if nxt.kind == "bracket" and nxt.value == "]":
                    break
                if not (nxt.kind == "bracket" and nxt.value == ","):
                    raise FilterError(f"in 列表语法错误: {nxt.value!r}")
            return ("in", field, values)
        if tok.kind == "op":
            return ("cmp", field, tok.value, self.parse_value())
        raise FilterError(f"不支持的运算符: {tok.value!r}")

    def parse_value(self) -> Any:
        tok = self.next()
        if tok.kind in ("string", "number"):
            return tok.value
        raise FilterError(f"非法字面量: {tok.value!r}")


def parse_filter(expr: str) -> tuple | None:
    """解析为 AST；空表达式返回 None（表示不过滤，仅管理端内部使用）。"""
    if not expr or not expr.strip():
        return None
    return _Parser(tokenize(expr)).parse()


def evaluate(node: tuple | None, record: dict[str, Any]) -> bool:
    if node is None:
        return True
    op = node[0]
    if op == "and":
        return evaluate(node[1], record) and evaluate(node[2], record)
    if op == "or":
        return evaluate(node[1], record) or evaluate(node[2], record)
    if op == "not":
        return not evaluate(node[1], record)
    if op == "in":
        _, field, values = node
        return record.get(field) in values
    if op == "cmp":
        _, field, operator, value = node
        left = record.get(field)
        if left is None:
            return False
        if operator == "==":
            return left == value
        if operator == "!=":
            return left != value
        try:
            left_num, right_num = float(left), float(value)
        except (TypeError, ValueError):
            return False
        if operator == ">":
            return left_num > right_num
        if operator == "<":
            return left_num < right_num
        if operator == ">=":
            return left_num >= right_num
        if operator == "<=":
            return left_num <= right_num
    raise FilterError(f"未知 AST 节点: {node!r}")


def extract_values(node: tuple | None, field: str) -> list[Any]:
    """从 AST 中抽取某字段的 `in` 取值（用于确定要查询哪些 collection）。"""
    found: list[Any] = []

    def walk(n: tuple | None) -> None:
        if n is None:
            return
        if n[0] == "in" and n[1] == field:
            found.extend(n[2])
        elif n[0] in ("and", "or"):
            walk(n[1])
            walk(n[2])
        elif n[0] == "not":
            walk(n[1])

    walk(node)
    return found
