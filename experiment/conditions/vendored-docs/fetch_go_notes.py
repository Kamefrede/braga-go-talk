#!/usr/bin/env python3
"""Fetch the Go 1.21-1.27 release notes from go.dev and write them as Markdown.

Usage: python3 fetch_go_notes.py [output-dir]   (default: ./overlay/docs/go)
"""

import html
import pathlib
import re
import sys
import urllib.request
from html.parser import HTMLParser

VERSIONS = [f"1.{minor}" for minor in range(21, 28)]
BLOCK_TAGS = {"p", "div", "section", "article", "table", "tr", "dl", "dd", "dt", "blockquote"}
HEADINGS = {"h1": "#", "h2": "##", "h3": "###", "h4": "####", "h5": "#####", "h6": "######"}


class ArticleToMarkdown(HTMLParser):
    """Converts the <article> element of a go.dev page to Markdown."""

    def __init__(self, base_url):
        super().__init__(convert_charrefs=True)
        self.base_url = base_url
        self.depth = 0
        self.out = []
        self.list_stack = []
        self.in_pre = False
        self.href_stack = []
        self.skip = 0

    def emit(self, text):
        if self.depth > 0 and self.skip == 0:
            self.out.append(text)

    def handle_starttag(self, tag, attrs):
        attrs = dict(attrs)
        if tag == "article":
            self.depth += 1
            return
        if self.depth == 0:
            return
        if tag in ("script", "style", "nav", "button"):
            self.skip += 1
        elif tag in HEADINGS:
            self.emit("\n\n" + HEADINGS[tag] + " ")
        elif tag in BLOCK_TAGS:
            self.emit("\n\n")
        elif tag == "br":
            self.emit("\n")
        elif tag == "pre":
            self.in_pre = True
            self.emit("\n\n```\n")
        elif tag == "code" and not self.in_pre:
            self.emit("`")
        elif tag in ("em", "i"):
            self.emit("_")
        elif tag in ("strong", "b"):
            self.emit("**")
        elif tag in ("ul", "ol"):
            self.list_stack.append(tag)
            self.emit("\n")
        elif tag == "li":
            indent = "  " * (len(self.list_stack) - 1)
            bullet = "1." if self.list_stack and self.list_stack[-1] == "ol" else "-"
            self.emit(f"\n{indent}{bullet} ")
        elif tag == "a":
            href = attrs.get("href") or ""
            if href.startswith("/"):
                href = "https://go.dev" + href
            elif href.startswith("#"):
                href = self.base_url + href
            self.href_stack.append(href)
            self.emit("[")

    def handle_endtag(self, tag):
        if tag == "article":
            self.depth -= 1
            return
        if self.depth == 0:
            return
        if tag in ("script", "style", "nav", "button"):
            self.skip -= 1
        elif tag in HEADINGS or tag in BLOCK_TAGS:
            self.emit("\n\n")
        elif tag == "pre":
            self.in_pre = False
            self.emit("\n```\n\n")
        elif tag == "code" and not self.in_pre:
            self.emit("`")
        elif tag in ("em", "i"):
            self.emit("_")
        elif tag in ("strong", "b"):
            self.emit("**")
        elif tag in ("ul", "ol"):
            if self.list_stack:
                self.list_stack.pop()
            self.emit("\n")
        elif tag == "a":
            href = self.href_stack.pop() if self.href_stack else ""
            self.emit(f"]({href})" if href else "]")

    def handle_data(self, data):
        if self.in_pre:
            self.emit(data)
            return
        self.emit(re.sub(r"\s+", " ", data))

    def markdown(self):
        text = "".join(self.out)
        collapsed = []
        in_fence = False
        for raw in text.splitlines():
            if raw.strip() == "```":
                in_fence = not in_fence
            is_list_item = re.match(r"\s*(-|1\.) ", raw) is not None
            line = raw.rstrip() if in_fence or is_list_item else raw.strip()
            if line == "" and collapsed and collapsed[-1] == "" and not in_fence:
                continue
            collapsed.append(line)
        return "\n".join(collapsed).strip() + "\n"


def main():
    out_dir = pathlib.Path(sys.argv[1] if len(sys.argv) > 1 else pathlib.Path(__file__).parent / "overlay/docs/go")
    out_dir.mkdir(parents=True, exist_ok=True)
    for version in VERSIONS:
        url = f"https://go.dev/doc/go{version}"
        with urllib.request.urlopen(url, timeout=60) as resp:
            page = resp.read().decode("utf-8")
        parser = ArticleToMarkdown(url)
        parser.feed(page)
        body = html.unescape(parser.markdown())
        target = out_dir / f"go{version}.md"
        target.write_text(f"<!-- Source: {url} -->\n\n{body}")
        print(f"{target} {len(body)} chars")


if __name__ == "__main__":
    main()
