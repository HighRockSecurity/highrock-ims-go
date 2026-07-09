# Syncing with upstream ranger-ims-go

This repo is a long-lived fork carrying local modifications. To keep it
mergeable, never rewrite history on the default branch once local commits
land on it — always integrate upstream via merge, not rebase.

## One-time setup (already done)

    git remote add upstream https://github.com/burningmantech/ranger-ims-go.git

## Pulling in upstream changes

    git fetch upstream
    git merge upstream/master
    # resolve any conflicts, then:
    git add <resolved files>
    git commit

Run this periodically (e.g. monthly, or before starting a new local feature)
so conflicts stay small. Do this on a branch first if the merge looks large,
so it can be reviewed as a PR before landing on the default branch.
