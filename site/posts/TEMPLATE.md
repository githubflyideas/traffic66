---
title: Post title
date: 2026-10-20
summary: A sentence or two for the blog list, the home page and search results.
draft: true
---

Copy this file to site/posts/<lang>/<slug>.md, for example
site/posts/en/netstream-timeout.md; the post will be at
/blog/en/netstream-timeout/. Delete the draft: true line above and commit
to publish. (This file sits one level above the posts, so it is not itself
a post.)

## A heading

Write the body directly; a blank line starts a new paragraph. **Bold**,
*italic*, `code`, [a link](https://github.com/githubflyideas/traffic66).

- A list item
- Another
  - Two spaces of indent is the next level

1. Numbered
2. Items

> A quote

```
ip netstream timeout active 1
```

| Item | Value |
|---|--:|
| Sampling rate | 1:4096 |

Pictures: upload into the same folder as this .md, then write this; the
quoted text is the caption (on a line of its own it becomes a large
captioned picture):

![Overview page](overview.png "Caption goes here")

The site's own interface screenshots can be used directly:

![Overview](assets/shots/zh/overview.jpg)
