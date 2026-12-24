// Builds one doc page from template.html and a content fragment.
//
//   node .claude/skills/html-docs/build.js <fragment.html> <out.html>   (run from the repo root)
//
// The fragment is the page body (what goes inside <main>). It starts with a config comment:
//   <!--config {"lang": "th", "title": "handler/category.go", "documented": ["bindCategory"], "pkgs": ["echo", "http"]} -->
// and can use these placeholders, which copy code verbatim from the source (escaped, comments wrapped in span.c):
//   {{legend}}                          the color legend
//   {{pre:path/to/file.go:10-20}}       lines 10-20 as <pre><code class="go">
//   {{code:path/to/file.go:10-20:s1=11-12,s2=13-15}}
//                                       lines 10-20 as a .code block, one div per line, step ranges colored s1..s4
const fs = require('fs');
const path = require('path');

const [fragmentPath, outPath] = process.argv.slice(2);
if (!fragmentPath || !outPath) {
  console.error('usage: node build.js <fragment.html> <out.html>');
  process.exit(1);
}

const template = fs.readFileSync(path.join(__dirname, 'template.html'), 'utf8');
let body = fs.readFileSync(fragmentPath, 'utf8');

const cfgMatch = body.match(/^\s*<!--config\s+([\s\S]*?)-->\s*/);
if (!cfgMatch) throw new Error('fragment must start with <!--config {...} -->');
const cfg = JSON.parse(cfgMatch[1]);
body = body.slice(cfgMatch[0].length);

const escape = s => s.replace(/&/g, '&amp;').replace(/</g, '&lt;').replace(/>/g, '&gt;');

// Splits each line into code and a trailing // comment, ignoring // inside "..." and `...` (which can span lines).
function renderLines(lines) {
  let inRaw = false;
  return lines.map(line => {
    let inStr = false;
    for (let i = 0; i < line.length; i++) {
      const ch = line[i];
      if (inRaw) { if (ch === '`') inRaw = false; continue; }
      if (inStr) { if (ch === '\\') i++; else if (ch === '"') inStr = false; continue; }
      if (ch === '`') inRaw = true;
      else if (ch === '"') inStr = true;
      else if (ch === '/' && line[i + 1] === '/') {
        return escape(line.slice(0, i)) + '<span class="c">' + escape(line.slice(i)) + '</span>';
      }
    }
    return escape(line);
  });
}

function sourceLines(file, range) {
  const all = fs.readFileSync(file, 'utf8').replace(/\r\n/g, '\n').split('\n');
  const [from, to] = range.split('-').map(Number);
  if (!from || !to || to < from || to > all.length) throw new Error(`bad range ${file}:${range}`);
  return { from, lines: all.slice(from - 1, to) };
}

const legend = (template.match(/  <div class="legend">[\s\S]*?<\/div>/) || [])[0];
if (!legend) throw new Error('legend not found in template');

body = body.replace(/\{\{legend\}\}/g, legend.trim());

// Check for unknown placeholders before snippets are pasted in: Go source can contain `{{`
// (e.g. `[]geminiPart{{Text: ...}}`), which must not look like a placeholder.
const PRE = /\{\{pre:([^:}]+):(\d+-\d+)\}\}/g;
const CODE = /\{\{code:([^:}]+):(\d+-\d+)(?::([^}]*))?\}\}/g;
const left = body.replace(PRE, '').replace(CODE, '').match(/\{\{[^}]*\}\}/);
if (left) throw new Error('unknown placeholder ' + left[0]);

body = body.replace(/\{\{pre:([^:}]+):(\d+-\d+)\}\}/g, (_, file, range) => {
  const { lines } = sourceLines(file, range);
  return '<pre><code class="go">' + renderLines(lines).join('\n') + '</code></pre>';
});

body = body.replace(/\{\{code:([^:}]+):(\d+-\d+)(?::([^}]*))?\}\}/g, (_, file, range, steps) => {
  const { from, lines } = sourceLines(file, range);
  const stepOf = {};
  for (const part of (steps || '').split(',').filter(Boolean)) {
    const [cls, r] = part.split('=');
    const [a, b] = r.split('-').map(Number);
    for (let n = a; n <= (b || a); n++) stepOf[n] = cls;
  }
  const divs = renderLines(lines).map((html, i) => {
    const cls = stepOf[from + i];
    return (cls ? `<div class="${cls}">` : '<div>') + html + '</div>';
  });
  return '<div class="code">\n' + divs.join('\n') + '\n</div>';
});

const head = template.slice(0, template.indexOf('<main>') + '<main>'.length);
const tail = template.slice(template.indexOf('</main>'));
const js = s => JSON.stringify(s).replace(/"/g, "'");

const page = (head + '\n' + body.trim() + '\n' + tail)
  .replace('<html lang="<!-- th | en -->">', `<html lang="${cfg.lang}">`)
  .replace('<title><!-- package/file.go --></title>', `<title>${escape(cfg.title)}</title>`)
  .replace(/const DOCUMENTED = new Set\(\[.*?\]\);/, `const DOCUMENTED = new Set(${js(cfg.documented || [])});`)
  .replace(/const PKGS = new Set\(\[.*?\]\);/, `const PKGS = new Set(${js(cfg.pkgs || [])});`)
  .replace(/const LINK_TITLE = '.*?';/, `const LINK_TITLE = '${cfg.lang === 'th' ? 'ไปที่ ' : 'Go to '}';`);

fs.mkdirSync(path.dirname(outPath), { recursive: true });
fs.writeFileSync(outPath, page);
console.log('wrote', outPath);
