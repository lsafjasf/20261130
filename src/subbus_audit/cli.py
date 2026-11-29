"""Command line entry point."""

import argparse
import sys

from .analyze import analyze_session
from .models import SessionError, load_session
from .report import render_json, render_text


def build_parser():
    parser = argparse.ArgumentParser(
        prog="subbus-audit",
        description="审计 5.1 子总线折叠到立体声: 折叠系数 / 相位 / 中心占比 / 路由",
    )
    parser.add_argument("session", help="会话描述文件 (JSON)")
    parser.add_argument(
        "--format", choices=("text", "json"), default="text", help="输出格式"
    )
    parser.add_argument("--out", help="报告输出路径 (默认 stdout)")
    return parser


def main(argv=None):
    args = build_parser().parse_args(argv)
    try:
        session = load_session(args.session)
    except (OSError, SessionError, ValueError) as exc:
        print(f"subbus-audit: 无法读取会话: {exc}", file=sys.stderr)
        return 2
    result = analyze_session(session)
    text = render_json(result) if args.format == "json" else render_text(result)
    if args.out:
        with open(args.out, "w", encoding="utf-8") as handle:
            handle.write(text + "\n")
    else:
        print(text)
    return 1 if result.worst_severity == "error" else 0


if __name__ == "__main__":
    raise SystemExit(main())
