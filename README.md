# sks

Synchronize local folders with remote git repositories.
It supports any Operating System.

## Config

`sks` reads `~/.config/sks/sks.yml`:

```yaml
destinations:
- ~/.config/opencode/skills/
skills:
- repo: https://github.com/AminBlg/SimpleEnglish
  files:
  - /skills/*
```

`destinations` are expanded for `~` and environment variables. Each destination
must be an absolute path. Unknown keys are an error. A path containing a literal
`$` is read as a variable reference; there is no escape for it.

`files` are git-style globs (including `**`) relative to the repository root. A
leading `/` anchors to the root. A match is copied to `<destination>/<basename>`,
and directories are copied recursively. Hidden entries (dotfiles), `.git`, and
symlinks are never copied. A destination path that crosses a symlink is
refused, so a copy never lands outside the destination. Two matches that map to the same destination path
are an error. A basename already owned by another repo is never overwritten: the
new repo fails and the owner keeps its file.

## Commands

- `sks sync`: install the revisions pinned in `sks.sum.yml`. A repo missing
  from the sum is resolved to HEAD first.
- `sks update`: resolve HEAD for every repo, sync, then update `sks.sum.yml`.

Global flags: `--config`, `--dry-run`, `--verbose`, `--timeout`.
