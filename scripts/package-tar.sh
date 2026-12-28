#!/bin/sh
# Release archives extract as root on the target. Do not copy the builder's
# account, local file ownership or macOS extended attributes into them.
set -eu
export COPYFILE_DISABLE=1
case "$(tar --version)" in
  *bsdtar*) exec tar --format=ustar --uid 0 --gid 0 --uname root --gname root "$@" ;;
  *GNU*) exec tar --format=gnu --owner=0 --group=0 --numeric-owner "$@" ;;
  *) echo 'Packaging requires GNU tar or bsdtar' >&2; exit 1 ;;
esac
