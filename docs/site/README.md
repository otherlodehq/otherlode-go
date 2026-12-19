# Customer docs

The pages in this folder are the "Go agent" section of the docs at
https://otherlode.dev/docs. After a `v*.*.*` tag's release, the `docs`
job in `.gitlab-ci.yml` copies this folder into `otherlode.dev` at
`src/content/docs/go/<tag>/` and opens a pull request there. Each release
keeps its own copy, so the site serves every release's docs and a changes
page that diffs each release against the one before it.

A change that alters what a customer sees or sets changes its page here,
in the same commit. Contributor material stays in the repo's top-level
`README.md`. Keep a page's file name across releases. A renamed file
reads as one page removed and another added, and the release menu cannot
link the two.

This folder is what the next release says. When a release's copy in
otherlode.dev, at `src/content/docs/go/<tag>/`, is wrong about that
release, fix it there. If the mistake is still in this folder, fix it
here too, or the next release copies it again.

A page is a Markdown file with this frontmatter:

```md
---
title: Page title
description: One sentence for search results and link previews.
order: 10
---
```

`title` becomes the page's `h1`, so the Markdown starts at `##`. `order`
sorts the pages in this section, lowest first. The file name gives the
URL: `build.md` is `/docs/go/build`. A file whose name starts with `_` is
not a page, and the sync leaves this README out of the copy.

The site's CSP allows no inline script or style, so a page must not use
raw HTML with `<script>`, `<style>` or `style=`. The site's build fails
on them. To preview a page, copy it into a checkout of `otherlode.dev`
and run `npm run dev` there.

A page links to another page of this section by its file name without
`.md`, such as `exit#exits-that-send-no-report`. A page never links to
this repository while it is private.
