---
title: "Accessibility Guide"
linkTitle: "Accessibility Guide"
weight: 6
description: >
  How to make PipeCD documentation usable for everyone.
---

PipeCD documentation should work for every reader, including people who use screen readers, keyboard navigation, zoom, or translation tools. This guide lists the minimum requirements for docs contributions. It is based on the [Web Content Accessibility Guidelines (WCAG) 2.2](https://www.w3.org/TR/WCAG22/), level AA.

See also the [Documentation Style Guide](../documentation-style-guide/).

## Headings

- Use headings in order (`##`, then `###`, and so on) without skipping levels. Screen reader users navigate pages by heading.
- Make each heading describe the section that follows it. Avoid headings such as "Overview 2" or "More".

## Images and diagrams

- Give every informative image alt text that describes what it shows: `![The deployment pipeline with SYNC, WAIT, and ROLLBACK stages](...)`.
- Keep alt text short (about 125 characters). If the image needs a longer explanation, add it in the text around the image.
- Use empty alt text (`![]()`) only for purely decorative images.
- Do not put text in an image when plain text works. Text in images cannot be searched, translated, or resized.
- For diagrams, also describe the key relationships in the surrounding text.

## Links

- Write link text that makes sense on its own, such as "see the [`piped` configuration reference](/docs-v1.0.x/user-guide/managing-piped/configuration-reference/)". Avoid "click here", "this link", or bare URLs.
- Tell readers when a link goes to a non-English resource or downloads a file.

## Color and contrast

- Do not use color alone to convey meaning, such as "the red stage failed". Add text or an icon.
- Custom styles and images must meet a contrast ratio of at least 4.5:1 for normal text.

## Tables

- Use tables for data, not for layout.
- Always include a header row.
- Keep tables simple. Avoid merged cells and nested tables.

## Code blocks

- Show commands and output as text in code blocks, not as screenshots.
- Set the language on every code block so it gets the correct highlighting.

## Video and media

- Videos need captions. Provide a transcript or a written summary next to the embed.
- Do not autoplay media.

## Language

- Use plain language and define acronyms the first time you use them.
- Avoid idioms and culture-specific references. Many readers use machine translation.
- Do not rely on directional words alone, such as "the button on the right" or "see below". Name the element or link to the section.

## Checking your changes

Before you open a pull request:

- [ ] Headings are in order and descriptive.
- [ ] Every informative image has alt text.
- [ ] Link text is descriptive.
- [ ] Meaning does not depend on color alone.
- [ ] Code and commands are text, not images.
- [ ] The page works when zoomed to 200% and with the keyboard only (`make run/site` to preview).

<!-- TODO: add recommended tooling (for example axe DevTools or Lighthouse) and any CI checks once agreed by maintainers. -->
