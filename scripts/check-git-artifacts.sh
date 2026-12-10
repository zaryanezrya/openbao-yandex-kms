#!/bin/sh
set -eu

if git ls-files | grep -E '(^|/)(bin|dist)/|(^|/)\.tmp[^/]*/|\.(exe|dll|so|dylib|zip|tar|tar\.gz)$'; then
  echo "Binary or cache paths must not be tracked" >&2
  exit 1
fi

if git ls-files -z | xargs -0 file --mime-type -- | grep -E 'application/(x-executable|x-pie-executable|x-sharedlib|x-mach-binary|zip|gzip)'; then
  echo "Executable or archive content must not be tracked" >&2
  exit 1
fi
