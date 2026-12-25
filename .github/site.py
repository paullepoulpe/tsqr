"""Build a static handbook from the same Markdown GitHub displays."""
from html import escape
from pathlib import Path
from subprocess import check_output
from urllib.parse import urljoin
import re

project = "tsqr"
pages = {"README.md": ("index.html", "Overview"),
         "docs/cli.md": ("cli.html", "Command line"),
         "docs/rules.md": ("rules.html", "Write a rule")}
other = "safety-web"
repo = f"https://github.com/paullepoulpe/{project}"
template = Path(".github/site.html").read_text()
out = Path("_site")
out.mkdir(exist_ok=True)

for source, (filename, label) in pages.items():
    body = check_output(["pandoc", "-f", "gfm", "-t", "html5", "--wrap=none", source], text=True)
    # Resolve links relative to the original Markdown file, even on nested pages.
    def link(match):
        dest = match[1]
        if dest.startswith(("#", "https:", "http:")):
            return match[0]
        path = urljoin(source, dest)
        if path in pages:
            return f'href="{pages[path][0]}"'
        kind = "tree" if Path(path).is_dir() else "blob"
        return f'href="{repo}/{kind}/main/{path}"'

    body = re.sub(r'href="([^"]+)"', link, body)
    body = re.sub(r'<p><a href="[^"]+">Documentation</a>.*?</p>', '', body)
    headings = re.findall(r'<h2 id="([^"]+)">(.*?)</h2>', body)
    sections = "".join(f'<a href="#{key}">{title}</a>' for key, title in headings)
    nav = "".join(f'<a href="{url}"' + (' aria-current="page"' if filename == url else '')
                  + f'>{title}</a>' for url, title in pages.values())
    values = dict(project=project, other=other, label=escape(label), repo=repo,
                  nav=nav, sections=sections, body=body, source=source)
    html = re.sub(r'@([a-z]+)@', lambda m: values[m[1]], template)
    (out / filename).write_text(html)
