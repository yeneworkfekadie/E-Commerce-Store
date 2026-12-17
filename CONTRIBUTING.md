# Contributing

This project uses a branch-and-PR workflow — changes go through pull requests,
never direct pushes to `main`.

## Workflow

```bash
# 1. Sync main and create a feature branch
git checkout main
git pull
git checkout -b feat/my-change        # or fix/, docs/, chore/, etc.

# 2. Make changes, run checks, commit
go build ./...
go test ./...
git add .
git commit -m "Describe the change"

# 3. Push and open a PR
git push -u origin feat/my-change
gh pr create --title "..." --body "..."
```

## Merge

PRs are merged via `gh pr merge` or the GitHub UI (squash merge recommended).

## Commit style

- Short imperative subject line (`Add X`, `Fix Y`, `Update Z`)
- Body explains *why*, not just what
- No tool/agent attribution trailers
