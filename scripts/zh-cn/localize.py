#!/usr/bin/env python3
"""Crush 汉化脚本：按翻译字典精确替换 Go 源码中的界面文案。

用法：python scripts/zh-cn/localize.py
- 读取同目录 translations.json（{ 相对路径: { 英文原文: 中文译文 } }）
- 只替换完整的双引号字符串字面量 "原文" -> "译文"
- 输出每个文件的替换数量与未命中条目，未命中不会中断构建
"""
from __future__ import annotations

import json
import sys
from pathlib import Path

ROOT = Path(__file__).resolve().parents[2]
DICT_PATH = Path(__file__).resolve().with_name("translations.json")


def main() -> int:
    data = json.loads(DICT_PATH.read_text(encoding="utf-8"))
    total_changed = 0
    total_missing = 0
    missing_report: list[str] = []
    for rel, mapping in data.items():
        path = ROOT / rel
        if not path.is_file():
            missing_report.append(f"[缺文件] {rel}")
            total_missing += len(mapping)
            continue
        text = path.read_text(encoding="utf-8")
        changed = 0
        for src, dst in mapping.items():
            if '"' in dst:
                raise SystemExit(f"译文包含双引号，无法安全替换: {rel}: {src} -> {dst}")
            old = '"' + src + '"'
            new = '"' + dst + '"'
            count = text.count(old)
            if count == 0:
                missing_report.append(f"[未命中] {rel}: {src}")
                continue
            text = text.replace(old, new)
            changed += count
        if changed:
            path.write_text(text, encoding="utf-8", newline="\n")
        total_changed += changed
        print(f"{rel}: 替换 {changed} 处（字典 {len(mapping)} 条）")
    print(f"\n合计替换 {total_changed} 处")
    if missing_report:
        total_missing = len(missing_report)
        print(f"未命中 {total_missing} 条：")
        for line in missing_report:
            print("  " + line)
    else:
        print("全部条目均命中")
    return 0


if __name__ == "__main__":
    sys.exit(main())