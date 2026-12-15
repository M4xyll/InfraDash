"""Finds untranslated text on a rendered page.

i18next renders the key itself when a translation is missing, so a raw key
("assets:list.title", "monitor.form.name") or a leftover "{{placeholder}}"
in visible text or in accessible names means a missing or mistyped key.
"""

from __future__ import annotations

import json
from functools import cache
from pathlib import Path

from playwright.sync_api import Page

_LOCALES = Path(__file__).resolve().parents[2] / "src" / "i18n" / "locales" / "en"


@cache
def _key_roots() -> list[str]:
    """Namespaces and top-level keys of the English catalogue.

    A dotted string is reported only when it starts like a real key
    ("pools.title"), so data such as "olivia.ops" or "example.test" is not.
    """
    roots: set[str] = set()
    for f in _LOCALES.glob("*.json"):
        roots.add(f.stem)
        roots.update(json.loads(f.read_text()).keys())
    return sorted(roots)

_SCAN = r"""
(roots) => {
  const ROOTS = new Set(roots);
  const NS_KEY = /^[a-z][a-zA-Z0-9_-]*:[a-zA-Z0-9_]+(\.[a-zA-Z0-9_]+)+$/;
  const DOT_KEY = /^[a-z][a-zA-Z0-9]*(\.[a-z][a-zA-Z0-9_]*){1,}$/;
  const PLACEHOLDER = /\{\{\s*[a-zA-Z_]+\s*\}\}/;
  const isData = (el) => !!el && !!el.closest('code, pre, .font-mono, [data-raw]');
  const found = new Set();
  const check = (text, el, where) => {
    const s = (text || '').trim();
    if (!s || s.length > 120) return;
    if (PLACEHOLDER.test(s)) found.add(`${where}: ${s}`);
    if (isData(el)) return;
    // Placeholders legitimately show dotted examples ("data.attacks").
    const dotted = DOT_KEY.test(s) && ROOTS.has(s.split('.')[0]);
    if (NS_KEY.test(s) || (where !== 'placeholder' && dotted)) found.add(`${where}: ${s}`);
  };
  const walker = document.createTreeWalker(document.body, NodeFilter.SHOW_TEXT);
  for (let n = walker.nextNode(); n; n = walker.nextNode()) {
    const el = n.parentElement;
    if (!el || el.closest('script, style, [hidden]')) continue;
    check(n.textContent, el, 'text');
  }
  for (const el of document.querySelectorAll('[aria-label], [placeholder], [title], [alt]')) {
    for (const attr of ['aria-label', 'placeholder', 'title', 'alt']) {
      if (el.hasAttribute(attr)) check(el.getAttribute(attr), el, attr);
    }
  }
  check(document.title, null, 'document.title');
  return [...found];
}
"""


# WCAG 2.5.3 (label in name): a control whose aria-label hides its visible
# text cannot be activated by voice ("click More") and confuses screen reader
# users who see one word and hear another.
_LABEL_IN_NAME = r"""
() => {
  const words = (s) => (s || '').toLowerCase().match(/[\p{L}\p{N}]+/gu) || [];
  const visibleText = (el) => {
    const copy = el.cloneNode(true);
    copy.querySelectorAll('[aria-hidden=true], .sr-only').forEach((n) => n.remove());
    // Text exposed as the accessible description is not part of the label.
    for (const id of (el.getAttribute('aria-describedby') || '').split(/\s+/).filter(Boolean)) {
      copy.querySelector('#' + CSS.escape(id))?.remove();
    }
    const parts = [];
    const walker = document.createTreeWalker(copy, NodeFilter.SHOW_TEXT);
    for (let n = walker.nextNode(); n; n = walker.nextNode()) parts.push(n.textContent);
    return parts.join(' ');
  };
  const out = [];
  for (const el of document.querySelectorAll('button[aria-label], a[aria-label], [role=button][aria-label], [role=tab][aria-label]')) {
    if (!el.offsetParent) continue;
    // Select triggers show their value, not their label.
    if (el.getAttribute('role') === 'combobox') continue;
    const visible = visibleText(el).replace(/\s+/g, ' ').trim();
    // Short texts are initials or unit abbreviations ("AA", "24h", "63%")
    // expanded on purpose.
    if (visible.length <= 2 || /^\d+\s?[a-z]{1,2}$/i.test(visible) || /^[\d\s.,%]+$/.test(visible)) continue;
    const name = new Set(words(el.getAttribute('aria-label')));
    if (!words(visible).every((w) => name.has(w))) {
      out.push(`"${visible}" announced as "${el.getAttribute('aria-label')}"`);
    }
  }
  // ARIA 1.2 prohibits naming generic, paragraph, code... elements: their
  // aria-label is dropped by screen readers, so the text never reaches them.
  const unnamed = new Set(['generic', 'none', 'presentation', 'paragraph', 'code', 'strong', 'emphasis', 'caption', 'subscript', 'superscript', 'deletion', 'insertion']);
  const implicit = { DIV: 'generic', SPAN: 'generic', P: 'paragraph', CODE: 'code', STRONG: 'strong', B: 'generic', EM: 'emphasis', I: 'generic', SMALL: 'generic', PRE: 'generic', SUB: 'subscript', SUP: 'superscript', DEL: 'deletion', INS: 'insertion' };
  for (const el of document.querySelectorAll('[aria-label], [aria-labelledby]')) {
    const role = el.getAttribute('role') || implicit[el.tagName];
    if (role && unnamed.has(role) && el.getClientRects().length) {
      out.push(`<${el.tagName.toLowerCase()}${el.getAttribute('role') ? ` role=${role}` : ''}> named "${el.getAttribute('aria-label') || el.getAttribute('aria-labelledby')}": naming is prohibited for role ${role}`);
    }
  }
  return [...new Set(out)];
}
"""


def scan_raw_keys(page: Page) -> list[str]:
    """Return suspicious untranslated strings visible on `page`."""
    return page.evaluate(_SCAN, _key_roots())


def scan_label_in_name(page: Page) -> list[str]:
    """Return controls whose accessible name hides their visible text, and
    names set on roles that cannot carry one."""
    return page.evaluate(_LABEL_IN_NAME)
