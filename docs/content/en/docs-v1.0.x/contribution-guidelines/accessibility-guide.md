---
title: "Accessibility Guide"
linkTitle: "Accessibility Guide"
weight: 7
description: >
  Making PipeCD documentation accessible for everyone.
---

PipeCD documentation should work for every reader, including people who use screen readers, keyboard navigation, zoom, or translation tools. This guide lists the minimum requirements and accessibility standards to adhere to when contributing to the PipeCD documentation. It is based on the [Web Content Accessibility Guidelines (WCAG) 2.2](https://www.w3.org/TR/WCAG22/), level AA.

We also have a Style Guide that lists the style conventions for writing and formatting our documentation. See the [Documentation Style Guide](../documentation-style-guide/) for more information.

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

<!-- vale off -->

- Write link text that makes sense on its own, such as "see the [`piped` configuration reference](/docs-v1.0.x/user-guide/managing-piped/configuration-reference/)". Avoid "click here", "this link", or bare URLs.
- Tell readers when a link goes to a non-English resource or downloads a file.

<!-- vale on -->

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

<!-- vale off -->

- Use plain language and define acronyms the first time you use them.
- Avoid idioms and culture-specific references. Many readers use machine translation.
- Do not rely on directional words alone, such as "the button on the right" or "see below". Name the element or link to the section.

<!-- vale on -->

## Gender-neutral language

<!-- vale off -->

- Do not use "he", "she", "he or she", or "he/she" for a generic user, operator, or developer. Use **they**, **them**, or **their**, or address the reader as **you**.
- When you can, rephrase so that no pronoun is needed: "Restart `piped`" instead of "He restarts `piped`".

<!-- vale on -->

For more guidance, see [Inclusive language](../documentation-style-guide/#inclusive-language) in the Documentation Style Guide.

## Checking your changes

Before you open a pull request:

- [ ] Headings are in order and descriptive.
- [ ] Every informative image has alt text.
- [ ] Link text is descriptive.
- [ ] Meaning does not depend on color alone.
- [ ] No gendered pronouns are used for generic readers or users.
- [ ] Code and commands are text, not images.
- [ ] The page works when zoomed to 200% and with the keyboard only (`make run/site` to preview).

See also [Contribute to PipeCD Documentation](../contributing-documentation/).

<!-- Add more guidelines as the project progresses. We are setting up a CI soon that will catch basic style and a11y faults at the PR level.  -->
